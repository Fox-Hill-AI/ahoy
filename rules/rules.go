// Package rules decides whether a call may happen, and for how long.
//
// It is pure: no clock, no storage, no network. Everything it needs comes in
// through its arguments, so every rule can be tested with a fixed time.
package rules

import (
	"errors"
	"fmt"
	"slices"
	"strings"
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
	// Off are the days without school: vacations, holidays, a snow day.
	Off []Days `json:"off,omitempty"`
	// Who says which contacts each mode lets through.
	Who map[Mode]Who `json:"who"`
	// WeekMinutes caps the minutes with friends on a school day, EndMinutes on any
	// other day. 0 means no cap. Grown-ups and family never use them up.
	WeekMinutes int `json:"weekMinutes"`
	EndMinutes  int `json:"endMinutes"`
	// Longest is the longest call in minutes that a new friend starts with. 0 for
	// no limit. After that, each friend has their own.
	Longest int `json:"longest,omitempty"`
	// OpenUntil lets the whole crew through until then, whatever the hour and
	// however many minutes are used up.
	OpenUntil time.Time `json:"openUntil,omitzero"`
	// HushUntil silences the phone for a while. HushFriends silences friends only.
	HushUntil   time.Time `json:"hushUntil,omitzero"`
	HushFriends bool      `json:"hushFriends,omitempty"`
	// RestUntil is the kid's own wish: nobody rings in until then, except the
	// people who always get through.
	RestUntil time.Time `json:"restUntil,omitzero"`
}

// Days is a stretch of days, both ends included, each as 2006-01-02.
type Days struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Start is a set of rules a family can begin with.
type Start string

// Where to begin, by how much time and freedom somebody gets.
const (
	First  Start = "first"  // a first phone: short calls and an early night
	Bigger Start = "bigger" // more time
	Nearly Start = "nearly" // a lot of freedom
)

// Begin gives the rules of a starting point.
func Begin(at Start) Rules {
	const h = 60
	r := Rules{
		SchoolDays: [7]bool{false, true, true, true, true, true, false},
		Who:        map[Mode]Who{Open: Everyone, School: GrownUps, Quiet: OnlyAlways, Bed: OnlyAlways},
	}
	day := func(wake, night int, school bool) []Block {
		b := []Block{{0, Bed}, {wake, Open}}
		if school {
			b = append(b, Block{8*h + 15, School}, Block{15 * h, Open})
		}
		return append(b, Block{17*h + 30, Quiet}, Block{18*h + 30, Open}, Block{night, Bed})
	}
	switch at {
	case First:
		r.Week, r.End, r.WeekMinutes, r.EndMinutes, r.Longest = day(7*h, 20*h, true), day(8*h, 20*h+30, false), 30, 60, 20
	case Nearly:
		r.Week, r.End, r.WeekMinutes, r.EndMinutes, r.Longest = day(6*h+30, 22*h, true), day(8*h, 23*h, false), 120, 0, 0
	default:
		r.Week, r.End, r.WeekMinutes, r.EndMinutes, r.Longest = day(7*h, 21*h, true), day(8*h, 22*h, false), 60, 90, 30
	}
	return r
}

// Default is the middle one of the starting points.
func Default() Rules { return Begin(Bigger) }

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
	if min(r.WeekMinutes, r.EndMinutes) < 0 || max(r.WeekMinutes, r.EndMinutes) > 24*60 {
		return fmt.Errorf("%w: minutes with friends must be 0 to 1440", ErrInvalid)
	}
	if r.Longest < 0 || r.Longest > 600 {
		return fmt.Errorf("%w: the longest call must be 0 to 600 minutes", ErrInvalid)
	}
	return CheckOff(r.Off)
}

// CheckOff reports whether a list of days off can be used.
func CheckOff(off []Days) error {
	if len(off) > 40 {
		return fmt.Errorf("%w: too many days off", ErrInvalid)
	}
	for _, d := range off {
		_, err1 := time.Parse(time.DateOnly, d.From)
		_, err2 := time.Parse(time.DateOnly, d.To)
		if err1 != nil || err2 != nil || d.To < d.From {
			return fmt.Errorf("%w: days off go from one date like 2026-12-24 to the same or a later one", ErrInvalid)
		}
	}
	return nil
}

// ChangeOff adds a stretch of days off to a list, or takes it out of it. Days
// before today are forgotten, and stretches that touch become one.
func ChangeOff(off []Days, d Days, add bool, today string) []Days {
	next := func(date string, n int) string {
		t, _ := time.Parse(time.DateOnly, date)
		return t.AddDate(0, 0, n).Format(time.DateOnly)
	}
	var list []Days
	for _, o := range off {
		if o.To < d.From || o.From > d.To {
			list = append(list, o)
			continue
		}
		if o.From < d.From {
			list = append(list, Days{o.From, next(d.From, -1)})
		}
		if o.To > d.To {
			list = append(list, Days{next(d.To, 1), o.To})
		}
	}
	if add {
		list = append(list, d)
	}
	slices.SortFunc(list, func(a, b Days) int { return strings.Compare(a.From, b.From) })
	var out []Days
	for _, o := range list {
		if o.To < today {
			continue
		}
		if n := len(out); n > 0 && o.From <= next(out[n-1].To, 1) {
			out[n-1].To = max(out[n-1].To, o.To)
			continue
		}
		out = append(out, o)
	}
	return out
}

