package server

import (
	"cmp"
	"slices"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

const (
	logLines    = 100 // how much of the call log the Helm shows
	recentCalls = 30  // and how much of it a phone
)

// phoneView is everything one phone may know.
func (s *Server) phoneView(me store.Person, d store.Device) *protocol.Phone {
	w := s.world()
	v := &protocol.Phone{V: protocol.Version, Server: s.cfg.Version, Build: s.build, Device: d.ID, Home: w.Homes[me.HomeID].Name, TZ: w.Homes[me.HomeID].TZ, Look: me.Look, Now: s.nowFor(me), Crew: []protocol.Mate{}, Messages: s.messagesFor(me.ID), Calls: s.callsFor(me), Today: s.today(me), Asks: slices.DeleteFunc(s.asksFor(me.ID), notAsked)}
	v.You.ID, v.You.Name, v.You.Flag, v.You.Grown, v.You.Captain, v.You.Chose = me.ID, me.Name, me.Flag, me.Grown, me.Captain, me.ChoseFlag
	v.You.Locked, v.You.Private = s.locked(d, me), me.PrivateMessages
	if !me.Grown {
		for _, c := range w.Captains(me.HomeID) {
			v.Captains = append(v.Captains, c.Name)
		}
		slices.Sort(v.Captains)
	}
	if s.cfg.Push != nil {
		v.PushKey = s.cfg.Push.PublicKey()
	}
	works := false // a line that calls 911
	for _, l := range w.Lines {
		if l.HomeID != me.HomeID || s.trunk == nil {
			continue
		}
		v.Emergency = v.Emergency || l.Emergency
		if state, _ := s.trunk.State(l.ID); l.Emergency && state == "ready" {
			works = true
		}
		if l.Number != "" && slices.Contains(l.Rings, me.ID) && (v.Number == "" || l.Number < v.Number) {
			v.Number = l.Number
		}
	}
	v.EmergencyDown = v.Emergency && !works
	if n := s.cfg.Emergency[0]; n != "911" {
		v.EmergencyNumber = n
	}
	here := s.here()
	now := time.Now().In(w.Loc(me))
	for i, c := range w.Crew[me.ID] {
		p := w.Peer(c)
		m := protocol.Mate{ID: c.ID, Name: p.Name, Flag: p.Flag, Grown: c.Grown, Via: p.Via, Here: here[c.PersonID] && knownBack(w, c), Break: c.Break}
		if them := w.People[c.PersonID]; c.PersonID != "" {
			m.Boss = them.Captain && them.HomeID == me.HomeID
		}
		if i < 9 {
			m.Key = i + 1
		}
		can := s.may(me, c, now)
		m.Backup = can.ok && s.backupFor(w, c) != nil
		m.Can, m.Why, m.Say = can.ok, can.why, can.say
		if !can.until.IsZero() {
			m.Until = &can.until
		}
		v.Crew = append(v.Crew, m)
	}
	return v
}

// knownBack says whether the other person still has this one in their crew. When
// their family has taken its yes back, nobody here sees any more if they are around.
func knownBack(w *store.World, c store.Contact) bool {
	back, ok := w.Knows(c.PersonID, c.OwnerID)
	return ok && (back.In || back.Out)
}

// here says who has a phone switched on.
func (s *Server) here() map[string]bool {
	on := map[string]bool{}
	for p := range s.phones {
		if p.person != "" {
			on[p.person] = true
		}
	}
	return on
}

func (s *Server) messagesFor(person string) []protocol.Message {
	list := []protocol.Message{}
	var ms []store.Message
	_ = s.db.Do(func(tx *store.Tx) (err error) { ms, err = tx.Messages(person); return err })
	for _, m := range ms {
		list = append(list, protocol.Message{ID: m.ID, From: m.From, At: m.Created, Seconds: m.Seconds, Wave: m.Wave, Heard: m.Heard, Listened: m.Listened})
	}
	return list
}

// callsFor lists a phone's newest calls. Strangers who tried stay out of it; a
// captain finds them in the Helm's log.
func (s *Server) callsFor(me store.Person) []protocol.Recent {
	w, list := s.world(), []protocol.Recent{}
	var cs []store.Call
	_ = s.db.Do(func(tx *store.Tx) (err error) { cs, err = tx.CallsOf(me.ID, recentCalls); return err })
	for _, c := range cs {
		r := protocol.Recent{ID: c.ID, Peer: c.To, Out: c.FromID == me.ID, At: c.Started, Seconds: c.Seconds, Why: c.Why}
		other := c.ToID
		if !r.Out {
			r.Peer, other = c.From, c.FromID
		}
		contact := r.Peer.Contact
		r.Peer.Contact = ""
		now, known := w.Knows(me.ID, other)
		if other == "" && r.Peer.Number != "" {
			now, known = w.KnowsNumber(me.ID, r.Peer.Number)
			// A captain can combine the old "Dad cell" entry with Dad's
			// app. Redial his one flag, without showing the old digits or
			// turning refused calls from strangers into crew history.
			if !known && contact != "" {
				for _, entry := range w.Crew[me.ID] {
					if entry.Fallback == r.Peer.Number {
						now, known = entry, true
						break
					}
				}
			}
		} else if !r.Out && other == "" && r.Peer.Via == "number" && contact != "" {
			now, known = w.Contact(me.ID, contact)
		}
		if known {
			via := r.Peer.Via
			r.Peer = w.Peer(now)
			if via == "number" {
				r.Peer.Via = via
			}
		}
		if known || c.Seconds > 0 {
			list = append(list, r)
		}
	}
	return list
}

func (s *Server) today(me store.Person) []protocol.Slot {
	return plan(me, time.Now().In(s.world().Loc(me)))
}

func plan(me store.Person, day time.Time) []protocol.Slot {
	list := []protocol.Slot{}
	for _, b := range me.Rules.Day(day) {
		list = append(list, protocol.Slot{Start: b.Start, Mode: b.Mode, Who: me.Rules.Who[b.Mode]})
	}
	return list
}

func (s *Server) asksFor(person string) []protocol.Ask {
	list := []protocol.Ask{}
	var as []store.Ask
	_ = s.db.Do(func(tx *store.Tx) (err error) { as, err = tx.Asks(person); return err })
	for _, a := range as {
		v := protocol.Ask{ID: a.ID, Kind: a.Kind, Name: a.Name, At: a.Created}
		if a.Kind == protocol.AskMet {
			w := s.world()
			v.Digits, v.Home = a.Note, w.Homes[w.People[a.FriendID].HomeID].Name
		}
		list = append(list, v)
	}
	return list
}

// helmView is everything a captain may see: their own home only.
func (s *Server) helmView(me store.Person, device string) *protocol.Helm {
	w := s.world()
	h := w.Homes[me.HomeID]
	v := &protocol.Helm{
		Home:   protocol.Home{ID: h.ID, Name: h.Name, TZ: h.TZ, KeepLog: h.KeepLog, KeepMessages: h.KeepMessages, Code: h.Code != nil},
		People: []protocol.Person{}, Live: []protocol.LiveCall{}, Log: []protocol.LogEntry{}, Invites: []protocol.Invite{}, Lines: []protocol.Line{},
		Server: protocol.ServerStatus{Version: s.cfg.Version, URL: s.cfg.URL, Secure: len(s.cfg.URL) > 8 && s.cfg.URL[:8] == "https://", Relay: s.cfg.Relay, Owner: w.Owner == h.ID},
	}
	if v.Server.Owner {
		v.Server.Others = neighbors(w)
		v.Server.Box, v.Server.Full = s.cfg.Box != "", s.full()
		if s.cfg.Update != nil {
			s.cfg.Update.Look(false)
			u := s.cfg.Update.Now()
			v.Server.Update = &u
		}
		for _, p := range s.pairs {
			if p.box && !p.decided() {
				v.Waiting = append(v.Waiting, protocol.NewPhone{Code: p.code, Name: p.name})
			}
		}
		slices.SortFunc(v.Waiting, func(a, b protocol.NewPhone) int { return cmp.Compare(a.Code, b.Code) })
	}
	var people []store.Person
	var log []store.Call
	var invites []store.Invite
	devices := map[string][]store.Device{}
	if err := s.db.Do(func(tx *store.Tx) (err error) {
		if people, err = tx.People(h.ID); err != nil {
			return err
		}
		for _, p := range people {
			if devices[p.ID], err = tx.Devices(p.ID); err != nil {
				return err
			}
		}
		if invites, err = tx.Invites(h.ID); err != nil {
			return err
		}
		if v.Server.Owner {
			if v.Server.Copied, err = Copied(tx); err != nil {
				return err
			}
			if v.Server.Restored, err = moment(tx, store.RestoredKey); err != nil {
				return err
			}
		}
		log, err = tx.Calls(h.ID, time.Time{}, logLines+1)
		return err
	}); err != nil {
		s.log.Error("cannot read the home", "error", err)
		return v
	}
	if v.More = len(log) > logLines; v.More {
		log = log[:logLines]
	}
	online := map[string]bool{}
	for p := range s.phones {
		online[p.device.ID] = true
	}
	inHome := map[string]bool{}
	for _, p := range people {
		inHome[p.ID] = true
		pv := protocol.Person{ID: p.ID, Name: p.Name, Flag: p.Flag, Grown: p.Grown, Captain: p.Captain, Rules: p.Rules, AlsoRing: p.AlsoRing, TakesMessages: p.TakesMessages, PrivateMessages: p.PrivateMessages, Above: above(me, p), Chose: p.ChoseFlag, Look: p.Look, Now: s.nowFor(p), Crew: []protocol.Contact{}, Devices: []protocol.Device{}, Messages: []protocol.Message{}, Asks: s.asksFor(p.ID)}
		now := time.Now().In(h.Loc())
		pv.Today, pv.School, pv.Tomorrow = plan(p, now), p.Rules.SchoolDay(now), p.Rules.SchoolDay(now.AddDate(0, 0, 1))
		pv.Friends = s.friendWeek(p, now)
		for _, c := range w.Crew[p.ID] {
			peer, ask := w.Peer(c), w.Ask(c)
			d := p.Rules.Decide(ask, rules.In, now, s.friendTime(p))
			cv := protocol.Contact{ID: c.ID, Name: peer.Name, Flag: peer.Flag, Grown: c.Grown, Via: peer.Via, Number: c.Number, In: c.In, Out: c.Out, Always: c.Always, Max: c.Max, Break: c.Break, Family: ask.Family, Waiting: ask.Waiting, Can: d.OK, Why: string(d.Reason)}
			if them := w.People[c.PersonID]; c.PersonID != "" && them.HomeID != h.ID {
				cv.Home = w.Homes[them.HomeID].Name
			} else {
				cv.Person = c.PersonID
				if c.Fallback != "" {
					cv.Fallback = &protocol.Fallback{Number: c.Fallback, Line: c.LineID, Incoming: c.FallbackIn, Ready: s.backupFor(w, c) != nil}
				} else if c.Number != "" {
					cv.Line = c.LineID
				}
			}
			if ask.Waiting { // their captains have a card about it, with the same digits
				for _, a := range s.asksFor(c.PersonID) {
					if a.Kind == protocol.AskMet && s.askedBy(a.ID, p.ID) {
						cv.Digits = a.Digits
					}
				}
			}
			pv.Crew = append(pv.Crew, cv)
		}
		for _, d := range devices[p.ID] {
			pv.Devices = append(pv.Devices, protocol.Device{ID: d.ID, Name: d.Name, Kind: d.Kind, App: d.App, NoKeys: d.NoKeys, Online: online[d.ID], Push: d.Push != "", LastSeen: d.LastSeen.Truncate(time.Minute), This: d.ID == device})
		}
		// A grown-up's messages are their own. Captains see the children's, unless
		// they made them private.
		if w.Reads(me, p) {
			pv.Messages = s.messagesFor(p.ID)
		}
		v.People = append(v.People, pv)
	}
	for _, c := range s.calls {
		for _, l := range s.liveFor(c, inHome) {
			v.Live = append(v.Live, l)
		}
	}
	slices.SortFunc(v.Live, func(a, b protocol.LiveCall) int {
		return cmp.Or(a.Started.Compare(b.Started), cmp.Compare(a.ID+a.Person, b.ID+b.Person))
	})
	v.Log = logView(log, inHome)
	for _, i := range invites {
		v.Invites = append(v.Invites, protocol.Invite{ID: i.ID, Kind: i.Kind, For: i.PersonID, Name: i.Name, Always: i.Always, Expires: i.Expires})
	}
	for _, l := range w.Lines {
		if l.HomeID == h.ID {
			v.Lines = append(v.Lines, s.lineView(l))
		}
	}
	slices.SortFunc(v.Lines, func(a, b protocol.Line) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
	return v
}

// logView writes the log once for each person of a home who is in a call.
func logView(log []store.Call, inHome map[string]bool) []protocol.LogEntry {
	list := []protocol.LogEntry{}
	for _, c := range log {
		if inHome[c.FromID] {
			list = append(list, protocol.LogEntry{ID: c.ID, Person: c.FromID, Peer: c.To, Out: true, At: c.Started, Seconds: c.Seconds, Why: c.Why, Dial: c.Dial})
		}
		if inHome[c.ToID] {
			list = append(list, protocol.LogEntry{ID: c.ID, Person: c.ToID, Peer: c.From, At: c.Started, Seconds: c.Seconds, Why: c.Why})
		}
	}
	return list
}

// friendWeek is how many minutes with friends each of the last seven days had.
func (s *Server) friendWeek(p store.Person, now time.Time) []int {
	week := make([]int, 7)
	_ = s.db.Do(func(tx *store.Tx) error {
		days, err := tx.FriendTime(p.ID)
		for i := range week {
			week[i] = int((days[now.AddDate(0, 0, i-6).Format(time.DateOnly)] + 59*time.Second) / time.Minute)
		}
		return err
	})
	return week
}

// askedBy says whether a question about a new friend is about this one.
func (s *Server) askedBy(ask, friend string) bool {
	var a store.Ask
	err := s.db.Do(func(tx *store.Tx) (err error) { a, err = tx.Ask(ask); return err })
	return err == nil && a.FriendID == friend
}

// neighbors lists the other families on the server, for the one that runs it.
func neighbors(w *store.World) []protocol.Neighbor {
	var list []protocol.Neighbor
	for id, h := range w.Homes {
		if id == w.Owner {
			continue
		}
		n := protocol.Neighbor{ID: id, Name: h.Name}
		for _, p := range w.People {
			if p.HomeID == id {
				n.People++
			}
		}
		list = append(list, n)
	}
	slices.SortFunc(list, func(a, b protocol.Neighbor) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
	return list
}

func (s *Server) lineView(l store.Line) protocol.Line {
	v := protocol.Line{ID: l.ID, Name: l.Name, Server: l.Server, Transport: l.Transport, User: l.User, AuthUser: l.AuthUser, CallerID: l.CallerID, Country: l.Country, Prefix: l.Prefix, Register: l.Register, Rings: l.Rings, Emergency: l.Emergency, Address: l.Address, Number: l.Number, TestNumber: l.TestNumber, State: "error", Problem: "This server can’t use lines."}
	if v.Rings == nil {
		v.Rings = []string{}
	}
	if !l.Tested.IsZero() {
		v.Tested = &l.Tested
	}
	if !l.Confirmed.IsZero() {
		v.Confirmed = &l.Confirmed
	}
	if s.trunk != nil {
		v.State, v.Problem = s.trunk.State(l.ID)
	}
	return v
}

// liveFor describes a running call for each person of a home who is in it.
func (s *Server) liveFor(c *call, inHome map[string]bool) []protocol.LiveCall {
	var list []protocol.LiveCall
	to := c.who
	if to == nil && len(c.callees) > 0 {
		to = c.callees[0]
	}
	if to == nil {
		return nil
	}
	l := protocol.LiveCall{ID: c.id, State: c.state(), Started: c.started, Ends: c.ends}
	if !c.answered.IsZero() {
		l.Started = c.answered
	}
	if inHome[c.caller] {
		l.Person, l.Peer, l.Out = c.caller, to.seen, true
		list = append(list, l)
	}
	if inHome[to.person] {
		l.Person, l.Peer, l.Out = to.person, to.peer, false
		list = append(list, l)
	}
	return list
}
