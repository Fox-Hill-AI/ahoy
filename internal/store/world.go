package store

import (
	"time"

	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

// World is everybody on the server and who knows whom, read in one go. Every
// decision about a call is made from a World, so it is never half old and half
// new. Do not change one; read a fresh one instead.
type World struct {
	// Owner is the home that set up this server. It looks after the server itself.
	Owner  string
	Homes  map[string]Home
	People map[string]Person
	// Crew lists each person's contacts in order.
	Crew  map[string][]Contact
	Lines map[string]Line
}

// OwnerKey is the setting that holds World.Owner.
const OwnerKey = "owner"

// RestoredKey is the setting that says, after a copy has been brought back, when that copy was made. It goes once a
// captain has looked at what may have come back with it.
const RestoredKey = "restored"

// World reads everything.
func (t *Tx) World() (*World, error) {
	w := &World{Homes: map[string]Home{}, People: map[string]Person{}, Crew: map[string][]Contact{}, Lines: map[string]Line{}}
	homes, err := t.Homes()
	if err != nil {
		return nil, err
	}
	for _, h := range homes {
		w.Homes[h.ID] = h
	}
	owner, _, err := t.Setting(OwnerKey)
	if err != nil {
		return nil, err
	}
	w.Owner = string(owner)
	people, err := all(t, scanPerson, "SELECT "+personCols+" FROM people")
	if err != nil {
		return nil, err
	}
	for _, p := range people {
		w.People[p.ID] = p
	}
	contacts, err := all(t, scanContact, "SELECT "+contactCols+" FROM contacts ORDER BY pos, created, rowid")
	if err != nil {
		return nil, err
	}
	for _, c := range contacts {
		w.Crew[c.OwnerID] = append(w.Crew[c.OwnerID], c)
	}
	lines, err := t.Lines("")
	if err != nil {
		return nil, err
	}
	for _, l := range lines {
		w.Lines[l.ID] = l
	}
	return w, nil
}

// Contact finds a contact in a person's own crew.
func (w *World) Contact(owner, id string) (Contact, bool) {
	for _, c := range w.Crew[owner] {
		if c.ID == id {
			return c, true
		}
	}
	return Contact{}, false
}

// Knows finds how owner knows another person on this server.
func (w *World) Knows(owner, person string) (Contact, bool) {
	for _, c := range w.Crew[owner] {
		if c.PersonID != "" && c.PersonID == person {
			return c, true
		}
	}
	return Contact{}, false
}

// KnowsNumber finds how owner knows a number.
func (w *World) KnowsNumber(owner, number string) (Contact, bool) {
	for _, c := range w.Crew[owner] {
		if c.Number != "" && c.Number == number {
			return c, true
		}
	}
	return Contact{}, false
}

// Loc is the time zone a person lives in.
func (w *World) Loc(p Person) *time.Location { return w.Homes[p.HomeID].Loc() }

// Peer describes a contact the way its owner knows them.
func (w *World) Peer(c Contact) protocol.Peer {
	p := protocol.Peer{Contact: c.ID, Name: c.Name, Flag: c.Flag, Grown: c.Grown, Number: c.Number, Via: "number"}
	if c.PersonID != "" {
		them := w.People[c.PersonID]
		p.Via = "ahoy"
		if p.Name == "" {
			p.Name = them.Name
		}
		if p.Flag == (protocol.Flag{}) {
			p.Flag = them.Flag
		}
	}
	return p
}

// Ask puts a contact into the words package rules understands.
func (w *World) Ask(c Contact) rules.Contact {
	r := rules.Contact{Known: true, In: c.In, Out: c.Out, Always: c.Always, Grown: c.Grown, Break: c.Break, Max: c.Max}
	if c.PersonID != "" {
		_, both := w.Knows(c.PersonID, c.OwnerID)
		r.Waiting = !both
		r.Family = !c.Grown && w.People[c.PersonID].HomeID == w.People[c.OwnerID].HomeID
	}
	return r
}

// Captains lists the people who may steer a home.
func (w *World) Captains(home string) []Person {
	var list []Person
	for _, p := range w.People {
		if p.HomeID == home && p.Captain {
			list = append(list, p)
		}
	}
	return list
}

// Reads says whether a captain may read and play a person's messages.
func (w *World) Reads(me, owner Person) bool {
	return owner.ID == me.ID || (me.Captain && !owner.Grown && !owner.PrivateMessages && owner.HomeID == me.HomeID)
}
