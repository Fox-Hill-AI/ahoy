package hat

import (
	"slices"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line"
)

func TestKeys(t *testing.T) {
	p, _ := table(t)
	now := time.Now()
	p.tick(Ready, now)
	type at struct {
		k     byte
		after time.Duration
	}
	for _, x := range []struct {
		name string
		keys []at
		did  []string
	}{
		{"one key calls the crew", []at{{'5', 0}}, []string{"lift", "5"}},
		{"a long number", []at{{'5', 0}, {'5', 300 * time.Millisecond}, {'0', 100 * time.Millisecond}, {pickUp, time.Second}}, []string{"lift", "5", "5", "0", "#"}},
		{"messages", []at{{'*', 0}}, []string{"lift", "*"}},
		{"the handset first", []at{{pickUp, 0}, {'2', time.Second}}, []string{"lift", "2"}},
		{"the pound key first", []at{{'#', 0}, {'2', time.Second}}, []string{"lift", "2"}},
		{"nothing to put down", []at{{putDown, 0}}, nil},
	} {
		for _, k := range x.keys {
			now = now.Add(k.after)
			p.key(k.k, now)
		}
		if got := did(p, 10*time.Millisecond); !slices.Equal(got, x.did) {
			t.Errorf("%s: %v", x.name, got)
		}
		p.key(putDown, now)
		if got := did(p, 10*time.Millisecond); x.did != nil && !slices.Equal(got, []string{"hang"}) {
			t.Errorf("%s: %v in the end", x.name, got)
		}
		now = now.Add(100 * time.Millisecond) // whoever redials at once must not lose the first digit
	}

	// The button hangs up as well.
	p.key('1', now)
	push(p, &now, 100*time.Millisecond)
	same(t, did(p, 10*time.Millisecond), "lift", "1", "hang")
}

func TestKeysWhileRinging(t *testing.T) {
	p, _ := table(t)
	now := time.Now()
	for _, k := range []byte{'7', '#', '*', pickUp} {
		p.Ring(line.Caller{})
		did(p, 100*time.Millisecond)
		p.key(putDown, now)
		same(t, did(p, 10*time.Millisecond))
		p.key(k, now) // it answers, and isn't dialed
		same(t, did(p, 10*time.Millisecond), "answer")
		p.key(putDown, now)
		same(t, did(p, 10*time.Millisecond), "hang")
	}

	// The caller gave up just before. One key was meant to answer, so it only gives a dial tone. But three are a
	// number, however slowly they come, and the same key again is another try. Help never waits.
	for _, x := range []struct {
		keys string
		each time.Duration
		did  []string
	}{
		{"5", 0, []string{"lift"}},
		{"5", 0, []string{"lift"}}, // it doesn't add up
		{"911", 400 * time.Millisecond, []string{"lift", "9", "1", "1"}},
		{"911", 4 * time.Second, []string{"lift", "9", "1", "1"}},
		{"999", 2 * time.Second, []string{"lift", "9", "9", "9"}},
		{"55", 2 * time.Second, []string{"lift", "5"}},
		{"11", 4 * time.Second, []string{"lift", "1"}},
		{"5512", 200 * time.Millisecond, []string{"lift", "5", "5", "1", "2"}},
		{"0", 0, []string{"lift", "0"}},
		{"*", 0, []string{"lift", "*"}},
	} {
		p.Ring(line.Caller{})
		did(p, 100*time.Millisecond)
		p.StopRing()
		now = time.Now()
		for i, k := range []byte(x.keys) {
			p.key(k, now.Add(time.Duration(i)*x.each))
		}
		if got := did(p, 10*time.Millisecond); !slices.Equal(got, x.did) {
			t.Errorf("%s: %v", x.keys, got)
		}
		p.Release()
		did(p, 10*time.Millisecond)
	}
	// Much later the same key is a new call.
	p.key('5', now.Add(5*time.Second))
	same(t, did(p, 10*time.Millisecond), "lift", "5")
}

// Somebody who picks up first hears the dial tone, and it doesn't stay on forever.
func TestDialTone(t *testing.T) {
	t.Parallel()
	p, d := table(t)
	now := time.Now()
	p.tick(Ready, now)
	p.key(pickUp, now)
	tone := media.Tone(1000, .1, 350, 440)
	p.Play(tone)
	p.Play(tone)
	same(t, did(p, 1900*time.Millisecond), "lift")
	d.set(func() {
		if l := loudness(d.heard[4000:12000]); l < .08 {
			t.Errorf("the dial tone is only %.3f loud", l)
		}
	})
	p.tick(Ready, now.Add(dialFor-time.Second))
	same(t, did(p, 10*time.Millisecond))
	p.tick(Ready, now.Add(dialFor+time.Second))
	same(t, did(p, 10*time.Millisecond), "hang")

	// After a number the same tone means that the call is over.
	p.key(pickUp, time.Now())
	p.Play(tone)
	p.key('3', time.Now())
	p.Flush()
	time.Sleep(settle)
	p.Play(tone)
	same(t, did(p, 100*time.Millisecond), "lift", "3", "hang")
}

// Both sides hear the notes of a key, so that menus understand them. They fill about half of the quarter of a second here.
func TestNotes(t *testing.T) {
	t.Parallel()
	p, d := table(t)
	p.key('1', time.Now())
	time.Sleep(300 * time.Millisecond)
	for len(p.audio) > 0 {
		<-p.audio
	}
	d.set(func() { d.heard = nil })
	p.key('7', time.Now())
	var out []byte
	for end := time.After(250 * time.Millisecond); ; {
		select {
		case f := <-p.audio:
			out = append(out, f...)
			continue
		case <-end:
		}
		break
	}
	var in []byte
	d.set(func() {
		for _, v := range d.heard {
			in = append(in, media.Encode(int16(32767*v)))
		}
	})
	for name, x := range map[string][]byte{"here": in, "there": out} {
		if low, high := media.Share(x, 852), media.Share(x, 1209); low < .18 || high < .18 {
			t.Errorf("%s: %.2f of 852 Hz and %.2f of 1209 Hz", name, low, high)
		}
	}
	did(p, 0)

	// A handful of keys at once stay in order, and a jammed key doesn't beep for minutes.
	for range 100 {
		p.key('1', time.Now())
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if long := time.Duration(len(p.beeps)) * time.Second / media.Rate; long > 5*time.Second {
		t.Errorf("it beeps for %v", long)
	}
}
