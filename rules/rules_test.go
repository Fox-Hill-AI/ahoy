package rules

import (
	"testing"
	"time"
	_ "time/tzdata"
)

var ny, _ = time.LoadLocation("America/New_York")

// at gives a time on Wednesday 6 May 2026 unless another date is given.
func at(clock string, date ...string) time.Time {
	day := "2026-05-06"
	if len(date) > 0 {
		day = date[0]
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", day+" "+clock, ny)
	if err != nil {
		panic(err)
	}
	return t
}

var (
	friend = Contact{Known: true, In: true, Out: true, Max: 15}
	gran   = Contact{Known: true, In: true, Out: true, Grown: true, Always: true}
	uncle  = Contact{Known: true, In: true, Out: true, Grown: true}
)

func with(c Contact, f func(*Contact)) Contact { f(&c); return c }

func TestDecide(t *testing.T) {
	open := with(friend, func(c *Contact) { c.Max = 0 })
	for _, tc := range []struct {
		name  string
		c     Contact
		dir   Direction
		at    time.Time
		used  time.Duration
		want  Reason
		until string
		limit time.Duration
	}{
		{name: "a stranger never gets through", c: Contact{}, dir: In, at: at("16:00"), want: NotInCrew},
		{name: "a stranger marked always is still a stranger", c: Contact{Always: true, In: true}, dir: In, at: at("16:00"), want: NotInCrew},
		{name: "both families must say yes", c: with(friend, func(c *Contact) { c.Waiting = true }), dir: Out, at: at("16:00"), want: NotYet},
		{name: "always does not skip the other family's yes", c: with(gran, func(c *Contact) { c.Waiting = true }), dir: Out, at: at("16:00"), want: NotYet},
		{name: "ringing in can be off", c: with(gran, func(c *Contact) { c.In = false }), dir: In, at: at("16:00"), want: NoIn},
		{name: "calling out can be off", c: with(friend, func(c *Contact) { c.Out = false }), dir: Out, at: at("16:00"), want: NoOut},
		{name: "one direction off leaves the other on", c: with(friend, func(c *Contact) { c.Out = false }), dir: In, at: at("16:00"), limit: 15 * time.Minute},
		{name: "a friend in open hours", c: friend, dir: In, at: at("16:00"), limit: 15 * time.Minute},
		{name: "a friend at school time", c: friend, dir: In, at: at("10:00"), want: ClosedHour, until: "2026-05-06 15:00"},
		{name: "a grown-up at school time, until quiet time closes the door", c: uncle, dir: In, at: at("10:00"), limit: 7*time.Hour + 30*time.Minute},
		{name: "a grown-up at quiet time", c: uncle, dir: In, at: at("18:00"), want: ClosedHour, until: "2026-05-06 18:30"},
		{name: "gran at bedtime", c: gran, dir: In, at: at("23:30")},
		{name: "a friend at bedtime waits past school too", c: friend, dir: In, at: at("21:00"), want: ClosedHour, until: "2026-05-07 07:00"},
		{name: "friday bedtime ends at the weekend time", c: friend, dir: In, at: at("21:30", "2026-05-08"), want: ClosedHour, until: "2026-05-09 08:00"},
		{name: "a call that would run into quiet time ends there", c: friend, dir: Out, at: at("17:20"), limit: 10 * time.Minute},
		{name: "friend minutes run out", c: friend, dir: Out, at: at("16:00"), used: time.Hour, want: NoMinutes, until: "2026-05-07 00:00"},
		{name: "the last four minutes", c: friend, dir: Out, at: at("16:00"), used: 56 * time.Minute, limit: 4 * time.Minute},
		{name: "grown-ups never use up friend minutes", c: uncle, dir: Out, at: at("16:00"), used: 5 * time.Hour, limit: 90 * time.Minute},
		{name: "no longest call set", c: open, dir: Out, at: at("16:00"), limit: time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := Default().Decide(tc.c, tc.dir, tc.at, tc.used)
			if d.Reason != tc.want || d.OK != (tc.want == OK) {
				t.Fatalf("got ok=%v reason=%q, want %q", d.OK, d.Reason, tc.want)
			}
			if got := stamp(d.Until); got != tc.until {
				t.Errorf("until %q, want %q", got, tc.until)
			}
			if d.OK && d.Limit != tc.limit {
				t.Errorf("limit %v, want %v", d.Limit, tc.limit)
			}
		})
	}
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04")
}

func TestHush(t *testing.T) {
	r, now := Default(), at("16:00")
	r.HushUntil = now.Add(time.Hour)
	if d := r.Decide(uncle, In, now, 0); d.Reason != Hushed || !d.Until.Equal(r.HushUntil) {
		t.Errorf("a hush stops grown-ups: got %+v", d)
	}
	if d := r.Decide(gran, In, now, 0); !d.OK {
		t.Errorf("always people get through a hush: got %+v", d)
	}
	r.HushFriends = true
	if d := r.Decide(uncle, In, now, 0); !d.OK {
		t.Errorf("pausing friends leaves grown-ups alone: got %+v", d)
	}
	if d := r.Decide(friend, In, now, 0); d.Reason != Hushed {
		t.Errorf("pausing friends stops friends: got %+v", d)
	}
	if d := r.Decide(friend, In, r.HushUntil, 0); !d.OK {
		t.Errorf("a hush ends by itself: got %+v", d)
	}
}

