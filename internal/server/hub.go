package server

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

// How long things may take.
const (
	ringFor     = 45 * time.Second // before nobody answered
	connectIn   = 20 * time.Second // from answering to hearing each other
	comeBackIn  = 20 * time.Second // for a phone that dropped off the network mid-call
	warnBefore  = 60 * time.Second // before a call reaches its limit
	messageLong = 60               // seconds, the longest message
	messageIn   = 5 * time.Minute  // to leave one after a call did not work
	maxRounds   = 12               // times two phones may look for a path in one call
)

// phone is one open connection to a phone: an app, a bridge, or a line to
// another platform, which plays the part of a phone.
type phone struct {
	device store.Device // empty for a line
	person string       // empty for a line
	home   string
	tab    string
	helm   bool
	send   func(protocol.Down) // never blocks
	kick   func()              // closes the connection
	ref    string              // of the last call it dialed
	late   bool                // it came back into a call, and may have missed that the sound is connected

	sentPhone, sentHelm string // what it was told last, to skip repeats
}

// callee is one person a call rings, and what applies if they answer.
type callee struct {
	person string         // empty for a number
	peer   protocol.Peer  // the caller, as this person knows them
	seen   protocol.Peer  // this person, as the caller knows them
	over   *protocol.Peer // whose call it is, for a captain's phone that rings along
	limit  time.Duration
	counts bool // uses up this person's friend minutes
	line   *store.Line
	route  *backup // a call using a backup number, in either direction
	woken  bool    // a closed phone shows a notification about this call
}

type call struct {
	id        string
	home      string // whose captains look after it: the caller's, or the callee's for a line
	ref       string // the caller's own word for it
	from      *phone
	caller    string        // person id, empty when it came in over a line
	as        protocol.Peer // the caller, for the log
	limit     time.Duration // from the caller's own rules
	counts    bool          // uses up the caller's friend minutes
	callees   []*callee
	rings     map[*phone]*callee
	help      bool
	test      string                // the line on which this is the test call for 911
	backup    *backup               // one optional second way to reach the same person
	hadBackup bool                  // for the log, even after the option is withdrawn
	dial      *protocol.DialAttempt // only after an ordinary call reaches the phone line
	dialed    time.Time

	to       *phone // the phone that answered
	who      *callee
	started  time.Time
	answered time.Time // when the sound connected
	ends     time.Time
	heard    map[*phone]bool // phones that reported sound
	ringing  bool
	warned   bool
	gone     map[*phone]time.Time // phones that dropped off, and when to give up
	timer    *time.Timer
	round    int // how often the phones were told to connect
}

// ticket lets a caller leave a message after a call did not work.
type ticket struct {
	person string // who it is for
	from   protocol.Peer
	caller string
	until  time.Time
}

// sees is who the caller sees while it rings.
func (c *call) sees() *protocol.Peer {
	if c.help && c.callees[0].line == nil {
		return &protocol.Peer{Name: "A grown-up", Grown: true, Help: true, Via: "ahoy"}
	}
	peer := c.callees[0].seen // a fallback may change the route after this is queued
	return &peer
}

func (c *call) other(p *phone) *phone {
	switch p {
	case c.from:
		return c.to
	case c.to:
		return c.from
	}
	return nil
}

func (c *call) state() string {
	if c.dial != nil && !c.ringing && c.answered.IsZero() {
		return "trying"
	}
	if c.answered.IsZero() {
		return "ringing"
	}
	return "live"
}

/* ---------- phones come and go ---------- */

// attach adds a phone that has just connected, unless it is here too often already.
func (s *Server) attach(p *phone) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for q := range s.phones {
		if q.device.ID == p.device.ID {
			n++
		}
	}
	if n >= maxOpen {
		return false
	}
	s.phones[p] = true
	s.refreshSoon()
	return true
}

// hello is a phone's first message. A phone that comes back with the same tab
// gets its call back, and one that wakes up while somebody rings starts ringing.
// It may be back before the server has noticed that its old connection is dead.
func (s *Server) hello(p *phone, m protocol.Up) {
	p.tab = clip(m.Tab, 40)
	s.tell(p)
	for _, c := range s.calls {
		for _, old := range []*phone{c.from, c.to} {
			if old != nil && old != p && old.device.ID == p.device.ID && old.tab == p.tab && p.tab != "" {
				if c.gone[old].IsZero() {
					old.kick()
				}
				delete(c.gone, old)
				if c.from == old {
					c.from = p
				}
				if c.to == old {
					c.to = p
				}
				if c.heard[old] {
					delete(c.heard, old)
					c.heard[p] = true
				}
				p.late = !c.answered.IsZero()
				s.plan(c)
				// Make both ends look for a new path: the network has changed.
				if o := c.other(p); o != nil && c.gone[o].IsZero() {
					s.join(c, p, o)
				} else if c.to == nil { // it still rings. The phone may not know that yet, or it has given up meanwhile and says so now
					p.send(protocol.Down{Type: protocol.Calling, Ref: c.ref, Call: c.id, Peer: c.sees(), State: map[bool]string{true: "ringing", false: "trying"}[c.ringing]})
				}
			}
		}
		if c.to == nil && c.from != p {
			for _, to := range c.callees {
				if to.line == nil && to.person == p.person && p.person != "" {
					s.ring(c, p, to)
				}
			}
		}
	}
}