// SchoolDay says whether the day of t has school.
func (r Rules) SchoolDay(t time.Time) bool {
	date := t.Format(time.DateOnly)
	return r.SchoolDays[t.Weekday()] && !slices.ContainsFunc(r.Off, func(d Days) bool { return d.From <= date && date <= d.To })
}

// MinutesOn is how many friend minutes the day of t has. 0 means no limit.
func (r Rules) MinutesOn(t time.Time) int {
	if r.SchoolDay(t) {
		return r.WeekMinutes
	}
	return r.EndMinutes
}

// night is when the last night of a plan starts, if it ends with one.
func night(day []Block) (start int, ok bool) {
	last := day[len(day)-1]
	return last.Start, last.Mode == Bed && last.Start >= 12*60
}

// Day is the plan for the day of t. When the night starts depends on the next
// day: early if there is school in the morning, late on a Friday.
func (r Rules) Day(t time.Time) []Block {
	y, m, d := t.Date()
	noon := time.Date(y, m, d, 12, 0, 0, 0, t.Location())
	plan, evening := r.End, r.End
	if r.SchoolDay(noon) {
		plan = r.Week
	}
	if r.SchoolDay(noon.AddDate(0, 0, 1)) {
		evening = r.Week
	}
	_, mine := night(plan)
	start, theirs := night(evening)
	if !mine || !theirs {
		return plan
	}
	day := slices.Clone(plan[:len(plan)-1])
	for len(day) > 1 && day[len(day)-1].Start >= start {
		day = day[:len(day)-1]
	}
	return append(day, Block{start, Bed})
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

// Hushed says whether the phone is hushed at t for a contact. friend is false
// for grown-ups and family.
func (r Rules) Hushed(t time.Time, friend bool) bool {
	return r.HushUntil.After(t) && (friend || !r.HushFriends)
}

// Contact is what the rules need to know about one person in the crew.
type Contact struct {
	Known   bool // in this phone's crew
	Waiting bool // the other family has not said yes
	In, Out bool // may ring in, may be called
	Always  bool // gets through at any hour
	Grown   bool // never uses up friend minutes
	Family  bool // lives here too; never uses up friend minutes
	Break   bool // the kid is taking a break from them
	Max     int  // longest call in minutes, 0 for no limit
}

func (c Contact) friend() bool { return !c.Grown && !c.Family }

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
	Break      Reason = "break" // the kid is taking a break from them
	Resting    Reason = "rest"  // the kid does not want to be rung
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
//  2. Is this direction switched on, and is the kid not taking a break from them?
//  3. Do they always get through? Then only the longest call still counts.
//  4. Does the kid want to be rung?
//  5. Did a captain open the phone for now? Then only that counts.
//  6. Is the phone hushed, or is it an hour that does not let them in?
//  7. Are there friend minutes left today?
//
// used is the time already spent with friends today.
func (r Rules) Decide(c Contact, dir Direction, t time.Time, used time.Duration) Decision {
	d := Decision{Mode: r.ModeAt(t)}
	no := func(why Reason, until time.Time) Decision { d.Reason, d.Until, d.Limit = why, until, 0; return d }
	switch {
	case !c.Known:
		return no(NotInCrew, time.Time{})
	case c.Waiting:
		return no(NotYet, time.Time{})
	case dir == In && !c.In:
		return no(NoIn, time.Time{})
	case dir == Out && !c.Out:
		return no(NoOut, time.Time{})
	case c.Break:
		return no(Break, time.Time{})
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
	if dir == In && r.RestUntil.After(t) {
		return no(Resting, r.RestUntil)
	}
	// Until from, the phone is open for the whole crew. After it, the plan counts again.
	from, now := t, r.OpenUntil.After(t)
	if now {
		// A saved override can carry the server's UTC offset. Read the
		// schedule that resumes then in the family's time zone.
		from = r.OpenUntil.In(t.Location())
	} else if r.Hushed(t, c.friend()) {
		return no(Hushed, r.HushUntil)
	}
	// When does the door next open, or close, for this contact?
	turn, open := time.Time{}, r.admits(r.ModeAt(from), c)
	r.changes(from, func(at time.Time, m Mode) bool {
		if r.admits(m, c) != open {
			turn = at
			return false
		}
		return true
	})
	switch {
	case !open && now:
		limit(from.Sub(t))
	case !open:
		return no(ClosedHour, turn)
	case !turn.IsZero():
		limit(turn.Sub(t)) // a call that is still going at bedtime ends at bedtime
	}
	if all := r.MinutesOn(t); all > 0 && c.friend() {
		left := max(time.Duration(all)*time.Minute-used, from.Sub(t))
		if left <= 0 {
			y, m, day := t.Date()
			return no(NoMinutes, time.Date(y, m, day+1, 0, 0, 0, 0, t.Location()))
		}
		limit(left)
	}
	d.OK = true
	return d
}
