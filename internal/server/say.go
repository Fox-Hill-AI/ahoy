package server

import (
	"fmt"
	"time"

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
	case rules.NoMinutes:
		return "That’s all the friend time for today. You can ask a captain for more."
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
	case rules.Hushed, rules.ClosedHour, rules.NoMinutes:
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