// detach removes a phone whose connection closed.
func (s *Server) detach(p *phone) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.phones, p)
	for _, c := range s.calls {
		if c.from == p || c.to == p {
			if p.device.ID == "" || c.to == nil && len(c.callees) > 0 && c.callees[0].route != nil {
				s.end(c, p, protocol.WhyLost)
				continue
			}
			c.gone[p] = time.Now().Add(comeBackIn)
			c.backup = nil // never start a paid call for a disconnected caller
			s.plan(c)
		}
		if _, was := c.rings[p]; was {
			delete(c.rings, p)
			if c.backup != nil && len(c.rings) == 0 && !c.callees[0].woken {
				// Losing WiFi can close the socket while there is still
				// time to answer on mobile data. Try the now-closed app.
				to := c.callees[0]
				to.woken = s.wake(c, to)
				if !to.woken {
					s.tryBackup(c)
				}
			}
		}
	}
	s.refreshSoon()
}

/* ---------- what phones say ---------- */

// handle takes one message from a phone.
func (s *Server) handle(p *phone, m protocol.Up) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m.Type != protocol.Hello && m.Type != protocol.Dial && m.Type != protocol.Watch && m.Type != protocol.Ping {
		c := s.calls[m.Call]
		rings := false
		if c != nil {
			_, rings = c.rings[p]
		}
		if c == nil || (c.from != p && c.to != p && !rings) {
			// Too late, or not theirs. A phone that still thinks it is in a call must hear that it is over. One that was
			// away when it ended asks with Media.
			d := protocol.Down{Type: protocol.Stop, Call: m.Call, Why: protocol.WhyHungUp}
			if m.Type == protocol.Media {
				d.Why, d.Say = protocol.WhyLost, sayStop(protocol.WhyLost, "")
			}
			if m.Type != protocol.HangUp && m.Call != "" {
				p.send(d)
			}
			return
		}
		s.inCall(c, p, m)
		return
	}
	switch m.Type {
	case protocol.Hello:
		s.hello(p, m)
	case protocol.Ping:
		p.send(protocol.Down{Type: protocol.Pong})
	case protocol.Watch:
		p.helm = true
		s.tell(p)
	case protocol.Dial:
		s.dial(p, m)
	}
}

func (s *Server) inCall(c *call, p *phone, m protocol.Up) {
	if c.dial != nil && p.device.ID == "" && c.rings[p] != nil {
		switch m.Type {
		case protocol.Media:
			// A 183 can also be an announcement. Only a 180 reports ringing.
			if m.LineReply.Code == 180 || m.LineReply.Code == 183 && c.dial.Progress == 0 {
				c.dial.Progress = m.LineReply.Code
			}
			if m.LineReply.Code == 183 {
				return
			}
		case protocol.HangUp:
			c.dial.LineReply = m.LineReply
		case protocol.Answer:
			c.dial.Wait = int(time.Since(c.dialed) / time.Second)
		}
	}
	switch m.Type {
	case protocol.Answer:
		if to, ok := c.rings[p]; ok && c.to == nil {
			s.answer(c, p, to)
		}
	case protocol.HangUp:
		switch {
		case c.from == p || c.to == p:
			why := protocol.WhyHungUp
			if p.device.ID == "" && m.State != "" {
				why = m.State // a line says more: busy, no-answer, declined, no-line
			}
			s.end(c, p, why)
		case p.device.ID == "": // a line that could not get through says why
			s.end(c, p, cmp.Or(m.State, protocol.WhyDeclined))
		default: // one phone said not now: all of that person's phones stop
			s.decline(c, p)
		}
	case protocol.Signal:
		if o := c.other(p); o != nil && m.Signal != nil && m.Signal.Round == c.round && len(m.Signal.SDP) <= 32<<10 && len(m.Signal.ICE) <= 4<<10 {
			o.send(protocol.Down{Type: protocol.Signal, Call: c.id, Signal: m.Signal})
		}
	case protocol.Sound:
		if o := c.other(p); o != nil && !c.answered.IsZero() && len(m.Sound) <= 24 {
			o.send(protocol.Down{Type: protocol.Sound, Call: c.id, Sound: m.Sound})
		}
	case protocol.Media:
		switch m.State {
		case "ringing":
			if _, ok := c.rings[p]; ok && !c.ringing && c.from != nil {
				c.ringing = true
				c.from.send(protocol.Down{Type: protocol.Calling, Call: c.id, State: "ringing"})
				if c.dial != nil {
					s.refreshSoon()
				}
			}
		case "connected":
			if c.to != nil && (p == c.from || p == c.to) {
				c.heard[p] = true
				if c.answered.IsZero() && c.heard[c.from] && c.heard[c.to] {
					s.live(c)
				} else if p.late {
					p.late = false
					p.send(protocol.Down{Type: protocol.Live, Call: c.id, Limit: s.left(c)})
				}
			}
		case "away":
			// The operator is here, but the telephone it speaks for isn't. For a paid call that's the same as in detach.
			switch {
			case p != c.from || c.to != nil:
			case len(c.callees) > 0 && c.callees[0].route != nil:
				s.end(c, nil, protocol.WhyLost)
			default:
				c.backup = nil
				s.plan(c)
			}
		case "busy":
			s.cannotRing(c, p, protocol.WhyBusy)
		case "failed":
			switch {
			case c.to == nil && p != c.from:
				s.cannotRing(c, p, protocol.WhyOffline)
			case c.to == nil || (p != c.from && p != c.to) || m.Round != c.round:
			case !c.answered.IsZero() && c.round < maxRounds && len(c.gone) == 0:
				s.join(c, p, c.other(p)) // it worked before, so look for a new path
			default:
				s.end(c, nil, protocol.WhyFailed)
			}
		}
	}
}

