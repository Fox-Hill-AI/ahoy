package server

import (
	"cmp"
	"slices"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

const logLines = 100 // how much of the call log the Helm shows

// phoneView is everything one phone may know.
func (s *Server) phoneView(me store.Person, d store.Device) *protocol.Phone {
	w := s.world()
	v := &protocol.Phone{V: protocol.Version, Server: s.cfg.Version, Device: d.ID, Home: w.Homes[me.HomeID].Name, TZ: w.Homes[me.HomeID].TZ, Look: me.Look, Now: s.nowFor(me), Crew: []protocol.Mate{}, Messages: s.messagesFor(me.ID)}
	v.You.ID, v.You.Name, v.You.Flag, v.You.Grown, v.You.Captain = me.ID, me.Name, me.Flag, me.Grown, me.Captain
	if s.cfg.Push != nil {
		v.PushKey = s.cfg.Push.PublicKey()
	}
	for _, l := range w.Lines {
		v.Emergency = v.Emergency || (l.HomeID == me.HomeID && l.Emergency && s.trunk != nil)
	}
	here := s.here()
	now := time.Now().In(w.Loc(me))
	for i, c := range w.Crew[me.ID] {
		p := w.Peer(c)
		m := protocol.Mate{ID: c.ID, Name: p.Name, Flag: p.Flag, Grown: c.Grown, Via: p.Via, Here: here[c.PersonID]}
		if i < 9 {
			m.Key = i + 1
		}
		can := s.may(me, c, now)
		m.Can, m.Why, m.Say = can.ok, can.why, can.say
		if !can.until.IsZero() {
			m.Until = &can.until
		}
		v.Crew = append(v.Crew, m)
	}
	return v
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
		list = append(list, protocol.Message{ID: m.ID, From: m.From, At: m.Created, Seconds: m.Seconds, Heard: m.Heard})
	}
	return list
}

// helmView is everything a captain may see: their own home only.
func (s *Server) helmView(me store.Person, device string) *protocol.Helm {
	w := s.world()
	h := w.Homes[me.HomeID]
	v := &protocol.Helm{
		Home:   protocol.Home{ID: h.ID, Name: h.Name, TZ: h.TZ, KeepLog: h.KeepLog, KeepMessages: h.KeepMessages},
		People: []protocol.Person{}, Live: []protocol.LiveCall{}, Log: []protocol.LogEntry{}, Invites: []protocol.Invite{}, Lines: []protocol.Line{},
		Server: protocol.ServerStatus{Version: s.cfg.Version, URL: s.cfg.URL, Secure: len(s.cfg.URL) > 8 && s.cfg.URL[:8] == "https://", Relay: s.cfg.Relay},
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
		log, err = tx.Calls(h.ID, logLines)
		return err
	}); err != nil {
		s.log.Error("cannot read the home", "error", err)
		return v
	}
	online := map[string]bool{}
	for p := range s.phones {
		online[p.device.ID] = true
	}
	inHome := map[string]bool{}
	for _, p := range people {
		inHome[p.ID] = true
		pv := protocol.Person{ID: p.ID, Name: p.Name, Flag: p.Flag, Grown: p.Grown, Captain: p.Captain, Rules: p.Rules, AlsoRing: p.AlsoRing, TakesMessages: p.TakesMessages, Look: p.Look, Now: s.nowFor(p), Crew: []protocol.Contact{}, Devices: []protocol.Device{}, Messages: []protocol.Message{}}
		now := time.Now().In(h.Loc())
		for _, c := range w.Crew[p.ID] {
			peer, ask := w.Peer(c), w.Ask(c)
			d := p.Rules.Decide(ask, rules.In, now, s.friendTime(p))
			cv := protocol.Contact{ID: c.ID, Name: peer.Name, Flag: peer.Flag, Grown: c.Grown, Via: peer.Via, Number: c.Number, In: c.In, Out: c.Out, Always: c.Always, Max: c.Max, Waiting: ask.Waiting, Can: d.OK, Why: string(d.Reason)}
			if them := w.People[c.PersonID]; c.PersonID != "" && them.HomeID != h.ID {
				cv.Home = w.Homes[them.HomeID].Name
			}
			pv.Crew = append(pv.Crew, cv)
		}
		for _, d := range devices[p.ID] {
			pv.Devices = append(pv.Devices, protocol.Device{ID: d.ID, Name: d.Name, Kind: d.Kind, App: d.App, Online: online[d.ID], Push: d.Push != "", LastSeen: d.LastSeen.Truncate(time.Minute), This: d.ID == device})
		}
		// A grown-up's messages are their own. Captains see the children's.
		if !p.Grown || p.ID == me.ID {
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
	for _, c := range log {
		if inHome[c.FromID] {
			v.Log = append(v.Log, protocol.LogEntry{ID: c.ID, Person: c.FromID, Peer: c.To, Out: true, At: c.Started, Seconds: c.Seconds, Why: c.Why})
		}
		if inHome[c.ToID] {
			v.Log = append(v.Log, protocol.LogEntry{ID: c.ID, Person: c.ToID, Peer: c.From, At: c.Started, Seconds: c.Seconds, Why: c.Why})
		}
	}
	for _, i := range invites {
		v.Invites = append(v.Invites, protocol.Invite{ID: i.ID, Kind: i.Kind, For: i.PersonID, Name: i.Name, Expires: i.Expires})
	}
	for _, l := range w.Lines {
		if l.HomeID == h.ID {
			v.Lines = append(v.Lines, s.lineView(l))
		}
	}
	slices.SortFunc(v.Lines, func(a, b protocol.Line) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
	return v
}

func (s *Server) lineView(l store.Line) protocol.Line {
	v := protocol.Line{ID: l.ID, Name: l.Name, Server: l.Server, Transport: l.Transport, User: l.User, AuthUser: l.AuthUser, CallerID: l.CallerID, Country: l.Country, Prefix: l.Prefix, Register: l.Register, Rings: l.Rings, Emergency: l.Emergency, Address: l.Address, State: "error", Problem: "This server can’t use lines."}
	if v.Rings == nil {
		v.Rings = []string{}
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
