package server

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

// Every sentence a phone may show or speak lives here. They are short, kind and
// true, and they say what to do next. A child may be reading.

// clock writes a time the way people say it: "3 pm", "5:30 pm", and with the
// day in front when it is not today or in the coming night.
func clock(t, now time.Time) string {
	s := t.Format("3:04 pm")
	if t.Minute() == 0 {
		s = t.Format("3 pm")
	}
	if t.Sub(now) > 20*time.Hour {
		s = t.Format("Monday") + " at " + s
	} else if t.YearDay() != now.YearDay() {
		s = "tomorrow at " + s
	}
	return s
}

const noEmergency = "This phone can’t call for emergency help. Find a grown-up or another phone."

const noTest = "The test call didn’t get through. 911 may not be switched on at your calling service yet."

func emergencyWords(number string) string {
	return fmt.Sprintf("This phone can’t call %s. Find a grown-up or another phone.", number)
}

// sayMine explains a refusal by the caller's own rules.
func sayMine(d rules.Decision, name string, now time.Time) string {
	from := ""
	if !d.Until.IsZero() {
		from = clock(d.Until.In(now.Location()), now)
	}
	switch d.Reason {
	case rules.NotInCrew:
		return "That one isn’t in your crew yet. Ask a grown-up."
	case rules.NotYet:
		return name + "’s family hasn’t said yes yet."
	case rules.NoOut:
		return "This phone can’t call " + name + ". Ask a grown-up."
	case rules.Hushed:
		return "This phone is hushed. Try again at " + from + "."
	case rules.Break:
		return "You’re taking a break from " + name + "."
	case rules.NoMinutes:
		return "That’s all the friend time for today. You can ask for more."
	case rules.ClosedHour:
		what := map[rules.Mode]string{rules.School: "It’s school hours", rules.Quiet: "It’s quiet time", rules.Bed: "It’s night"}[d.Mode]
		if what == "" {
			what = "It’s not calling time"
		}
		if from == "" {
			return what + "."
		}
		return what + ". You can call " + name + " " + when(from) + "."
	}
	return "That call can’t happen right now. Ask a grown-up."
}

func when(from string) string {
	if from[0] >= '0' && from[0] <= '9' {
		return "at " + from
	}
	return from
}

// sayTheirs explains a refusal by the other phone's rules. Another family's
// hours are their own business, so across homes it gives no details.
func sayTheirs(d rules.Decision, name string, sameHome bool, now time.Time) string {
	switch d.Reason {
	case rules.Hushed, rules.ClosedHour, rules.NoMinutes, rules.Resting, rules.Break:
		if sameHome && !d.Until.IsZero() {
			return name + "’s phone is resting. Try again " + when(clock(d.Until.In(now.Location()), now)) + "."
		}
		return name + "’s phone is resting. Try again later."
	}
	return name + " can’t be called from this phone. Ask a grown-up."
}

// sayStop explains why ringing or a call ended.
func sayStop(why, name string) string {
	switch why {
	case protocol.WhyDeclined:
		return name + " can’t talk right now."
	case protocol.WhyNoAnswer:
		return "Nobody answered. Try again later."
	case protocol.WhyBusy:
		return name + " is on another call."
	case protocol.WhyOffline:
		return name + "’s phone isn’t switched on."
	case protocol.WhyTimeUp:
		return "Time’s up. Good talk!"
	case protocol.WhyLost:
		return "The connection broke. Try again."
	case protocol.WhyFailed:
		return "The sound couldn’t connect. Try again."
	case protocol.WhyNoLine:
		return "This phone can’t reach " + name + " right now."
	case protocol.WhyNumber:
		return "That number doesn’t work. Ask a grown-up to check it."
	case protocol.WhyCaptain:
		return "A grown-up ended the call."
	case protocol.WhyRemoved:
		return "This call can’t go on. Ask a grown-up."
	}
	return ""
}

// sayNoHelp is for a kid who pressed Help and reached nobody. It must not leave
// them waiting for somebody who isn't coming.
func sayNoHelp(why string) string {
	switch why {
	case protocol.WhyNoAnswer, protocol.WhyDeclined, protocol.WhyBusy, protocol.WhyFailed:
		return "Nobody could answer. Go to a grown-up near you, or try again. They’ll see that you pressed Help."
	case protocol.WhyOffline:
		return "No grown-up’s phone is on right now. Go to a grown-up near you. The others will see that you pressed Help."
	}
	return ""
}