/* ---------- starting a call ---------- */

func (s *Server) refuse(p *phone, ref, why, say string, until time.Time) *protocol.Down {
	d := protocol.Down{Type: protocol.Refused, Ref: ref, Why: why, Say: say}
	if !until.IsZero() {
		d.Until = &until
	}
	p.send(d)
	return nil
}

func (s *Server) dial(p *phone, m protocol.Up) {
	w, now := s.world(), time.Now()
	me, ok := w.People[p.person]
	if !ok || m.To == nil {
		p.send(protocol.Down{Type: protocol.Error, Ref: m.Ref, Say: "That call didn’t go through. Please try again."})
		return
	}
	for _, c := range s.calls { // no phone dials in the middle of a call: it has left this one, and that was lost on the way
		if c.from == p || c.to == p {
			s.end(c, p, protocol.WhyHungUp)
		}
	}
	p.ref = m.Ref
	now = now.In(w.Loc(me))
	if digits := onlyDigits(m.To.Digits); s.emergency[digits] {
		s.dialEmergency(p, m.Ref, me, digits)
		return
	}
	if m.To.Help && !s.helping(me.ID, p) { // before the look at other calls: those may be on another phone
		s.dialHelp(p, m.Ref, me)
		return
	}
	if s.talking(me.ID) {
		s.refuse(p, m.Ref, protocol.WhyBusy, "This phone is already on a call.", time.Time{})
		return
	}
	if !s.limits.spend("dial "+me.ID, 6) { // ten calls in a row, then one every six seconds
		s.refuse(p, m.Ref, protocol.WhyBusy, "That’s a lot of calls. Wait a moment.", time.Time{})
		return
	}
	digits := onlyDigits(m.To.Digits)
	if digits == testCall && s.dialTest(p, m, me) { // before the crew, whose hours could stand in the way
		return
	}
	contact, found := w.Contact(me.ID, m.To.Contact)
	if digits != "" {
		contact, found = s.byDigits(me, digits)
	}
	if !found {
		d := rules.Decision{Reason: rules.NotInCrew}
		s.logRefused(me, protocol.Peer{Name: cmp.Or(digits, "Somebody"), Number: digits, Via: "number"}, "", string(rules.NotInCrew))
		s.refuse(p, m.Ref, string(rules.NotInCrew), sayMine(d, "", now), time.Time{})
		return
	}
	v := s.may(me, contact, now)
	peer := w.Peer(contact)
	if !v.ok {
		s.logRefused(me, peer, contact.PersonID, v.why)
		if v.message {
			s.allowMessage(p, me, contact.PersonID)
		}
		d := protocol.Down{Type: protocol.Refused, Ref: m.Ref, Why: v.why, Say: v.say, Peer: &peer}
		if !v.until.IsZero() {
			d.Until = &v.until
		}
		if v.message {
			d.Message = messageLong
		}
		p.send(d)
		return
	}
	c := s.newCall(me.HomeID, p, me.ID, protocol.Peer{Name: me.Name, Flag: me.Flag, Grown: me.Grown, Via: "ahoy"})
	c.limit, c.counts = v.mine, counts(w, contact)
	p.send(protocol.Down{Type: protocol.Calling, Ref: m.Ref, Call: c.id, Peer: &peer, State: "trying"})

	if contact.PersonID == "" {
		line, _ := lineOf(w, contact, me.HomeID)
		c.callees = []*callee{{seen: peer, line: &line}}
		s.ringLine(c, contact.Number)
		return
	}
	them := w.People[contact.PersonID]
	theirs, _ := w.Knows(them.ID, me.ID)
	c.callees = []*callee{{person: them.ID, peer: w.Peer(theirs), seen: peer, limit: v.theirs, counts: counts(w, theirs)}}
	c.hadBackup = contact.Fallback != ""
	c.backup = s.backupFor(w, contact)
	if them.AlsoRing {
		s.ringAlong(c, them)
	}
	s.ringAll(c)
}

// An incoming line may ring more than one child. Each has their own name
// for the caller and their own permissions.
func (c *call) calleeFor(person string) *callee {
	for _, to := range c.callees {
		if to.person == person && to.over == nil {
			return to
		}
	}
	return nil
}

// ringAlong adds the captains of a child's home to a call for the child.
func (s *Server) ringAlong(c *call, child store.Person) {
	first := c.calleeFor(child.ID)
	if first == nil {
		return
	}
	for _, cap := range s.world().Captains(child.HomeID) {
		if cap.ID != c.caller && !slices.ContainsFunc(c.callees, func(e *callee) bool { return e.person == cap.ID }) {
			over := protocol.Peer{Name: child.Name, Flag: child.Flag}
			c.callees = append(c.callees, &callee{person: cap.ID, peer: first.peer, seen: protocol.Peer{Name: cap.Name, Flag: cap.Flag, Grown: true, Via: "ahoy"}, over: &over, limit: first.limit})
		}
	}
}

