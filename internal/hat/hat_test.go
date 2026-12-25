package hat

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line"
)

// desktop is a pretend sound card on a table: its microphones hear its own speaker,
// and somebody who talks.
type desktop struct {
	mu     sync.Mutex
	open   int
	opened int
	fail   error
	voice  []float64 // said over and over
	heard  []float64 // everything the speaker played
	at     int
	next   time.Time
}

func (d *desktop) Open() (card, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.fail != nil {
		return nil, d.fail
	}
	if d.open++; d.open > 1 {
		return nil, errors.New("the sound card is busy")
	}
	d.opened++
	d.next = time.Now()
	return d, nil
}

func (d *desktop) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.open--
	return nil
}

func (d *desktop) Swap(play *[block]float64) (heard, played [block]float64, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.next = d.next.Add(16 * time.Millisecond)
	d.mu.Unlock()
	time.Sleep(time.Until(d.next))
	d.mu.Lock()
	if d.fail != nil {
		return heard, played, d.fail
	}
	d.heard = append(d.heard, play[:]...)
	for i := range heard {
		if n := len(d.heard) - block + i - 40; n >= 0 {
			heard[i] = .4 * d.heard[n]
		}
		if len(d.voice) > 0 {
			heard[i] += d.voice[d.at%len(d.voice)]
			d.at++
		}
	}
	return heard, *play, nil
}

func (d *desktop) set(f func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f()
}

func table(t *testing.T) (*phone, *desktop) {
	d := &desktop{}
	p := newPhone(d.Open, slog.New(slog.DiscardHandler))
	t.Cleanup(func() {
		_ = p.Close()
		p.using.Lock() // it must let go of the sound card
		defer p.using.Unlock()
		if d.open != 0 {
			t.Error("the sound card stays open")
		}
	})
	return p, d
}

// did collects what the telephone tells, as one word for each event.
func did(p *phone, within time.Duration) (all []string) {
	end := time.After(within)
	for {
		select {
		case e := <-p.events:
			w := string(e.Kind)
			if e.Kind == line.Digit {
				w = string(rune(e.Digit))
			}
			all = append(all, w)
		case <-end:
			return all
		}
	}
}

