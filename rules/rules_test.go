package rules

import (
	"slices"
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
	sister = Contact{Known: true, In: true, Out: true, Family: true}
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
		{name: "friday night starts late and ends at the weekend time", c: friend, dir: In, at: at("22:30", "2026-05-08"), want: ClosedHour, until: "2026-05-09 08:00"},
		{name: "a friday evening is long", c: friend, dir: In, at: at("21:30", "2026-05-08"), limit: 15 * time.Minute},
		{name: "a sunday evening is a school night", c: friend, dir: In, at: at("21:00", "2026-05-10"), want: ClosedHour, until: "2026-05-11 07:00"},
		{name: "a call that would run into quiet time ends there", c: friend, dir: Out, at: at("17:20"), limit: 10 * time.Minute},
		{name: "friend minutes run out", c: friend, dir: Out, at: at("16:00"), used: time.Hour, want: NoMinutes, until: "2026-05-07 00:00"},
		{name: "the last four minutes", c: friend, dir: Out, at: at("16:00"), used: 56 * time.Minute, limit: 4 * time.Minute},
		{name: "grown-ups never use up friend minutes", c: uncle, dir: Out, at: at("16:00"), used: 5 * time.Hour, limit: 90 * time.Minute},
		{name: "a sister never uses up friend minutes", c: sister, dir: Out, at: at("16:00"), used: 5 * time.Hour, limit: 90 * time.Minute},
		{name: "a sister keeps the hours", c: sister, dir: Out, at: at("18:00"), want: ClosedHour, until: "2026-05-06 18:30"},
		{name: "a break stops both ways", c: with(friend, func(c *Contact) { c.Break = true }), dir: Out, at: at("16:00"), want: Break},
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
	if d := r.Decide(sister, In, now, 0); !d.OK {
		t.Errorf("and family: got %+v", d)
	}
	if d := r.Decide(friend, In, now, 0); d.Reason != Hushed {
		t.Errorf("pausing friends stops friends: got %+v", d)
	}
	if d := r.Decide(friend, In, r.HushUntil, 0); !d.OK {
		t.Errorf("a hush ends by itself: got %+v", d)
	}
}

func TestDaysOff(t *testing.T) {
	r := Default()
	r.Off = []Days{{"2026-05-06", "2026-05-07"}}
	if m := r.ModeAt(at("10:00")); m != Open {
		t.Errorf("a snow day has no school hours, got %s", m)
	}
	if m := r.ModeAt(at("21:30")); m != Open {
		t.Errorf("the evening between two days off is long, got %s", m)
	}
	if m := r.ModeAt(at("21:30", "2026-05-07")); m != Bed {
		t.Errorf("the evening before school is short, got %s", m)
	}
	if m := r.ModeAt(at("10:00", "2026-05-08")); m != School {
		t.Errorf("after the days off there is school again, got %s", m)
	}
	if n := r.MinutesOn(at("16:00")); n != r.EndMinutes {
		t.Errorf("a day off has %d minutes with friends, want %d", n, r.EndMinutes)
	}
}

func TestChangeOff(t *testing.T) {
	const today = "2026-12-20"
	change := func(off []Days, from, to string, add bool) []Days { return ChangeOff(off, Days{from, to}, add, today) }
	off := change([]Days{{"2026-11-26", "2026-11-27"}}, "2026-12-24", "2026-12-31", true)
	if want := []Days{{"2026-12-24", "2026-12-31"}}; !slices.Equal(off, want) {
		t.Fatalf("got %v, want %v", off, want)
	}
	off = change(off, "2027-01-01", "2027-01-03", true)
	if want := []Days{{"2026-12-24", "2027-01-03"}}; !slices.Equal(off, want) {
		t.Fatalf("stretches that touch: got %v, want %v", off, want)
	}
	off = change(off, "2026-12-28", "2026-12-28", false)
	if want := []Days{{"2026-12-24", "2026-12-27"}, {"2026-12-29", "2027-01-03"}}; !slices.Equal(off, want) {
		t.Fatalf("a day in the middle: got %v, want %v", off, want)
	}
	if off = change(off, "2026-12-01", "2027-02-01", false); len(off) != 0 {
		t.Fatalf("all of them: got %v", off)
	}
}