// dialHelp rings every grown-up of the home, whatever the hour.
func (s *Server) dialHelp(p *phone, ref string, me store.Person) {
	w := s.world()
	c := s.newCall(me.HomeID, p, me.ID, protocol.Peer{Name: me.Name, Flag: me.Flag, Grown: me.Grown, Via: "ahoy", Help: true})
	c.help = true
	for _, g := range w.Captains(me.HomeID) {
		if g.ID != me.ID {
			from := protocol.Peer{Name: me.Name, Flag: me.Flag, Grown: me.Grown, Via: "ahoy", Help: true}
			c.callees = append(c.callees, &callee{person: g.ID, peer: from, seen: protocol.Peer{Name: g.Name, Flag: g.Flag, Grown: true, Via: "ahoy"}})
		}
	}
	s.makeWay(c)
	peer := protocol.Peer{Name: "A grown-up", Grown: true, Help: true, Via: "ahoy"}
	p.send(protocol.Down{Type: protocol.Calling, Ref: ref, Call: c.id, Peer: &peer, State: "trying"})
	if len(c.callees) == 0 {
		s.end(c, nil, protocol.WhyOffline)
		return
	}
	s.ringAll(c)
}

// dialEmergency never asks the rules. It works only over a line whose address a
// captain has confirmed; every other phone says plainly that it can't.
func (s *Server) dialEmergency(p *phone, ref string, me store.Person, number string) {
	if l, ok := s.bestLine(me.HomeID, func(l store.Line) bool { return l.Emergency }); ok {
		for _, c := range s.calls { // whatever this person is doing, this is more important
			if c.has(me.ID) {
				s.end(c, nil, protocol.WhyHungUp)
			}
		}
		peer := protocol.Peer{Name: number, Number: number, Grown: true, Via: "number", Help: true}
		c := s.newCall(me.HomeID, p, me.ID, protocol.Peer{Name: me.Name, Flag: me.Flag, Grown: me.Grown, Via: "ahoy", Help: true})
		c.help = true
		c.callees = []*callee{{seen: peer, line: &l}}
		p.send(protocol.Down{Type: protocol.Calling, Ref: ref, Call: c.id, Peer: &peer, State: "trying"})
		s.helped[l.ID] = helped{me.ID, time.Now()}
		s.ringLine(c, number)
		s.shout(me.HomeID, me.Name+" is calling "+number+".")
		return
	}
	s.logRefused(me, protocol.Peer{Name: number, Number: number, Via: "number"}, "", protocol.WhyEmergency)
	s.shout(me.HomeID, me.Name+" tried to call "+number+". This phone can’t.")
	s.refuse(p, ref, protocol.WhyEmergency, emergencyWords(number), time.Time{})
}

// testCall is the test line for 911 that most calling services in the USA have.
// A voice reads out the address that 911 would get. Where the test line has
// another number, 933 still reaches it from every phone of the home.
const testCall = "933"

// dialTest calls the test line. No rule of the house stops it, and it works
// before 911 does, because it is how a captain finds out that 911 may be
// switched on. It says false when this home has no line.
func (s *Server) dialTest(p *phone, m protocol.Up, me store.Person) bool {
	l, ok := s.bestLine(me.HomeID, func(l store.Line) bool { return m.To.Line == "" || l.ID == m.To.Line })
	if !ok || !s.emergency["911"] || s.emergency[l.TestNumber] {
		return false
	}
	peer := protocol.Peer{Name: "911 test line", Number: testCall, Grown: true, Via: "number"}
	c := s.newCall(me.HomeID, p, me.ID, protocol.Peer{Name: me.Name, Flag: me.Flag, Grown: me.Grown, Via: "ahoy"})
	c.test = l.ID
	if !me.Grown { // the test line may be a person at the calling service
		c.limit = 5 * time.Minute
	}
	c.callees = []*callee{{seen: peer, line: &l}}
	p.send(protocol.Down{Type: protocol.Calling, Ref: m.Ref, Call: c.id, Peer: &peer, State: "trying"})
	s.ringLine(c, cmp.Or(l.TestNumber, testCall))
	return true
}

// bestLine picks the line of a home for 911 or its test line. One that calls 911
// comes first, then one that works right now, then one whose address a captain has
// found right, the latest first. A family that has just moved may have checked only one.
func (s *Server) bestLine(home string, fits func(store.Line) bool) (best store.Line, ok bool) {
	if s.trunk == nil {
		return best, false
	}
	most := []int64{-1}
	for _, l := range s.world().Lines {
		if l.HomeID != home || !fits(l) {
			continue
		}
		n := make([]int64, 3)
		if l.Emergency {
			n[0] = 1
		}
		if state, _ := s.trunk.State(l.ID); state == "ready" {
			n[1] = 1
		}
		if !l.Confirmed.IsZero() {
			n[2] = l.Confirmed.UnixMilli()
		}
		if by := cmp.Or(slices.Compare(n, most), strings.Compare(best.ID, l.ID)); by > 0 {
			best, most = l, n
		}
	}
	return best, best.ID != ""
}

// helped remembers an emergency call. When it breaks off, the people who can help
// call back, from a number that is in nobody's crew.
type helped struct {
	person string
	at     time.Time
}

const callBack = 2 * time.Hour

// byDigits finds whom somebody meant: 1 to 9 is a crew key, anything longer a number.
func (s *Server) byDigits(me store.Person, digits string) (store.Contact, bool) {
	w := s.world()
	if len(digits) == 1 {
		if i := int(digits[0] - '1'); i >= 0 && i < len(w.Crew[me.ID]) {
			return w.Crew[me.ID][i], true
		}
		return store.Contact{}, false
	}
	for _, c := range w.Crew[me.ID] {
		if l, _ := lineOf(w, c, me.HomeID); c.Number != "" && c.Number == fullNumber(digits, l.Country) {
			return c, true
		}
	}
	return store.Contact{}, false
}