func TestDayOff(t *testing.T) {
	r := Default()
	r.DayOff = "2026-05-06"
	if m := r.ModeAt(at("10:00")); m != Open {
		t.Errorf("a snow day has no school hours, got %s", m)
	}
	if m := r.ModeAt(at("10:00", "2026-05-07")); m != School {
		t.Errorf("the day after is a school day again, got %s", m)
	}
}

func TestExtraMinutes(t *testing.T) {
	r := Default()
	r.ExtraDay, r.Extra = "2026-05-06", 15
	if d := r.Decide(friend, Out, at("16:00"), 70*time.Minute); !d.OK || d.Limit != 5*time.Minute {
		t.Errorf("70 of 75 minutes used: %+v", d)
	}
	if d := r.Decide(friend, Out, at("16:00"), 75*time.Minute); d.Reason != NoMinutes {
		t.Errorf("all 75 minutes used: %+v", d)
	}
	if n := r.MinutesOn(at("16:00", "2026-05-07")); n != 60 {
		t.Errorf("the next day has %d minutes, want 60 again", n)
	}
	r.DailyMinutes = 0
	if n := r.MinutesOn(at("16:00")); n != 0 {
		t.Errorf("no limit plus something is still no limit, got %d", n)
	}
}

func TestModeUntil(t *testing.T) {
	for _, tc := range [][3]string{
		{"2026-05-06", "15:30", "2026-05-06 17:30"},
		{"2026-05-06", "22:00", "2026-05-07 07:00"}, // midnight between two bedtimes is no change
		{"2026-05-08", "22:00", "2026-05-09 08:00"}, // friday night into saturday
	} {
		if got := stamp(Default().ModeUntil(at(tc[1], tc[0]))); got != tc[2] {
			t.Errorf("%s %s: until %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}
	if u := AlwaysOpen().ModeUntil(at("12:00")); !u.IsZero() {
		t.Errorf("rules that never change have no end, got %v", u)
	}
}

// The clocks go forward at 02:00 on 8 March 2026 and back on 1 November 2026.
func TestClockChanges(t *testing.T) {
	for _, date := range []string{"2026-03-07", "2026-10-31"} {
		night := at("22:00", date)
		morning := Default().ModeUntil(night)
		if morning.Hour() != 8 || morning.Minute() != 0 || morning.Day() == night.Day() {
			t.Errorf("after %s bedtime ends at %s, want 08:00 the next morning", date, stamp(morning))
		}
	}
}

func TestCheck(t *testing.T) {
	for name, r := range map[string]Rules{"default": Default(), "always open": AlwaysOpen()} {
		if err := r.Check(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, spoil := range map[string]func(*Rules){
		"no blocks":                 func(r *Rules) { r.Week = nil },
		"starts late":               func(r *Rules) { r.End = []Block{{60, Open}} },
		"out of order":              func(r *Rules) { r.Week = []Block{{0, Bed}, {600, Open}, {500, Bed}} },
		"past midnight":             func(r *Rules) { r.Week = []Block{{0, Bed}, {1440, Open}} },
		"unknown mode":              func(r *Rules) { r.Week = []Block{{0, "party"}} },
		"a mode with nobody":        func(r *Rules) { r.Who = map[Mode]Who{Open: Everyone} },
		"negative minutes":          func(r *Rules) { r.DailyMinutes = -1 },
		"negative extra minutes":    func(r *Rules) { r.Extra = -1 },
		"a date that is not a date": func(r *Rules) { r.DayOff = "tomorrow" },
	} {
		r := Default()
		spoil(&r)
		if r.Check() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Whatever the time, a refusal that names a time must be true: just before it
// the contact is still refused, and at it they get through.
func TestUntilIsHonest(t *testing.T) {
	r := Default()
	for m := 0; m < 8*24*60; m += 7 {
		now := at("00:00").Add(time.Duration(m) * time.Minute)
		for _, c := range []Contact{friend, uncle} {
			d := r.Decide(c, In, now, 0)
			if d.OK {
				if end := now.Add(d.Limit); c.Max == 0 && r.Decide(c, In, end, 0).OK {
					t.Fatalf("%s: limit ends at %s, but the door is still open", stamp(now), stamp(end))
				}
				continue
			}
			if r.Decide(c, In, d.Until.Add(-time.Minute), 0).OK || !r.Decide(c, In, d.Until, 0).OK {
				t.Fatalf("%s: told to wait until %s, which is wrong", stamp(now), stamp(d.Until))
			}
		}
	}
}