func same(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func push(p *phone, at *time.Time, long time.Duration) {
	p.press(true, *at)
	for end := at.Add(long); at.Before(end); *at = at.Add(beat) {
		p.tick(Ready, *at)
	}
	p.press(false, *at)
	*at = at.Add(150 * time.Millisecond)
	p.tick(Ready, *at)
}

func TestButton(t *testing.T) {
	p, _ := table(t)
	now := time.Now()
	for range 3 {
		push(p, &now, 120*time.Millisecond)
	}
	same(t, did(p, 10*time.Millisecond))
	now = now.Add(time.Second)
	p.tick(Ready, now)
	same(t, did(p, 10*time.Millisecond), "lift", "3", "#")
	push(p, &now, 100*time.Millisecond)
	same(t, did(p, 10*time.Millisecond), "hang")

	// A press right after a call is somebody who was too slow, not a new call.
	push(p, &now, 100*time.Millisecond)
	now = now.Add(time.Second)
	p.tick(Ready, now)
	same(t, did(p, 10*time.Millisecond))

	// Holding it down plays the messages, and letting go does nothing more.
	now = now.Add(time.Second)
	push(p, &now, 1500*time.Millisecond)
	now = now.Add(time.Second)
	p.tick(Ready, now)
	same(t, did(p, 10*time.Millisecond), "lift", "*")
	push(p, &now, 100*time.Millisecond)
	same(t, did(p, 10*time.Millisecond), "hang")
}

func TestRinging(t *testing.T) {
	t.Parallel()
	p, d := table(t)
	p.Ring(line.Caller{Pattern: 2})
	same(t, did(p, 700*time.Millisecond), "ringing")
	now := time.Now()
	push(p, &now, 100*time.Millisecond)
	same(t, did(p, 50*time.Millisecond), "answer")
	d.set(func() {
		if l := loudness(d.heard); l < .05 || l > .3 {
			t.Errorf("the bell is %.3f loud", l)
		}
	})
	p.Ring(line.Caller{})
	same(t, did(p, 10*time.Millisecond), "ring-failed")
	push(p, &now, 100*time.Millisecond)

	// The caller gave up just before the press.
	now = now.Add(2 * time.Second)
	p.Ring(line.Caller{})
	did(p, 100*time.Millisecond)
	p.StopRing()
	now = time.Now()
	push(p, &now, 100*time.Millisecond)
	p.tick(Ready, now.Add(time.Second))
	same(t, did(p, 10*time.Millisecond))
}

// Nothing the microphones hear may leave while nobody is on the phone.
func TestMicrophonesAreOff(t *testing.T) {
	t.Parallel()
	p, d := table(t)
	d.set(func() { d.voice = speech(.05, "new") })
	time.Sleep(100 * time.Millisecond)
	d.set(func() {
		if d.opened != 0 {
			t.Error("the sound card is on without a reason")
		}
	})
	p.Ring(line.Caller{})
	time.Sleep(300 * time.Millisecond)
	select {
	case <-p.audio:
		t.Error("the microphones are heard while it rings")
	default:
	}
	p.StopRing()
	time.Sleep(100 * time.Millisecond)
	d.set(func() {
		if d.open != 0 {
			t.Error("the sound card stays on after ringing")
		}
	})
}

func TestCallEnds(t *testing.T) {
	t.Parallel()
	for name, tone := range map[string][]byte{
		"dial tone": media.Tone(1000, .1, 350, 440),
		"off hook":  append(media.Tone(500, .08, 480, 620), media.Hush(500)...),
	} {
		t.Run(name, func(t *testing.T) {
			p, d := table(t)
			now := time.Now()
			p.mu.Lock()
			p.lift(line.Lift, "1#", now)
			p.mu.Unlock()
			p.Play(tone) // right after lifting, before the digits arrive
			p.Flush()
			p.Play(media.Tone(1700, .1, 1000))
			p.Play(tone)
			same(t, did(p, 1500*time.Millisecond), "lift", "1", "#")
			same(t, did(p, 500*time.Millisecond), "hang")
			d.set(func() {
				var b []byte
				for _, v := range d.heard {
					b = append(b, media.Encode(int16(32767*v)))
				}
				for _, hz := range []float64{350, 440, 480, 620} {
					if s := media.Share(b, hz); s > .02 {
						t.Errorf("the tone of %.0f Hz can be heard: %.2f", hz, s)
					}
				}
				if s := media.Share(b[2000:13000], 1000); s < .9 {
					t.Errorf("the sound before it can't be heard: %.2f", s)
				}
			})
		})
	}
	for name, tone := range map[string][]byte{
		"ringback": append(media.Tone(2000, .08, 440, 480), media.Hush(4000)...),
		"bye":      media.Tone(160, .1, 480),
		"silence":  media.Hush(1000),
		"beep":     media.Tone(400, .2, 1000),
	} {
		if toDial, toHangUp := asks(tone); toDial || toHangUp {
			t.Errorf("%s counts as the end of a call", name)
		}
	}
}

// Both directions of a call at once: the far voice comes out of the speaker, the
// near voice goes out, and the far voice does not come back.
func TestCall(t *testing.T) {
	t.Parallel()
	p, d := table(t)
	near := speech(.02, nearWords...)
	p.mu.Lock()
	p.lift(line.Answer, "", time.Now())
	p.mu.Unlock()
	far := speech(.1, farWords...)
	var out []float64
	var wg sync.WaitGroup
	wg.Go(func() {
		for end := time.After(7 * time.Second); ; {
			select {
			case f := <-p.Audio():
				for _, b := range f {
					out = append(out, float64(media.Decode(b))/32768)
				}
			case <-end:
				return
			}
		}
	})
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for i := range 200 { // 4 seconds of the far voice, then the near one
		<-tick.C
		f := make([]byte, line.FrameBytes)
		for j := range f {
			f[j] = media.Encode(int16(32767 * far[i*line.FrameBytes+j]))
		}
		p.Talk(f)
	}
	d.set(func() { d.voice = near })
	wg.Wait()
	if len(out) < 6*media.Rate {
		t.Fatalf("only %.1f seconds of sound came out", float64(len(out))/media.Rate)
	}
	d.set(func() {
		if l := loudness(d.heard[4000:30000]); l < .07 {
			t.Errorf("the far voice is only %.3f loud", l)
		}
	})
	back, voice := loudness(out[8000:30000]), loudness(out[36000:])
	t.Logf("the far voice comes back at %.1f dB, the near voice goes out at %.1f dB", db(back), db(voice))
	if db(back) > -50 {
		t.Errorf("the far voice comes back at %.1f dB", db(back))
	}
	if db(voice) < -30 {
		t.Errorf("the near voice goes out at only %.1f dB", db(voice))
	}
}

// Before there is a home, holding the button lets somebody hear themselves.
func TestCheck(t *testing.T) {
	t.Parallel()
	p, d := table(t)
	now := time.Now()
	p.press(true, now)
	p.tick(Starting, now.Add(2*time.Second))
	p.press(false, now.Add(2*time.Second))
	time.Sleep(700 * time.Millisecond)
	d.set(func() { d.voice, d.at = speech(.05, "new"), 0 })
	time.Sleep(3300 * time.Millisecond)
	d.set(func() { d.voice, d.heard = nil, nil })
	time.Sleep(3 * time.Second)
	d.set(func() {
		if l := loudness(d.heard); l < .03 {
			t.Errorf("nobody can hear themselves: %.3f", l)
		}
	})
	select {
	case <-p.audio:
		t.Error("the check leaves the board")
	default:
	}
	same(t, did(p, 1500*time.Millisecond))
	d.set(func() {
		if d.open != 0 {
			t.Error("the microphones stay on after the check")
		}
	})
}

// Somebody is about to press when it starts to ring. That press was meant for something else.
func TestPressBeforeRinging(t *testing.T) {
	for name, held := range map[string]time.Duration{"a press": 100 * time.Millisecond, "a long one": 3 * time.Second} {
		p, _ := table(t)
		now := time.Now()
		p.tick(Ready, now)
		p.press(true, now)
		p.Ring(line.Caller{})
		for at := time.Duration(0); at < held; at += beat {
			p.tick(Ready, now.Add(at))
		}
		p.press(false, now.Add(held))
		p.tick(Ready, now.Add(held+2*pressWait))
		if got := did(p, 100*time.Millisecond); len(got) != 1 || got[0] != "ringing" {
			t.Errorf("%s: %v", name, got)
		}
		p.press(true, now.Add(held+3*time.Second))
		same(t, did(p, 10*time.Millisecond), "answer")
	}
}

// Without a network the lights say so, and the board is free again afterwards.
func TestAlone(t *testing.T) {
	var mu sync.Mutex
	lit := map[color]int{}
	d := &desktop{}
	h := &Hat{cfg: Config{Log: slog.New(slog.DiscardHandler)}, open: d.Open, lookIn: time.Second,
		button: func(ctx context.Context, _ func(bool)) error { <-ctx.Done(); return ctx.Err() },
		keypad: func(ctx context.Context, _ func(int), _ func(byte)) error { <-ctx.Done(); return ctx.Err() },
		lights: func(is [3]color) error {
			mu.Lock()
			defer mu.Unlock()
			for _, c := range is {
				switch {
				case c[0] > c[2]:
					lit[orange]++
				case c[2] > c[0]:
					lit[blue]++
				}
			}
			return nil
		}}
	ctx, stop := context.WithTimeout(t.Context(), 1500*time.Millisecond)
	defer stop()
	_ = h.Alone(ctx)
	mu.Lock()
	if lit[orange] < 10 || lit[blue] > 0 {
		t.Error("without a network:", lit)
	}
	mu.Unlock()
	ctx, stop = context.WithTimeout(t.Context(), 1500*time.Millisecond)
	defer stop()
	_ = h.Run(ctx, func(line.Line) {})
	mu.Lock()
	defer mu.Unlock()
	if lit[blue] < 10 {
		t.Error("with a network again:", lit)
	}
}

func TestSilenceHangsUp(t *testing.T) {
	p, _ := table(t)
	now := time.Now()
	p.mu.Lock()
	p.lift(line.Lift, "", now)
	p.mu.Unlock()
	p.Play(media.Hush(1000))
	p.tick(Ready, now.Add(89*time.Second))
	same(t, did(p, 10*time.Millisecond), "lift")
	p.tick(Ready, now.Add(91*time.Second))
	same(t, did(p, 10*time.Millisecond), "hang")
}

func TestTalkNeverLags(t *testing.T) {
	p := newPhone(nil, slog.New(slog.DiscardHandler))
	p.up = true
	f := make([]byte, line.FrameBytes)
	for range 100 {
		p.Talk(f)
		if len(p.talk) > talkMost {
			t.Fatalf("%d ms wait", len(p.talk)/8)
		}
	}
	p.clear()
	p.Talk(f)
	if p.voice() != nil {
		t.Error("it does not wait for a little more")
	}
}

func TestBrokenSound(t *testing.T) {
	t.Parallel()
	d := &desktop{fail: errors.New("no board")}
	h := &Hat{cfg: Config{Log: slog.New(slog.DiscardHandler)}, open: d.Open,
		button: func(ctx context.Context, _ func(bool)) error { <-ctx.Done(); return ctx.Err() },
		keypad: func(ctx context.Context, _ func(int), _ func(byte)) error { <-ctx.Done(); return ctx.Err() },
		lights: func([3]color) error { return errors.New("no lights") }, lookIn: 300 * time.Millisecond}
	ctx, stop := context.WithCancel(t.Context())
	found := make(chan *phone, 1)
	over := make(chan error)
	go func() { over <- h.Run(ctx, func(l line.Line) { found <- l.(*phone) }) }()
	select {
	case <-found:
		t.Fatal("a telephone without sound")
	case <-time.After(100 * time.Millisecond):
	}
	d.set(func() { d.fail = nil })
	p := <-found
	same(t, did(p, 50*time.Millisecond)) // nothing from before it was found
	p.Ring(line.Caller{})
	same(t, did(p, 100*time.Millisecond), "ringing")
	d.set(func() { d.fail = errors.New("somebody took it off") })
	same(t, did(p, 100*time.Millisecond), "ring-failed", "lost")
	d.set(func() { d.fail = nil })
	same(t, did(p, time.Second), "ready")
	stop()
	if err := <-over; !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

func TestSettings(t *testing.T) {
	f := filepath.Join(t.TempDir(), "hat.txt")
	if s, err := readSettings(f); err != nil || s != usualSettings {
		t.Error(s, err)
	}
	b, err := os.ReadFile("hat.txt")
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]settings{
		string(b):                               usualSettings,
		"\ufeffVolume = 10\r\nmicrophone=1\r\n": {10, 1},
		"volume = loud\nmicrophone = 3\n":       {6, 3},
		"volume = 11\nvolume =\n":               {6, 6},
	} {
		if err := os.WriteFile(f, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if s, _ := readSettings(f); s != want {
			t.Errorf("%q: %v", text, s)
		}
	}
	if s := (settings{10, 10}); s.speaker() != 0 || s.mics() != 42 {
		t.Error(s.speaker(), s.mics())
	}
}

func TestLights(t *testing.T) {
	p := newPhone(nil, slog.New(slog.DiscardHandler))
	p.state = Ready
	now := time.UnixMilli(1_000_000)
	on := func(is [3]color) (n int) {
		for _, c := range is {
			if c != (color{}) {
				n++
			}
		}
		return n
	}
	if is := p.look(now); is[1] != dim || on(is) != 1 {
		t.Error("ready:", is)
	}
	for n := 1; n <= 9; n++ {
		p.presses = n
		if is := p.look(now); on(is) != (n-1)%3+1 || is[0] != counts[(n-1)/3] {
			t.Errorf("%d presses: %v", n, is)
		}
	}
	p.bell = &line.Caller{}
	if on(p.look(now)) == on(p.look(now.Add(200*time.Millisecond))) {
		t.Error("the bell doesn't blink")
	}
	p.bell, p.up, p.talked, p.state = nil, true, now, Trouble
	if is := p.look(now); is != [3]color{green, green, green} {
		t.Error("a call:", is)
	}
	if b := apa102([3]color{{1, 2, 3}}); len(b) != 20 || b[4] != 0xE6 || b[5] != 3 || b[7] != 1 {
		t.Error(b)
	}
}

// The voice in the room gets the usual loudness, from near and from far.
func TestLevel(t *testing.T) {
	for _, loud := range []float64{.01, .03, .1, .3} {
		x := speech(loud, farWords...)
		r := noise(len(x))
		m := newMouth()
		var out []float64
		var none [block]float64
		for i := 0; i+block <= len(x); i += block {
			var b [block]float64
			for j := range b {
				b[j] = x[i+j] + .0003*r[i+j]
			}
			for _, f := range m.hear(&b, &none) {
				for _, c := range f {
					out = append(out, float64(media.Decode(c))/32768)
				}
			}
		}
		got := db(loudness(out[len(out)/2:]))
		t.Logf("%.0f dB becomes %.0f dB", db(loud), got)
		if got < -29 || got > -16 {
			t.Errorf("a voice of %.0f dB becomes %.0f dB", db(loud), got)
		}
	}
	for v := -3.; v < 3; v += .01 {
		if a, b := soft(v), soft(v+.01); a > b || math.Abs(a) > 1 {
			t.Fatal("too loud", v, a)
		}
	}
}

func TestResample(t *testing.T) {
	for _, by := range []int{1, 2, 3, 4, 6, 12} {
		up, down := newResample(by), newResample(by)
		buf := make([]float64, block*by)
		var in, out []float64
		for i := range 40 {
			var x, y [block]float64
			for j := range x {
				x[j] = .3 * math.Sin(2*math.Pi*1000*float64(i*block+j)/8000)
			}
			up.up(&x, buf)
			down.down(buf, &y)
			in, out = append(in, x[:]...), append(out, y[:]...)
		}
		late := 0
		if by > 1 {
			late = 32 // the filters take 2 ms each
		}
		clean, loud := alike(in[1000:4000], out[1000+late:4000+late])
		if clean < 40 || math.Abs(loud) > .5 {
			t.Errorf("%d times 8000: %.0f dB clean, %.1f dB loud", by, clean, loud)
		}
	}
}