// sayNotNow is what a kid hears when a captain said no, or has seen something.
func sayNotNow(captain string, a store.Ask) string {
	switch a.Kind {
	case protocol.AskTime:
		return captain + " says not now. Ask again later."
	case protocol.AskOther:
		return captain + " says not now: “" + a.Name + "”."
	case protocol.AskHelp:
		return captain + " saw that you pressed Help."
	case protocol.AskMet:
		return "" // the kid didn't know about it yet
	}
	return captain + " said not now to " + a.Name + "."
}

/* ---------- what a captain changed, for the other captains ---------- */

func minuteWords(n int) string {
	switch {
	case n == 0:
		return "no limit"
	case n == 60:
		return "1 hour"
	case n%60 == 0:
		return fmt.Sprintf("%d hours", n/60)
	}
	return fmt.Sprintf("%d minutes", n)
}

func ruleWords(name string, was, now rules.Rules) (say []string) {
	if !slices.Equal(was.Week, now.Week) || !slices.Equal(was.End, now.End) || was.SchoolDays != now.SchoolDays || !maps.Equal(was.Who, now.Who) {
		say = append(say, "changed "+name+"’s hours")
	}
	if was.WeekMinutes != now.WeekMinutes || was.EndMinutes != now.EndMinutes {
		say = append(say, "set "+name+"’s time with friends: "+minuteWords(now.WeekMinutes)+" on school days, "+minuteWords(now.EndMinutes)+" on other days")
	}
	if !slices.Equal(was.Off, now.Off) {
		say = append(say, "changed "+name+"’s days off")
	}
	return say
}

func onOff(on bool, yes, no string) string {
	if on {
		return yes
	}
	return no
}

func personWords(was, now store.Person) (say []string) {
	if was.Name != now.Name {
		say = append(say, "changed the name "+was.Name+" to "+now.Name)
	}
	if was.Captain != now.Captain {
		say = append(say, onOff(now.Captain, "made "+now.Name+" a captain", "took "+now.Name+" off the Helm"))
	}
	if was.AlsoRing != now.AlsoRing {
		say = append(say, onOff(now.AlsoRing, "let the captains’ phones ring along with "+now.Name+"’s", "stopped the captains’ phones from ringing along with "+now.Name+"’s"))
	}
	if was.TakesMessages != now.TakesMessages {
		say = append(say, onOff(now.TakesMessages, "let "+now.Name+"’s phone take messages", "stopped messages on "+now.Name+"’s phone"))
	}
	if was.PrivateMessages != now.PrivateMessages {
		say = append(say, onOff(now.PrivateMessages, "made "+now.Name+"’s messages private", "let captains play "+now.Name+"’s messages"))
	}
	if !maps.Equal(was.Look, now.Look) {
		say = append(say, "changed how "+now.Name+"’s phone looks")
	}
	return say
}

func contactWords(owner, name string, was, now store.Contact) (say []string) {
	if was.Fallback != now.Fallback || was.LineID != now.LineID || was.FallbackIn != now.FallbackIn {
		say = append(say, onOff(now.Fallback != "", "set a backup number for "+owner+" to reach "+name, "removed the backup number for "+owner+" to reach "+name))
		if was.FallbackIn != now.FallbackIn {
			say = append(say, onOff(now.FallbackIn, "allowed calls to "+owner+" from "+name+"’s number", "stopped calls to "+owner+" from "+name+"’s number"))
		}
	}
	if was.In != now.In {
		say = append(say, onOff(now.In, "let "+name+" call "+owner, "stopped "+name+" from calling "+owner))
	}
	if was.Out != now.Out {
		say = append(say, onOff(now.Out, "let "+owner+" call "+name, "stopped "+owner+" from calling "+name))
	}
	if was.Always != now.Always {
		say = append(say, onOff(now.Always, "let "+name+" reach "+owner+" at any hour", "ended “any time” for "+name+" and "+owner))
	}
	if was.Max != now.Max {
		say = append(say, "set the longest call of "+owner+" and "+name+": "+minuteWords(now.Max))
	}
	return say
}

// lineWords says what a captain changed about a phone line. The number for help, 911 or another one, comes first.
func lineWords(was, now store.Line, help string) string {
	if was.Emergency != now.Emergency {
		return onOff(now.Emergency, "switched on "+help, "switched off "+help) + " for the phone line " + now.Name
	}
	return "changed the phone line " + now.Name
}