// verdict is what both families' rules say about one call.
type verdict struct {
	ok           bool
	why, say     string
	until        time.Time
	mine, theirs time.Duration // limits, 0 for none
	message      bool          // may leave a message instead
}

// may asks the caller's rules, and then the rules of the phone that would ring.
func (s *Server) may(me store.Person, c store.Contact, now time.Time) verdict {
	w, name := s.world(), s.world().Peer(c).Name
	d := me.Rules.Decide(w.Ask(c), rules.Out, now, s.friendTime(me))
	if !d.OK {
		return verdict{why: string(d.Reason), say: sayMine(d, name, now), until: d.Until}
	}
	if c.PersonID == "" {
		if _, ok := lineOf(w, c, me.HomeID); !ok || s.trunk == nil {
			return verdict{why: protocol.WhyNoLine, say: sayStop(protocol.WhyNoLine, name)}
		}
		return verdict{ok: true, mine: d.Limit}
	}
	them := w.People[c.PersonID]
	theirs, _ := w.Knows(them.ID, me.ID)
	at := now.In(w.Loc(them))
	t := them.Rules.Decide(w.Ask(theirs), rules.In, at, s.friendTime(them))
	if !t.OK {
		same := me.HomeID == them.HomeID
		v := verdict{why: string(t.Reason), say: sayTheirs(t, name, same, at)}
		resting := t.Reason == rules.Hushed || t.Reason == rules.ClosedHour || t.Reason == rules.NoMinutes
		if same {
			v.until = t.Until
		} else if resting {
			v.why = protocol.WhyTheirRest
		} else {
			v.why = string(rules.NotYet)
		}
		v.message = resting && s.takesMessages(them)
		return v
	}
	return verdict{ok: true, mine: d.Limit, theirs: t.Limit}
}

func (s *Server) takesMessages(p store.Person) bool {
	return p.TakesMessages && s.world().Homes[p.HomeID].KeepMessages > 0 && !s.full()
}

func (s *Server) newCall(home string, from *phone, caller string, as protocol.Peer) *call {
	c := &call{id: store.NewID(), home: home, ref: from.ref, from: from, caller: caller, as: as, rings: map[*phone]*callee{}, heard: map[*phone]bool{}, gone: map[*phone]time.Time{}, started: time.Now()}
	s.calls[c.id] = c
	s.refreshSoon()
	return c
}

/* ---------- ringing ---------- */

func (s *Server) ring(c *call, p *phone, to *callee) {
	if _, on := c.rings[p]; on {
		return
	}
	c.rings[p] = to
	p.send(protocol.Down{Type: protocol.Ring, Call: c.id, Peer: &to.peer, For: to.over})
}

func (s *Server) ringAll(c *call) {
	sleeping := false
	for _, to := range c.callees {
		if !c.help && to.over == nil && s.talkingExcept(to.person, c) {
			s.end(c, nil, protocol.WhyBusy)
			return
		}
		for p := range s.phones {
			if p.person == to.person && p.tab != "" && (c.help || to.over == nil || !s.talking(to.person)) {
				s.ring(c, p, to)
			}
		}
		to.woken = s.wake(c, to)
		sleeping = sleeping || to.woken
	}
	if len(c.rings) == 0 && !sleeping {
		if !s.tryBackup(c) {
			s.end(c, nil, protocol.WhyOffline)
		}
		return
	}
	s.plan(c)
}

// ringLine calls out over a line. The line answers like any other phone.
func (s *Server) ringLine(c *call, number string) {
	to := c.callees[0]
	if !c.help && c.test == "" {
		c.dialed = time.Now()
		c.dial = &protocol.DialAttempt{Backup: to.route != nil, After: int(c.dialed.Sub(c.started) / time.Second)}
	}
	p := &phone{home: c.home, tab: "line"}
	p.send = s.trunk.Dial(*to.line, number, func(m protocol.Up) { m.Call = c.id; s.handle(p, m) })
	p.kick = func() {}
	c.rings[p] = to
	s.plan(c)
}

// cannotRing takes one phone out of a call it can't ring for. The others go on.
func (s *Server) cannotRing(c *call, p *phone, why string) {
	if _, on := c.rings[p]; !on || c.to != nil {
		return
	}
	delete(c.rings, p)
	if why == protocol.WhyBusy {
		c.backup = nil
	}
	if len(c.rings) == 0 && !slices.ContainsFunc(c.callees, func(e *callee) bool { return e.woken }) {
		if !s.tryBackup(c) {
			s.end(c, nil, why)
		}
	}
}

// decline stops all of one person's phones. When nobody is left to ring, the
// caller hears it.
func (s *Server) decline(c *call, p *phone) {
	who := c.rings[p]
	for q, to := range c.rings {
		if to == who {
			delete(c.rings, q)
			if q != p {
				q.send(protocol.Down{Type: protocol.Stop, Call: c.id, Why: protocol.WhyElsewhere})
			}
		}
	}
	c.callees = slices.DeleteFunc(c.callees, func(e *callee) bool { return e == who })
	if who.over == nil && !c.help || len(c.callees) == 0 {
		c.callees = append([]*callee{who}, c.callees...)
		s.end(c, p, protocol.WhyDeclined)
	}
}

/* ---------- talking ---------- */

