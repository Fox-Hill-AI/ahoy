package server

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// The captain edits the Ahoy entry. Replace is the id of a separate number
// entry they explicitly agreed to combine with it. Never match on a name.
type fallbackIn struct {
	Number, Line, Replace string
	Incoming, Remove      bool
}

var numberTaken = told{http.StatusConflict, "number", "That number is in the crew already. Check the other entry or its backup number."}

func numberFree(tx *store.Tx, c store.Contact) error {
	other, err := tx.ContactByNumber(c.OwnerID, c.Number)
	if errors.Is(err, store.ErrNotFound) || err == nil && other.ID == c.ID {
		return nil
	}
	if err != nil {
		return err
	}
	return numberTaken
}

func (s *Server) setFallback(tx *store.Tx, c *store.Contact, owner store.Person, in fallbackIn) error {
	w, err := tx.World()
	if err != nil {
		return err
	}
	them := w.People[c.PersonID]
	if owner.HomeID != w.Owner || !them.Grown || !c.Grown || them.HomeID != owner.HomeID {
		return told{http.StatusBadRequest, "person", "Choose a grown-up who uses Ahoy in this home."}
	}
	if in.Remove {
		if in.Number != "" || in.Line != "" || in.Replace != "" || in.Incoming {
			return told{http.StatusBadRequest, "number", "Remove the backup number or save a new one."}
		}
		c.Fallback, c.LineID, c.FallbackIn = "", "", false
		return nil
	}
	line, ok := w.Lines[in.Line]
	if !ok || line.HomeID != owner.HomeID {
		return told{http.StatusBadRequest, "line", "Choose a phone line in this home."}
	}
	raw := strings.TrimSpace(in.Number)
	n := fullNumber(raw, line.Country)
	if !number.MatchString(raw) || strings.ContainsAny(raw, "*#") || !s.safeFallback(w, line, n) ||
		(!strings.HasPrefix(raw, "+") && (line.Country != "1" || !american.MatchString(n))) {
		return told{http.StatusBadRequest, "number", "Enter a full phone number with its country code, like +1 505 555 0142. Use a different number from your home or test line."}
	}
	changed := told{http.StatusConflict, "crew", "That entry has changed. Open the crew and check the number again."}
	other, err := tx.ContactByNumber(c.OwnerID, n)
	switch {
	case err != nil && !errors.Is(err, store.ErrNotFound):
		return err
	case in.Replace != "":
		if other.ID != in.Replace || other.Number != n || other.LineID != line.ID || !other.Grown || other.Break || !other.Out {
			return changed
		}
		if err := tx.DeleteContact(other.ID); err != nil {
			return err
		}
		// Keep the earlier slot. A new app entry can be outside the first
		// nine even when this number already has a key on the home phone.
		c.Pos = min(c.Pos, other.Pos)
	case err == nil && other.ID != c.ID:
		return numberTaken
	}
	c.Fallback, c.LineID, c.FallbackIn = n, line.ID, in.Incoming
	return nil
}

// Check again at dial time. The line, its test number or the emergency
// numbers on the box may have changed since a captain saved this contact.
func (s *Server) safeFallback(w *store.World, line store.Line, n string) bool {
	if len(n) < 7 || len(n) > 15 || n[0] == '0' || onlyDigits(n) != n ||
		strings.HasPrefix(n, "1") && !american.MatchString(n) ||
		s.emergency[n] || s.emergency[onlyDigits(line.Prefix+n)] {
		return false
	}
	for _, l := range w.Lines {
		if l.HomeID == line.HomeID && (n == l.Number || n == l.TestNumber || n == fullNumber(l.CallerID, l.Country)) {
			return false
		}
	}
	return true
}

// Part of the usual 45 seconds of ringing. A phone with web push also gets
// this long to wake up. Only an ordinary call to a crew member can have this timer.
const appFirst = 15 * time.Second
const tryNumber = "try-number"

// Pin a possible paid call to the destination and account chosen when the
// caller dialed. Never silently pick another line or a newly saved number.
type backup struct {
	number, line, server, user, authUser, prefix, transport string
}

func (s *Server) configuredBackup(w *store.World, c store.Contact) *backup {
	if c.Fallback == "" || !c.Grown {
		return nil
	}
	line, ok := w.Lines[c.LineID]
	them := w.People[c.PersonID]
	if !ok || line.HomeID != w.Owner || w.People[c.OwnerID].HomeID != line.HomeID ||
		!them.Grown || them.HomeID != line.HomeID || !s.safeFallback(w, line, c.Fallback) {
		return nil
	}
	return &backup{c.Fallback, line.ID, line.Server, line.User, line.AuthUser, line.Prefix, line.Transport}
}

