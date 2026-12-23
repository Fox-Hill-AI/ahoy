// Package rules decides whether a call may happen, and for how long.
//
// It is pure: no clock, no storage, no network. Everything it needs comes in
// through its arguments, so every rule can be tested with a fixed time.
package rules

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// Mode is a kind of hour in the day.
type Mode string

// The four kinds of hour a day is made of.
const (
	Open   Mode = "open"   // Open hours
	School Mode = "school" // School hours
	Quiet  Mode = "quiet"  // Dinner, homework, practice
	Bed    Mode = "bed"    // Night
)

// Modes lists every mode in the order people read them.
var Modes = []Mode{Open, School, Quiet, Bed}

// Label is the name a person reads.
func (m Mode) Label() string {
	switch m {
	case Open:
		return "Open hours"
	case School:
		return "School hours"
	case Quiet:
		return "Quiet time"
	case Bed:
		return "Night"
	}
	return string(m)
}

// Who says which contacts a mode lets through.
type Who string

// Who a mode lets through. Contacts marked Always get through in every mode.
const (
	Everyone   Who = "crew"  // everyone in the crew
	GrownUps   Who = "grown" // grown-ups only
	OnlyAlways Who = "none"  // only contacts marked Always
)

// Block starts a stretch of one mode, Start minutes after midnight. It lasts
// until the next block of the same day, or until midnight.
type Block struct {
	Start int  `json:"start"`
	Mode  Mode `json:"mode"`
}

// Rules are the house rules for one phone.
type Rules struct {
	// Week holds the blocks for school days, End for all other days.
	Week []Block `json:"week"`
	End  []Block `json:"end"`
	// SchoolDays says which weekdays use Week. Index 0 is Sunday.
	SchoolDays [7]bool `json:"schoolDays"`
	// DayOff, as 2006-01-02, makes that one date use End. For snow days.
	DayOff string `json:"dayOff,omitempty"`
	// Who says which contacts each mode lets through.
	Who map[Mode]Who `json:"who"`
	// DailyMinutes caps the minutes with friends each day. 0 means no cap.
	// Grown-ups never use it up.
	DailyMinutes int `json:"dailyMinutes"`
	// ExtraDay, as 2006-01-02, is a date with Extra more of them.
	ExtraDay string `json:"extraDay,omitempty"`
	Extra    int    `json:"extra,omitempty"`
	// HushUntil silences the phone for a while. HushFriends silences friends only.
	HushUntil   time.Time `json:"hushUntil,omitzero"`
	HushFriends bool      `json:"hushFriends,omitempty"`
}

// Default is a sensible start for somebody between 8 and 15.
func Default() Rules {
	return Rules{
		Week:         []Block{{0, Bed}, {7 * 60, Open}, {8*60 + 15, School}, {15 * 60, Open}, {17*60 + 30, Quiet}, {18*60 + 30, Open}, {21 * 60, Bed}},
		End:          []Block{{0, Bed}, {8 * 60, Open}, {17*60 + 30, Quiet}, {18*60 + 30, Open}, {22 * 60, Bed}},
		SchoolDays:   [7]bool{false, true, true, true, true, true, false},
		Who:          map[Mode]Who{Open: Everyone, School: GrownUps, Quiet: OnlyAlways, Bed: OnlyAlways},
		DailyMinutes: 60,
	}
}

// AlwaysOpen has no limits at all. Grown-ups' phones use it.
func AlwaysOpen() Rules {
	day := []Block{{0, Open}}
	return Rules{Week: day, End: slices.Clone(day), Who: map[Mode]Who{Open: Everyone, School: Everyone, Quiet: Everyone, Bed: Everyone}}
}

// ErrInvalid is wrapped by every error Check returns.
var ErrInvalid = errors.New("invalid rules")

// Check reports whether the rules are complete and in order.
func (r Rules) Check() error {
	for name, day := range map[string][]Block{"week": r.Week, "end": r.End} {
		if len(day) == 0 || len(day) > 24 || day[0].Start != 0 {
			return fmt.Errorf("%w: %s must have 1 to 24 blocks and start at midnight", ErrInvalid, name)
		}
		for i, b := range day {
			if !slices.Contains(Modes, b.Mode) {
				return fmt.Errorf("%w: %s has an unknown mode %q", ErrInvalid, name, b.Mode)
			}
			if b.Start < 0 || b.Start >= 24*60 || (i > 0 && b.Start <= day[i-1].Start) {
				return fmt.Errorf("%w: %s blocks must be in order within one day", ErrInvalid, name)
			}
		}
	}
	for _, m := range Modes {
		if w := r.Who[m]; w != Everyone && w != GrownUps && w != OnlyAlways {
			return fmt.Errorf("%w: nobody is set for %s", ErrInvalid, m)
		}
	}
	if len(r.Who) != len(Modes) {
		return fmt.Errorf("%w: unknown mode in who", ErrInvalid)
	}
	if r.DailyMinutes < 0 || r.DailyMinutes > 24*60 {
		return fmt.Errorf("%w: daily minutes must be 0 to 1440", ErrInvalid)
	}
	if r.Extra < 0 || r.Extra > 24*60 {
		return fmt.Errorf("%w: extra minutes must be 0 to 1440", ErrInvalid)
	}
	for _, d := range []string{r.DayOff, r.ExtraDay} {
		if _, err := time.Parse(time.DateOnly, d); d != "" && err != nil {
			return fmt.Errorf("%w: a date must look like 2026-12-24", ErrInvalid)
		}
	}
	return nil
}