func (s *Server) answer(c *call, p *phone, to *callee) {
	c.backup = nil
	c.to, c.who = p, to
	delete(c.rings, p)
	for q := range c.rings {
		q.send(protocol.Down{Type: protocol.Stop, Call: c.id, Why: protocol.WhyElsewhere})
	}
	clear(c.rings)
	c.started = time.Now()
	s.settle(c)
	s.join(c, p, c.from)
	s.plan(c)
	s.refreshSoon()
}

// join tells both phones to connect. The phone that answered makes the offer,
// so no phone reveals its network address before somebody has said hello.
func (s *Server) join(c *call, offer, other *phone) {
	c.heard = map[*phone]bool{}
	c.round++
	caller, callee := c.who.peer, c.who.seen
	seenBy := func(p *phone) *protocol.Peer {
		if p == c.from {
			return &callee
		}
		return &caller
	}
	for _, p := range []*phone{other, offer} {
		d := protocol.Down{Type: protocol.Join, Call: c.id, Peer: seenBy(p), Offer: p == offer, Round: c.round, ICE: s.iceServers(c.id + "-" + p.device.ID), Limit: s.left(c)}
		if p == c.from {
			d.Ref = c.ref // it may not know the call's id yet
		}
		p.send(d)
	}
}

func (s *Server) live(c *call) {
	now := time.Now()
	c.answered = now
	if c.test != "" {
		s.save("remember a test call", func(tx *store.Tx) error { return tx.LineTested(c.test, now) })
	}
	c.setEnds()
	for _, p := range []*phone{c.from, c.to} {
		p.send(protocol.Down{Type: protocol.Live, Call: c.id, Limit: s.left(c)})
	}
	s.plan(c)
	s.refreshSoon()
}

func (s *Server) left(c *call) int {
	if c.ends.IsZero() {
		return 0
	}
	return max(1, int(time.Until(c.ends).Round(time.Second)/time.Second))
}

// setEnds works out when a call must end: at the first of both people's limits.
func (c *call) setEnds() {
	c.ends = time.Time{}
	for _, l := range []time.Duration{c.limit, c.who.limit} {
		if l > 0 && !c.help && (c.ends.IsZero() || c.answered.Add(l).Before(c.ends)) {
			c.ends = c.answered.Add(l)
		}
	}
}

// more gives a running call extra time, as far as one home may: it moves the
// limit of its own people, and the other family's limit stays as it is. It says
// how much longer the call lasts now.
func (s *Server) more(c *call, home string, d time.Duration) time.Duration {
	if c.ends.IsZero() || c.answered.IsZero() {
		return 0
	}
	was := c.ends
	people := s.world().People
	if c.limit > 0 && people[c.caller].HomeID == home {
		c.limit += d
	}
	if c.who.limit > 0 && people[c.who.person].HomeID == home {
		c.who.limit += d
	}
	s.retime(c)
	return c.ends.Sub(was)
}

// next is when something about this call must happen, and what.
func (c *call) next() (at time.Time, why string) {
	soonest := func(t time.Time, w string) {
		if !t.IsZero() && (at.IsZero() || t.Before(at)) {
			at, why = t, w
		}
	}
	for _, t := range c.gone {
		soonest(t, protocol.WhyLost)
	}
	switch {
	case c.to == nil:
		soonest(c.started.Add(ringFor), protocol.WhyNoAnswer)
		if c.backup != nil {
			soonest(c.started.Add(appFirst), tryNumber)
		}
	case c.answered.IsZero():
		soonest(c.started.Add(connectIn), protocol.WhyFailed)
	case !c.ends.IsZero() && !c.warned && c.ends.Sub(c.answered) > warnBefore+30*time.Second:
		soonest(c.ends.Add(-warnBefore), protocol.Warn)
	default:
		soonest(c.ends, protocol.WhyTimeUp)
	}
	return at, why
}

// plan sets one timer for whatever comes next.
func (s *Server) plan(c *call) {
	if c.timer != nil {
		c.timer.Stop()
	}
	at, _ := c.next()
	if at.IsZero() {
		return
	}
	c.timer = time.AfterFunc(time.Until(at), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.calls[c.id] != c {
			return
		}
		at, why := c.next()
		if at.IsZero() || time.Until(at) > 0 {
			s.plan(c) // the plan has changed since
			return
		}
		if why == tryNumber {
			if !s.tryBackup(c) {
				s.plan(c)
			}
			return
		}
		if why == protocol.Warn {
			c.warned = true
			for _, p := range []*phone{c.from, c.to} {
				p.send(protocol.Down{Type: protocol.Warn, Call: c.id, Limit: s.left(c)})
			}
			s.plan(c)
			return
		}
		s.end(c, nil, why)
	})
}

