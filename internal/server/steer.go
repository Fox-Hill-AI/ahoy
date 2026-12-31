package server

import (
	"cmp"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

/* ---------- what changed, and who hears of it ---------- */

// note writes down what a captain did, for the other captains to read.
func note(tx *store.Tx, me store.Person, say string, args ...any) error {
	return tx.AddChange(store.Change{Home: me.HomeID, Who: me.Name, Say: fmt.Sprintf(say, args...), At: time.Now()})
}

// news tells a person what a captain has changed for them. It wakes no phone.
func (s *Server) news(person, say string) {
	for p := range s.phones {
		if p.person == person && p.tab != "" {
			p.send(protocol.Down{Type: protocol.Bell, Why: "news", Say: say})
		}
	}
}

const changeLines = 200

func (s *Server) changes(w http.ResponseWriter, _ *http.Request, _ store.Device, me store.Person) {
	var list []store.Change
	if err := s.db.Do(func(tx *store.Tx) (err error) { list, err = tx.Changes(me.HomeID, changeLines); return err }); err != nil {
		s.oops(w, err)
		return
	}
	out := make([]protocol.Change, 0, len(list))
	for _, c := range list {
		out = append(out, protocol.Change{Who: c.Who, Say: c.Say, At: c.At})
	}
	reply(w, out)
}

// olderLog is the call log before a moment, given in milliseconds.
func (s *Server) olderLog(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	ms, err := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	if err != nil {
		fail(w, http.StatusBadRequest, "before", "Say before when.")
		return
	}
	var list []store.Call
	inHome := map[string]bool{}
	if err := s.db.Do(func(tx *store.Tx) (err error) {
		people, err := tx.People(me.HomeID)
		if err != nil {
			return err
		}
		for _, p := range people {
			inHome[p.ID] = true
		}
		list, err = tx.Calls(me.HomeID, time.UnixMilli(ms), logLines+1)
		return err
	}); err != nil {
		s.oops(w, err)
		return
	}
	more := len(list) > logLines
	reply(w, map[string]any{"log": logView(list[:min(len(list), logLines)], inHome), "more": more})
}

/* ---------- four digits in front of the Helm ---------- */

const openFor = 15 * time.Minute // after the last thing somebody did at the Helm

// locked says whether the Helm wants its digits from this phone. Hold s.mu.
func (s *Server) locked(d store.Device, me store.Person) bool {
	return me.Captain && s.world().Homes[me.HomeID].Code != nil && time.Since(s.opened[d.ID]) > openFor
}

var fourDigits = regexp.MustCompile(`^[0-9]{4}$`)

func (s *Server) openHelm(w http.ResponseWriter, r *http.Request, d store.Device, me store.Person) {
	var in struct{ Code string }
	// Three tries, then one every twenty seconds: all ten thousand take two days,
	// and each wrong one is written down for every captain to see.
	if !read(w, r, &in) {
		return
	}
	if !s.limits.spend("code "+me.ID, 20) {
		slowDown(w)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	code := s.world().Homes[me.HomeID].Code
	if !me.Captain || code == nil {
		s.oops(w, store.ErrNotFound)
		return
	}
	if subtle.ConstantTimeCompare(code, store.Hash(in.Code)) != 1 {
		_ = s.save("write down a wrong code", func(tx *store.Tx) error {
			return tx.AddChange(store.Change{Home: me.HomeID, Who: "Somebody", Say: "typed a wrong code for the Helm on " + me.Name + "’s phone “" + d.Name + "”", At: time.Now()})
		})
		fail(w, http.StatusForbidden, "code", "Those aren’t the right digits.")
		return
	}
	s.opened[d.ID] = time.Now()
	s.refreshSoon()
	reply(w, map[string]bool{"ok": true})
}

func (s *Server) setCode(w http.ResponseWriter, r *http.Request, d store.Device, me store.Person) {
	var in struct{ Code string }
	if !read(w, r, &in) {
		return
	}
	if in.Code != "" && !fourDigits.MatchString(in.Code) {
		fail(w, http.StatusBadRequest, "code", "Choose four digits.")
		return
	}
	s.change(w, "set the Helm’s code", func(tx *store.Tx) error {
		h, err := tx.Home(me.HomeID)
		if err != nil {
			return err
		}
		h.Code = nil
		say := "took the code off the Helm"
		if in.Code != "" {
			h.Code, say = store.Hash(in.Code), "set a code for the Helm"
		}
		return cmp.Or(tx.SaveHome(h), note(tx, me, "%s", say))
	}, func() {
		clear(s.opened) // the other captains type the new one
		s.opened[d.ID] = time.Now()
	})
}

/* ---------- for now: open, hushed, days off ---------- */

// What becomes of a call that is going on when a captain closes the phone.
const (
	goodbye    = "goodbye" // two more minutes
	endNow     = "end"
	letFinish  = "finish"
	forGoodbye = 2 * time.Minute
)

// openNow lets a whole crew through for a while, whatever the hour and the
// friend minutes say. 0 minutes takes it back.
func (s *Server) openNow(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct {
		Minutes int
		Call    string // what becomes of a call that is going on, when it closes
	}
	if !read(w, r, &in) {
		return
	}
	if in.Minutes < 0 || in.Minutes > 12*60 {
		fail(w, http.StatusBadRequest, "minutes", "Choose up to twelve hours.")
		return
	}
	id, until := r.PathValue("id"), time.Time{}
	s.mine(w, r, me, "open a phone", func(tx *store.Tx, p store.Person) error {
		p.Rules.OpenUntil = time.Time{}
		say := "set %s’s phone back to the usual hours"
		if in.Minutes > 0 {
			until = time.Now().Add(time.Duration(in.Minutes) * time.Minute).Truncate(time.Second)
			p.Rules.OpenUntil, p.Rules.HushUntil, p.Rules.HushFriends = until, time.Time{}, false
			say = "opened %s’s phone until " + clockIn(tx, me, until)
		}
		return cmp.Or(tx.SavePerson(p), note(tx, me, say, p.Name))
	}, func() {
		s.recheck(id, cmp.Or(in.Call, goodbye))
		if until.IsZero() {
			s.news(id, me.Name+" set your phone back to the usual hours.")
			return
		}
		now := time.Now().In(s.world().Loc(me))
		say := me.Name + " says yes: your whole crew can call until " + clock(until.In(now.Location()), now) + "."
		answered := false
		for _, a := range s.asksFor(id) {
			if a.Kind == protocol.AskTime {
				answered = s.settleAsk(me, a.ID, func(store.Ask) bool { return true }, "yes", say) || answered
			}
		}
		if !answered {
			s.word(id, "yes", say)
		}
	})
}

func (s *Server) hush(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct {
		Minutes int
		Friends bool
		Call    string // what becomes of a call that is going on
	}
	if !read(w, r, &in) {
		return
	}
	id, until := r.PathValue("id"), time.Time{}
	s.mine(w, r, me, "hush a phone", func(tx *store.Tx, p store.Person) error {
		p.Rules.HushUntil, p.Rules.HushFriends = time.Time{}, false
		say := "let %s’s phone ring again"
		if in.Minutes > 0 {
			until = time.Now().Add(time.Duration(min(in.Minutes, 7*24*60)) * time.Minute).Truncate(time.Second)
			p.Rules.HushUntil, p.Rules.HushFriends, p.Rules.OpenUntil = until, in.Friends, time.Time{}
			say = "hushed %s’s phone until " + clockIn(tx, me, until)
		}
		return cmp.Or(tx.SavePerson(p), note(tx, me, say, p.Name))
	}, func() {
		s.recheck(id, cmp.Or(in.Call, goodbye))
		now := time.Now().In(s.world().Loc(me))
		if until.IsZero() {
			s.news(id, me.Name+" says your phone can ring again.")
		} else {
			s.news(id, me.Name+" hushed your phone until "+clock(until.In(now.Location()), now)+".")
		}
	})
}

func clockIn(tx *store.Tx, me store.Person, t time.Time) string {
	h, _ := tx.Home(me.HomeID)
	return clock(t.In(h.Loc()), time.Now().In(h.Loc()))
}

// daysOff gives some or all kids of a home days without school, or takes them back.
func (s *Server) daysOff(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct {
		rules.Days
		People []string // nobody means every kid
		No     bool
	}
	if !read(w, r, &in) {
		return
	}
	if err := rules.CheckOff([]rules.Days{in.Days}); err != nil {
		fail(w, http.StatusBadRequest, "days", "Choose a first and a last day.")
		return
	}
	var kids []store.Person
	s.change(w, "change the days off", func(tx *store.Tx) error {
		people, err := tx.People(me.HomeID)
		if err != nil {
			return err
		}
		h, err := tx.Home(me.HomeID)
		if err != nil {
			return err
		}
		today, names := time.Now().In(h.Loc()).Format(time.DateOnly), []string{}
		for _, p := range people {
			if p.Grown || (len(in.People) > 0 && !slices.Contains(in.People, p.ID)) {
				continue
			}
			p.Rules.Off = rules.ChangeOff(p.Rules.Off, in.Days, !in.No, today)
			if rules.CheckOff(p.Rules.Off) != nil {
				return told{http.StatusConflict, "days", "That’s too many days off. Remove some first."}
			}
			if err := tx.SavePerson(p); err != nil {
				return err
			}
			kids, names = append(kids, p), append(names, p.Name)
		}
		if len(kids) == 0 {
			return store.ErrNotFound
		}
		say := "gave %s %s off"
		if in.No {
			say = "took %[2]s off back for %[1]s"
		}
		return note(tx, me, say, list(names), dayWords(in.Days))
	}, func() {
		for _, k := range kids {
			s.recheck(k.ID, goodbye)
			if !in.No {
				s.news(k.ID, me.Name+" gave you "+dayWords(in.Days)+" off.")
			}
		}
	})
}

/* ---------- a call that is going on ---------- */

// recheck puts changed rules to work in the calls a person is in. Where they are
// kinder now, the call may last longer. Where they say no, how decides.
func (s *Server) recheck(person, how string) {
	w := s.world()
	me, ok := w.People[person]
	if !ok {
		return
	}
	now := time.Now().In(w.Loc(me))
	for _, c := range s.calls {
		to := c.who
		if to == nil && len(c.callees) > 0 {
			if c.caller == "" {
				to = c.calleeFor(person)
			} else {
				to = c.callees[0]
			}
		}
		if c.help || to == nil {
			continue
		}
		var id string
		var dir rules.Direction
		var limit *time.Duration
		switch {
		case c.caller == person:
			id, dir, limit = to.seen.Contact, rules.Out, &c.limit
		case to.person == person && to.over == nil:
			id, dir, limit = to.peer.Contact, rules.In, &to.limit
		default:
			continue
		}
		contact, ok := w.Contact(person, id)
		if !ok {
			continue // checkCalls looks after that
		}
		ask, talked := w.Ask(contact), time.Duration(0)
		if !c.answered.IsZero() {
			talked = time.Since(c.answered)
		}
		longest := time.Duration(ask.Max) * time.Minute
		ask.Max = 0 // it counts from the start of the call, everything else from now
		d := me.Rules.Decide(ask, dir, now, s.friendTime(me)+talked)
		say := ""
		switch {
		case d.OK:
			*limit = longest
			if d.Limit > 0 && (longest == 0 || talked+d.Limit < longest) {
				*limit = talked + d.Limit
			}
		case c.answered.IsZero() || how == endNow:
			s.end(c, nil, protocol.WhyCaptain)
			continue
		case how == letFinish:
			continue
		case *limit == 0 || talked+forGoodbye < *limit:
			*limit = talked + forGoodbye
			say = "Time to say goodbye. Two more minutes."
		}
		if c.answered.IsZero() {
			continue
		}
		s.retime(c)
		if say != "" {
			c.warned = true
			for _, p := range []*phone{c.from, c.to} {
				p.send(protocol.Down{Type: protocol.Warn, Call: c.id, Limit: s.left(c), Say: say})
			}
			s.plan(c)
		}
	}
}

// retime works out again when a call ends, and tells both phones.
func (s *Server) retime(c *call) {
	was := c.ends
	c.setEnds()
	if c.ends.Equal(was) {
		return
	}
	c.warned = false
	for _, p := range []*phone{c.from, c.to} {
		p.send(protocol.Down{Type: protocol.Live, Call: c.id, Limit: s.left(c)})
	}
	s.plan(c)
	s.refreshSoon()
}

/* ---------- a friend whose family said yes ---------- */

// meet asks the captains of a kid for the last yes: is it really the friend's
// family that opened the link? Both families see the same four digits.
func (s *Server) meet(tx *store.Tx, kid, friend store.Person, name string) error {
	if _, err := tx.ContactOf(kid.ID, friend.ID); err == nil {
		return nil // they knew each other before
	}
	n, err := rand.Int(rand.Reader, big.NewInt(10_000))
	if err != nil {
		return err
	}
	return tx.AddAsk(store.Ask{ID: store.NewID(), PersonID: kid.ID, Kind: protocol.AskMet, Name: cmp.Or(name, friend.Name), FriendID: friend.ID, Note: fmt.Sprintf("%04d", n), Created: time.Now()})
}

// sayYes gives a captain's yes to a question that needs nothing else.
func (s *Server) sayYes(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	id := r.PathValue("id")
	s.mu.Lock()
	defer s.mu.Unlock()
	var a store.Ask
	var friend store.Person
	err := s.db.Do(func(tx *store.Tx) (err error) {
		if a, err = tx.Ask(id); err != nil || a.FriendID == "" {
			return err
		}
		friend, err = tx.Person(a.FriendID)
		return err
	})
	kid := s.world().People[a.PersonID]
	if err != nil || kid.HomeID != me.HomeID || (a.Kind != protocol.AskMet && a.Kind != protocol.AskOther) {
		s.oops(w, store.ErrNotFound)
		return
	}
	say := me.Name + " said yes: “" + a.Name + "”."
	if a.Kind == protocol.AskMet {
		say = a.Name + " is in your crew now. You can call each other."
		if err := s.save("put a friend in a crew", func(tx *store.Tx) error {
			// The name is what this family said yes to. If the other family renames
			// its kid to "Dad", nobody here is fooled.
			return cmp.Or(know(tx, kid, friend, a.Name, false), note(tx, me, "put %s in %s’s crew", a.Name, kid.Name))
		}); err != nil {
			s.oops(w, err)
			return
		}
		s.news(friend.ID, kid.Name+" is in your crew now. You can call each other.")
	}
	s.settleAsk(me, id, func(store.Ask) bool { return true }, "yes", say)
	s.refreshSoon()
	reply(w, map[string]bool{"ok": true})
}

/* ---------- a kid's own wishes ---------- */

// rest keeps a phone from ringing for a while, because the kid wants quiet.
// People who always get through still do.
func (s *Server) rest(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct{ Minutes int }
	if !read(w, r, &in) {
		return
	}
	s.change(w, "let a phone rest", func(tx *store.Tx) error {
		p, err := tx.Person(me.ID)
		if err != nil {
			return err
		}
		p.Rules.RestUntil = time.Time{}
		if in.Minutes > 0 {
			p.Rules.RestUntil = time.Now().Add(time.Duration(min(in.Minutes, 12*60)) * time.Minute).Truncate(time.Second)
		}
		return tx.SavePerson(p)
	})
}

// takeBreak keeps one person of the crew and this phone apart until the kid has
// had enough of the break. Captains see it. Nobody takes a break from them.
func (s *Server) takeBreak(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct{ Break bool }
	if !read(w, r, &in) {
		return
	}
	s.change(w, "take a break", func(tx *store.Tx) error {
		c, err := tx.Contact(r.PathValue("id"))
		if err != nil {
			return err
		}
		if c.OwnerID != me.ID {
			return store.ErrNotFound
		}
		if o, err := tx.Person(c.PersonID); err == nil && o.Captain && o.HomeID == me.HomeID {
			return told{http.StatusConflict, "captain", o.Name + " can always reach you."}
		}
		c.Break = in.Break
		return tx.SaveContact(c)
	}, func() {
		s.checkCalls() // a call from this person's backup number has no Ahoy caller
		s.recheck(me.ID, endNow)
	})
}

/* ---------- small tools ---------- */

// above says whether other is a captain who was here before me. Only they, or a
// captain from before them, can take them off the Helm or get in as them.
func above(me, other store.Person) bool {
	return other.Captain && other.ID != me.ID && !me.Since.Before(other.Since)
}

var errAbove = told{http.StatusForbidden, "above", "They were a captain before you. Only they can do that."}

// list writes names the way people say them: "Mia, Theo and June".
func list(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func dayWords(d rules.Days) string {
	say := func(s string) string {
		t, err := time.Parse(time.DateOnly, s)
		if err != nil {
			return s
		}
		return t.Format("Monday, January 2")
	}
	if d.From == d.To {
		return say(d.From)
	}
	return say(d.From) + " to " + say(d.To)
}