// MinutesOn is how many friend minutes the day of t has. 0 means no limit.
func (r Rules) MinutesOn(t time.Time) int {
	if r.DailyMinutes > 0 && r.ExtraDay == t.Format(time.DateOnly) {
		return r.DailyMinutes + r.Extra
	}
	return r.DailyMinutes
}

// Day is the plan for the day of t.
func (r Rules) Day(t time.Time) []Block {
	if !r.SchoolDays[t.Weekday()] || r.DayOff == t.Format(time.DateOnly) {
		return r.End
	}
	return r.Week
}

// ModeAt is the mode at t, read in t's own time zone.
func (r Rules) ModeAt(t time.Time) Mode {
	m, min := Bed, t.Hour()*60+t.Minute()
	for _, b := range r.Day(t) {
		if b.Start <= min {
			m = b.Mode
		}
	}
	return m
}

// changes calls f for each later moment a block starts, soonest first, for a
// little over a week, until f returns false.
func (r Rules) changes(t time.Time, f func(at time.Time, m Mode) bool) {
	y, mo, d := t.Date()
	for i := range 9 {
		// Noon, so that a clock change at midnight cannot move us to another date.
		noon := time.Date(y, mo, d+i, 12, 0, 0, 0, t.Location())
		for _, b := range r.Day(noon) {
			at := time.Date(y, mo, d+i, 0, b.Start, 0, 0, t.Location())
			if at.After(t) && !f(at, b.Mode) {
				return
			}
		}
	}
}

// ModeUntil is when the mode at t gives way to a different one. The zero time
// means it never does. Midnight between two bedtimes is not a change.
func (r Rules) ModeUntil(t time.Time) time.Time {
	now, until := r.ModeAt(t), time.Time{}
	r.changes(t, func(at time.Time, m Mode) bool {
		if m != now {
			until = at
		}
		return m == now
	})
	return until
}

// Hushed says whether the phone is hushed at t for a contact.
func (r Rules) Hushed(t time.Time, grown bool) bool {
	return r.HushUntil.After(t) && !(r.HushFriends && grown)
}

// Contact is what the rules need to know about one person in the crew.
type Contact struct {
	Known   bool // in this phone's crew
	Waiting bool // the other family has not said yes
	In, Out bool // may ring in, may be called
	Always  bool // gets through at any hour
	Grown   bool // never uses up friend minutes
	Max     int  // longest call in minutes, 0 for no limit
}

// Direction of a call, seen from the phone whose rules are asked.
type Direction string

// Directions of a call.
const (
	In  Direction = "in"
	Out Direction = "out"
)

// Reason says why a call was refused.
type Reason string

// Reasons a call is refused. They are part of the protocol, so never reuse one.
const (
	OK         Reason = ""
	NotInCrew  Reason = "not-in-crew"
	NotYet     Reason = "waiting"
	NoIn       Reason = "in-off"
	NoOut      Reason = "out-off"
	Hushed     Reason = "hushed"
	ClosedHour Reason = "hours"
	NoMinutes  Reason = "minutes"
)

// Decision is the answer to "may this call happen now?".
type Decision struct {
	OK     bool
	Reason Reason
	Mode   Mode      // the mode at the time asked
	Until  time.Time // when it is worth trying again; zero if nobody knows
	// Limit is the longest this call may last. 0 means no limit.
	Limit time.Duration
}

func (r Rules) admits(m Mode, c Contact) bool {
	return c.Always || r.Who[m] == Everyone || (r.Who[m] == GrownUps && c.Grown)
}

// Decide asks the questions in order. The first "no" ends it.
//
//  1. Is this person in the crew, and has their family said yes?
//  2. Is this direction switched on?
//  3. Do they always get through? Then only the longest call still counts.
//  4. Is the phone hushed, or is it an hour that does not let them in?
//  5. Are there friend minutes left today?
//
// used is the time already spent with friends today.
func (r Rules) Decide(c Contact, dir Direction, t time.Time, used time.Duration) Decision {
	d := Decision{Mode: r.ModeAt(t)}
	no := func(why Reason, until time.Time) Decision { d.Reason, d.Until = why, until; return d }
	switch {
	case !c.Known:
		return no(NotInCrew, time.Time{})
	case c.Waiting:
		return no(NotYet, time.Time{})
	case dir == In && !c.In:
		return no(NoIn, time.Time{})
	case dir == Out && !c.Out:
		return no(NoOut, time.Time{})
	}
	limit := func(l time.Duration) {
		if d.Limit == 0 || l < d.Limit {
			d.Limit = l
		}
	}
	if c.Max > 0 {
		limit(time.Duration(c.Max) * time.Minute)
	}
	if c.Always {
		d.OK = true
		return d
	}
	if r.Hushed(t, c.Grown) {
		return no(Hushed, r.HushUntil)
	}
	// When does the door next open, or close, for this contact?
	turn, open := time.Time{}, r.admits(d.Mode, c)
	r.changes(t, func(at time.Time, m Mode) bool {
		if r.admits(m, c) != open {
			turn = at
			return false
		}
		return true
	})
	if !open {
		return no(ClosedHour, turn)
	}
	if !turn.IsZero() {
		limit(turn.Sub(t)) // a call that is still going at bedtime ends at bedtime
	}
	if all := r.MinutesOn(t); all > 0 && !c.Grown {
		left := time.Duration(all)*time.Minute - used
		if left <= 0 {
			y, m, day := t.Date()
			return no(NoMinutes, time.Date(y, m, day+1, 0, 0, 0, 0, t.Location()))
		}
		limit(left)
	}
	d.OK = true
	return d
}