// The night belongs to the next day, whatever else the plan says.
func TestNight(t *testing.T) {
	r := Default()
	r.Week = []Block{{0, Bed}, {420, Open}, {20 * 60, Quiet}, {21 * 60, Bed}}
	r.End = []Block{{0, Bed}, {480, Open}, {19*60 + 30, Quiet}, {23 * 60, Bed}}
	for _, tc := range []struct {
		date string
		want []Block
	}{
		{"2026-05-06", r.Week}, // wednesday
		{"2026-05-08", []Block{{0, Bed}, {420, Open}, {20 * 60, Quiet}, {23 * 60, Bed}}}, // friday
		{"2026-05-09", r.End}, // saturday
		{"2026-05-10", []Block{{0, Bed}, {480, Open}, {19*60 + 30, Quiet}, {21 * 60, Bed}}}, // sunday
	} {
		if got := r.Day(at("16:00", tc.date)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.date, got, tc.want)
		}
	}
	r.Week[3].Start = 19 * 60 // before the quiet time of the other plan
	r.Week[2].Start = 18 * 60
	if got := r.Day(at("16:00", "2026-05-10")); !slices.Equal(got, []Block{{0, Bed}, {480, Open}, {19 * 60, Bed}}) {
		t.Errorf("an early night swallows what comes after it: %v", got)
	}
	r.End = []Block{{0, Open}}
	if got := r.Day(at("16:00", "2026-05-08")); !slices.Equal(got, r.Week) {
		t.Errorf("without a night in one plan, each plan stays as it is: %v", got)
	}
}

func TestOpenForNow(t *testing.T) {
	r := Default()
	for _, tc := range []struct {
		name  string
		now   time.Time
		open  time.Duration
		used  time.Duration
		limit time.Duration
	}{
		{"at night", at("22:00"), 30 * time.Minute, 0, 30 * time.Minute},
		{"when the minutes are used up", at("16:00"), 30 * time.Minute, 2 * time.Hour, 30 * time.Minute},
		{"it takes nothing away", at("16:00"), 10 * time.Minute, 0, time.Hour},
		{"from quiet time into open hours", at("18:15"), 30 * time.Minute, 0, time.Hour},
		{"into quiet time", at("17:15"), 30 * time.Minute, 0, 30 * time.Minute},
	} {
		r.OpenUntil = tc.now.Add(tc.open)
		c := with(friend, func(c *Contact) { c.Max = 0 })
		if d := r.Decide(c, Out, tc.now, tc.used); !d.OK || d.Limit != tc.limit {
			t.Errorf("%s: %+v, want a call of up to %v", tc.name, d, tc.limit)
		}
	}
	if d := r.Decide(Contact{}, In, at("17:20"), 0); d.OK {
		t.Error("a stranger got through")
	}
}

func TestOpenForNowUsesHomeClock(t *testing.T) {
	// At 10 pm at home it's still a free afternoon on the server.
	now := time.Date(2026, 5, 6, 22, 0, 0, 0, time.UTC)
	r := Default()
	r.OpenUntil = now.Add(15 * time.Minute).In(time.FixedZone("server", -6*60*60))
	c := with(friend, func(c *Contact) { c.Max = 0 })
	if d := r.Decide(c, Out, now, 0); !d.OK || d.Limit != 15*time.Minute {
		t.Fatalf("a call should end when the exception expires at home: %+v", d)
	}
}

func TestRest(t *testing.T) {
	r, now := Default(), at("16:00")
	r.RestUntil = now.Add(time.Hour)
	r.OpenUntil = r.RestUntil
	if d := r.Decide(friend, In, now, 0); d.Reason != Resting || !d.Until.Equal(r.RestUntil) {
		t.Errorf("a kid who wants quiet is not rung: %+v", d)
	}
	if d := r.Decide(friend, Out, now, 0); !d.OK {
		t.Errorf("but may call: %+v", d)
	}
	if d := r.Decide(gran, In, now, 0); !d.OK {
		t.Errorf("and any-time people still get through: %+v", d)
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
	for name, r := range map[string]Rules{"first": Begin(First), "bigger": Begin(Bigger), "nearly": Begin(Nearly), "always open": AlwaysOpen()} {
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
		"negative minutes":          func(r *Rules) { r.WeekMinutes = -1 },
		"too many minutes":          func(r *Rules) { r.EndMinutes = 1441 },
		"a date that is not a date": func(r *Rules) { r.Off = []Days{{"tomorrow", "tomorrow"}} },
		"days off that end first":   func(r *Rules) { r.Off = []Days{{"2026-05-07", "2026-05-06"}} },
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