func (s *Server) backupFor(w *store.World, c store.Contact) *backup {
	b := s.configuredBackup(w, c)
	if b == nil || s.trunk == nil {
		return nil
	}
	if state, _ := s.trunk.State(b.line); state != "ready" {
		return nil
	}
	return b
}

// tryBackup runs under the same lock as Answer, HangUp and changes in the
// Helm. It consumes the one attempt, even if the number is no longer usable.
// True means the call has moved on to the line or ended here.
func (s *Server) tryBackup(c *call) bool {
	saved := c.backup
	c.backup = nil
	if saved == nil || c.to != nil || !c.gone[c.from].IsZero() || time.Since(c.started) >= ringFor {
		return false
	}
	to, w := c.callees[0], s.world()
	me := w.People[c.caller]
	contact, ok := w.Contact(c.caller, to.seen.Contact)
	if !ok || contact.PersonID != to.person {
		s.end(c, nil, protocol.WhyRemoved)
		return true
	}
	if current := s.backupFor(w, contact); current == nil || *current != *saved {
		return false // the app can still answer until the usual deadline
	}
	if s.talkingExcept(to.person, c) || s.dialingNumber(c.home, saved.number) {
		s.end(c, nil, protocol.WhyBusy)
		return true
	}
	v := s.may(me, contact, time.Now().In(w.Loc(me)))
	if !v.ok {
		s.end(c, nil, protocol.WhyCaptain)
		return true
	}
	for p := range c.rings {
		p.send(protocol.Down{Type: protocol.Stop, Call: c.id, Why: protocol.WhyNoAnswer})
	}
	clear(c.rings)
	line := w.Lines[saved.line]
	to.line, to.route, to.seen.Via, c.as.Via = &line, saved, "number", "number"
	c.ringing, c.limit, to.limit = false, v.mine, v.theirs
	s.settle(c)
	c.from.send(protocol.Down{Type: protocol.Calling, Call: c.id, Peer: &to.seen, State: "trying"})
	s.ringLine(c, saved.number)
	s.refreshSoon()
	return true
}

// Two kids can call Dad at the same time. A ringing line is not yet a live
// call, but it must still prevent a second automatic call to the same cell.
func (s *Server) dialingNumber(home, number string) bool {
	for _, c := range s.calls {
		if c.home != home || c.caller == "" || len(c.callees) == 0 {
			continue
		}
		to := c.callees[0]
		if to.line != nil && (to.seen.Number == number || to.route != nil && to.route.number == number) {
			return true
		}
	}
	return false
}

// A backup number alone is never an invitation to call a child. Even when
// enabled, caller ID is not proof of identity. Show it as a phone-line call.
func (s *Server) fromNumber(w *store.World, owner string, line store.Line, number string) (store.Contact, bool) {
	if c, ok := w.KnowsNumber(owner, number); ok {
		return c, true
	}
	for _, c := range w.Crew[owner] {
		if c.FallbackIn && c.LineID == line.ID && c.Fallback == number && s.configuredBackup(w, c) != nil {
			back, ok := w.Knows(c.PersonID, owner)
			if ok && back.Out && !back.Break && w.People[c.PersonID].HomeID == line.HomeID {
				return c, true
			}
		}
	}
	return store.Contact{}, false
}

// An edit can revoke a route after the app has stopped ringing. Keep the
// provider's number out of the phone protocol, but remember which approval
// this particular line call used until it ends.
func (s *Server) routesStillAllowed(w *store.World, c *call) bool {
	for _, to := range c.callees {
		b := to.route
		if b == nil || c.who != nil && c.who != to && c.who.over == nil {
			continue
		}
		var contact store.Contact
		if c.caller != "" {
			contact, _ = w.Contact(c.caller, to.seen.Contact)
		} else {
			l := w.Lines[b.line]
			contact, _ = s.fromNumber(w, to.person, l, b.number)
			if contact.ID != to.peer.Contact || !slices.Contains(l.Rings, to.person) {
				return false
			}
		}
		if now := s.configuredBackup(w, contact); now == nil || *now != *b {
			return false
		}
	}
	return true
}