// end finishes a call. by is the phone that ended it, or nil for the server.
func (s *Server) end(c *call, by *phone, why string) {
	if s.calls[c.id] != c {
		return
	}
	delete(s.calls, c.id)
	if c.timer != nil {
		c.timer.Stop()
	}
	name := "They"
	first := c.who
	if first == nil && len(c.callees) > 0 {
		first = c.callees[0]
	}
	if first != nil {
		name = first.seen.Name
	}
	for q := range c.rings {
		if q != by {
			q.send(protocol.Down{Type: protocol.Stop, Call: c.id, Why: cmp.Or(map[bool]string{true: protocol.WhyHungUp}[by == c.from], why)})
		}
	}
	if c.from != nil && c.from != by {
		d := protocol.Down{Type: protocol.Stop, Call: c.id, Why: why, Say: sayStop(why, name)}
		if c.test != "" && c.to == nil {
			d.Say = noTest
		}
		if say := sayNoHelp(why); c.help && c.to == nil && (first == nil || first.line == nil) && say != "" {
			d.Say = say
		}
		if first != nil && c.to == nil && !c.help && first.person != "" && c.caller != "" {
			if p, ok := s.world().People[first.person]; ok && s.takesMessages(p) && why != protocol.WhyRemoved {
				s.allowMessage(c.from, s.world().People[c.caller], p.ID)
				d.Message = messageLong
			}
		}
		c.from.send(d)
	}
	if c.to != nil && c.to != by {
		c.to.send(protocol.Down{Type: protocol.Stop, Call: c.id, Why: why, Say: sayStop(why, c.as.Name)})
	}
	if c.to == nil {
		s.settle(c)
	}
	s.logCall(c, first, why)
	if kid, ok := s.world().People[c.caller]; ok && c.help && c.to == nil && (first == nil || first.line == nil) {
		s.missedHelp(kid)
	}
	s.refreshSoon()
}

// counts says whether a call with this contact uses up friend minutes.
func counts(w *store.World, c store.Contact) bool {
	ask := w.Ask(c)
	return !ask.Grown && !ask.Family
}

func (s *Server) logCall(c *call, to *callee, why string) {
	if c.dial != nil && c.to == nil {
		c.dial.Wait = int(time.Since(c.dialed) / time.Second)
	}
	e := store.Call{ID: c.id, FromID: c.caller, From: c.as, Started: c.started, Why: why, Dial: c.dial}
	if c.hadBackup && c.dial == nil && c.to == nil {
		e.Dial = &protocol.DialAttempt{Backup: true, Skipped: true, After: int(time.Since(c.started) / time.Second)}
	}
	var spend []string // whose friend minutes it uses up
	if c.counts && !c.help {
		spend = append(spend, c.caller)
	}
	if to != nil {
		e.ToID, e.To = to.person, to.seen
		e.To.Help = c.help
		if to.counts && to.over == nil && !c.help {
			spend = append(spend, to.person)
		}
		if c.caller == "" && to.over == nil {
			e.From = to.peer // the right crew entry when several phones rang
		} else if to.peer.Name != "" && !c.help {
			e.From.Name, e.From.Number = cmp.Or(to.peer.Name, c.as.Name), to.peer.Number
		}
	}
	if !c.answered.IsZero() {
		e.Seconds = int((time.Since(c.answered) + time.Second - 1) / time.Second)
	}
	w := s.world()
	s.save("log a call", func(tx *store.Tx) error {
		for _, id := range spend {
			if p, ok := w.People[id]; ok && e.Seconds > 0 {
				if err := tx.AddFriendTime(id, c.answered.In(w.Loc(p)).Format(time.DateOnly), time.Duration(e.Seconds)*time.Second); err != nil {
					return err
				}
			}
		}
		return tx.AddCall(e)
	})
}

// missedHelp leaves a card at the Helm that stays until a captain has seen it.
func (s *Server) missedHelp(kid store.Person) {
	s.save("remember a call for help", func(tx *store.Tx) error {
		asks, err := tx.Asks(kid.ID)
		if err != nil {
			return err
		}
		for _, a := range asks {
			if a.Kind == protocol.AskHelp {
				if err := tx.DeleteAsk(a.ID); err != nil {
					return err
				}
			}
		}
		return tx.AddAsk(store.Ask{ID: store.NewID(), PersonID: kid.ID, Kind: protocol.AskHelp, Created: time.Now()})
	})
}

func (s *Server) logRefused(me store.Person, peer protocol.Peer, to, why string) {
	peer.Contact = ""
	s.save("log a refused call", func(tx *store.Tx) error {
		return tx.AddCall(store.Call{ID: store.NewID(), FromID: me.ID, ToID: to, From: protocol.Peer{Name: me.Name, Flag: me.Flag, Grown: me.Grown, Via: "ahoy"}, To: peer, Started: time.Now(), Why: why})
	})
	s.refreshSoon()
}

func (s *Server) allowMessage(p *phone, from store.Person, to string) {
	theirs, _ := s.world().Knows(to, from.ID)
	peer := s.world().Peer(theirs)
	s.tickets[p.device.ID] = ticket{person: to, from: peer, caller: from.ID, until: time.Now().Add(messageIn)}
}

/* ---------- calls that come in over a line ---------- */

// ErrRefused is what a line gets when a call may not come in.
var ErrRefused = errors.New("refused")

// FromLine rings the people a line belongs to. The line plays the caller's
// phone: send takes what the server says to it, and the function it gets back
// takes what it says to the server. Only numbers in the crew get through.
func (s *Server) FromLine(lineID, number, name string, send func(protocol.Down)) (up func(protocol.Up), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.world()
	line, ok := w.Lines[lineID]
	if !ok {
		return nil, ErrRefused
	}
	from := &phone{home: line.HomeID, tab: "line", send: send, kick: func() {}}
	number = fullNumber(number, line.Country)
	if h := s.helped[line.ID]; time.Since(h.at) < callBack {
		if _, known := s.fromNumber(w, h.person, line, number); !known {
			return s.callBack(line, h.person, number, from)
		}
	}
	var callees []*callee
	var along []store.Person
	why := string(rules.NotInCrew)
	for _, id := range line.Rings {
		p, ok := w.People[id]
		if !ok || p.HomeID != line.HomeID {
			continue
		}
		contact, known := s.fromNumber(w, p.ID, line, number)
		peer := protocol.Peer{Name: cmp.Or(cleanName(name), number, "Somebody"), Number: number, Via: "number"}
		ask := rules.Contact{}
		if known {
			peer, ask = w.Peer(contact), w.Ask(contact)
			peer.Via = "number"
		}
		d := p.Rules.Decide(ask, rules.In, time.Now().In(w.Loc(p)), s.friendTime(p))
		if !d.OK {
			if known {
				why = string(d.Reason)
			}
			s.save("log a refused call", func(tx *store.Tx) error {
				return tx.AddCall(store.Call{ID: store.NewID(), ToID: p.ID, From: peer, To: protocol.Peer{Name: p.Name, Flag: p.Flag, Grown: p.Grown}, Started: time.Now(), Why: string(d.Reason)})
			})
			continue
		}
		callees = append(callees, &callee{person: p.ID, peer: peer, seen: protocol.Peer{Name: p.Name, Flag: p.Flag, Grown: p.Grown, Via: "ahoy"}, limit: d.Limit, counts: counts(w, contact), route: s.configuredBackup(w, contact)})
		if p.AlsoRing {
			along = append(along, p)
		}
	}
	if len(callees) == 0 {
		s.refreshSoon()
		return nil, errors.Join(ErrRefused, errors.New(why))
	}
	c := s.newCall(line.HomeID, from, "", callees[0].peer)
	c.callees = callees
	for _, p := range along {
		s.ringAlong(c, p)
	}
	s.ringAll(c)
	if s.calls[c.id] != c {
		return nil, errors.Join(ErrRefused, errors.New(protocol.WhyBusy))
	}
	return func(m protocol.Up) { m.Call = c.id; s.handle(from, m) }, nil
}

// callBack rings whoever called for help, and every captain, whatever the rules say.
func (s *Server) callBack(line store.Line, person, number string, from *phone) (func(protocol.Up), error) {
	w := s.world()
	who := append([]store.Person{w.People[person]}, w.Captains(line.HomeID)...)
	peer := protocol.Peer{Name: cmp.Or(number, "Emergency services"), Number: number, Grown: true, Via: "number", Help: true}
	c := s.newCall(line.HomeID, from, "", peer)
	c.help = true
	for _, p := range who {
		if p.ID != "" && !slices.ContainsFunc(c.callees, func(e *callee) bool { return e.person == p.ID }) {
			c.callees = append(c.callees, &callee{person: p.ID, peer: peer, seen: protocol.Peer{Name: p.Name, Flag: p.Flag, Grown: p.Grown, Via: "ahoy"}})
		}
	}
	s.ringAll(c)
	if s.calls[c.id] != c {
		return nil, errors.Join(ErrRefused, errors.New(protocol.WhyOffline))
	}
	return func(m protocol.Up) { m.Call = c.id; s.handle(from, m) }, nil
}

/* ---------- small questions ---------- */

func (s *Server) talking(person string) bool { return s.talkingExcept(person, nil) }

func (s *Server) talkingExcept(person string, not *call) bool {
	for _, c := range s.calls {
		if c != not && c.has(person) {
			return true
		}
	}
	return false
}

// same is whether two connections belong to one phone. An app that was opened again has a new one.
func same(a, b *phone) bool {
	return a == b || a != nil && b != nil && a.device.ID != "" && a.device.ID == b.device.ID
}

// helping is whether somebody is in a call for help already, on another phone than p. A phone that asks for help isn't
// in a call any more, whatever the server thinks.
func (s *Server) helping(person string, p *phone) bool {
	for _, c := range s.calls {
		if c.help && c.has(person) && !same(c.from, p) && !same(c.to, p) {
			return true
		}
	}
	return false
}

// makeWay ends what would keep a call for help from being heard: the caller's calls with the grown-ups it rings. The app
// shows a call for help over another call, but a home phone in a call can only knock. Every other call goes on, because
// whoever is there may help.
func (s *Server) makeWay(help *call) {
	rings := func(e *callee) bool {
		return slices.ContainsFunc(help.callees, func(g *callee) bool { return g.person == e.person })
	}
	for _, c := range s.calls {
		if c == help || !c.has(help.caller) {
			continue
		}
		others := c.callees
		if c.who != nil {
			others = []*callee{c.who}
		}
		if same(c.from, help.from) || same(c.to, help.from) || rings(&callee{person: c.caller}) || slices.ContainsFunc(others, rings) {
			s.end(c, nil, protocol.WhyHungUp)
		}
	}
}

// has is whether somebody is in this call. A phone that only rings is not.
func (c *call) has(person string) bool {
	return c.caller == person || c.who != nil && c.who.person == person
}

func onlyDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, clip(s, 40))
}

// fullNumber writes a number with its country code, so that one person has one
// number however it is dialed. Short numbers are extensions and stay as they are.
func fullNumber(number, country string) string {
	digits := onlyDigits(number)
	if strings.HasPrefix(strings.TrimSpace(number), "+") {
		return digits
	}
	digits = strings.TrimPrefix(digits, "011")
	switch {
	case len(digits) < 7 || country == "":
		return digits
	case strings.HasPrefix(digits, "00"):
		return digits[2:]
	case country == "1" && len(digits) == 10:
		return "1" + digits
	case country != "1" && strings.HasPrefix(digits, "0"):
		return country + digits[1:]
	}
	return digits
}

func clip(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}
