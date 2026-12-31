package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/server"
	"github.com/Fox-Hill-AI/ahoy/internal/sipline"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/line"
	"github.com/Fox-Hill-AI/ahoy/line/simline"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

// logbook keeps what the bridge logs: a test reads the pairing numbers there.
type logbook struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logbook) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(b)
}

func (l *logbook) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// Most of a test is waiting for what a telephone says, in real time. So homes that share nothing run beside each other, more
// of them than the computer has processors. Only those with an Asterisk run alone.
func TestMain(m *testing.M) {
	newsAgain = 500 * time.Millisecond
	flag.Parse()
	_ = flag.Set("test.parallel", "12")
	os.Exit(m.Run())
}

// home is a family with a server, a captain's browser and old telephones.
type home struct {
	t    *testing.T
	url  string
	c    *http.Client
	db   *store.DB
	srv  *server.Server
	pbx  *sipline.Trunk
	log  *logbook
	dir  string
	web  *httptest.Server
	stop context.CancelFunc
	done chan struct{}
	said string  // when a telephone was given to somebody
	now  *Bridge // the one that runs
}

func newHome(t *testing.T) *home { return newHomeWith(t, nil) }

// newHomeWith is a home whose lines are pretend.
func newHomeWith(t *testing.T, lines server.Trunk, emergency ...string) *home {
	t.Helper()
	db, err := store.Open(t.TempDir() + "/ahoy.db")
	if err != nil {
		t.Fatal(err)
	}
	h := &home{t: t, db: db, log: &logbook{}, dir: t.TempDir(), said: "paired"}
	h.srv = server.New(server.Config{DB: db, Emergency: emergency})
	sound, err := media.NewEngine(media.Config{Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	h.pbx = sipline.New(sipline.Config{Server: h.srv, Media: sound, Roots: trusted, Log: slog.New(slog.NewTextHandler(h.log, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	if h.srv.SetTrunk(h.pbx); lines != nil {
		h.srv.SetTrunk(lines)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ran := make(chan struct{})
	go func() { h.srv.Run(ctx); close(ran) }()
	h.web = httptest.NewServer(h.srv.Handler())
	h.url = h.web.URL
	jar, _ := cookiejar.New(nil)
	h.c = &http.Client{Jar: jar}
	t.Cleanup(func() {
		h.unplug()
		cancel()
		<-ran
		h.pbx.Close()
		h.web.Close()
		_ = db.Close()
		if t.Failed() {
			t.Log(h.log)
		}
	})
	token, err := server.SetupToken(db)
	if err != nil {
		t.Fatal(err)
	}
	h.do("POST", "setup", map[string]any{"token": token, "home": "The Hills", "tz": "America/New_York", "name": "Mom"}, nil)
	return h
}

func (h *home) do(method, path string, in, out any) {
	h.t.Helper()
	b, _ := json.Marshal(in)
	r, _ := http.NewRequest(method, h.url+"/api/v1/"+path, bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	w, err := h.c.Do(r)
	if err != nil {
		h.t.Fatal(err)
	}
	defer w.Body.Close()
	b, _ = io.ReadAll(w.Body)
	if w.StatusCode != 200 {
		h.t.Fatalf("%s %s: %s %s", method, path, w.Status, b)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			h.t.Fatal(err)
		}
	}
}

func (h *home) people() map[string]store.Person {
	out := map[string]store.Person{}
	if err := h.db.Do(func(tx *store.Tx) error {
		w, err := tx.World()
		for _, p := range w.People {
			out[p.Name] = p
		}
		return err
	}); err != nil {
		h.t.Fatal(err)
	}
	return out
}

// child adds a child who may call and be called at any hour.
func (h *home) child(name string) string {
	h.t.Helper()
	h.do("POST", "people", map[string]any{"name": name}, nil)
	id := h.people()[name].ID
	h.do("PUT", "people/"+id+"/rules", rules.AlwaysOpen(), nil)
	return id
}

// key is the number that calls somebody from a person's phone.
func (h *home) key(from, to string) string {
	h.t.Helper()
	var w *store.World
	if err := h.db.Do(func(tx *store.Tx) (err error) { w, err = tx.World(); return err }); err != nil {
		h.t.Fatal(err)
	}
	for i, c := range w.Crew[from] {
		if c.PersonID == to {
			return string(rune('1' + i))
		}
	}
	h.t.Fatal("they are not in one crew")
	return ""
}

// plug connects telephones to a bridge.
func (h *home) plug(phones ...*simline.Phone) { h.t.Helper(); h.lines(simline.Phones(phones)) }

func (h *home) lines(p line.Provider) {
	h.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	b, err := New(ctx, Config{Server: h.url, Dir: h.dir, Name: "Kitchen phone", App: "test", Media: media.Config{Loopback: true},
		Log: slog.New(slog.NewTextHandler(h.log, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	if err != nil {
		h.t.Fatal(err)
	}
	h.now, h.stop, h.done = b, cancel, make(chan struct{})
	go func() {
		defer close(h.done)
		if err := b.Run(ctx, p); err != nil {
			h.t.Errorf("the bridge stopped: %v", err)
		}
	}()
}

func (h *home) unplug() {
	if h.stop != nil {
		h.stop()
		<-h.done
		h.stop = nil
	}
}

var numbers = regexp.MustCompile(`line=(\S+) numbers="(\d+) (\d+)"`)

// adopt gives a new telephone to a person, the way a family does.
func (h *home) adopt(p *simline.Phone, person string) {
	h.t.Helper()
	p.Lift()
	code := ""
	within(h.t, 5*time.Second, "the numbers", func() bool {
		for _, m := range numbers.FindAllStringSubmatch(h.log.String(), -1) {
			if m[1] == p.ID() {
				code = m[2] + m[3]
			}
		}
		return code != ""
	})
	hears(h.t, p, "the numbers", codeWords(code)[:4000])
	var look struct{ Name, Kind string }
	h.do("POST", "pair/look", map[string]any{"code": code}, &look)
	if look.Kind != "bridge" || look.Name != "Kitchen phone" {
		h.t.Fatalf("the Helm shows %+v", look)
	}
	h.do("POST", "pair/decide", map[string]any{"code": code, "person": person}, nil)
	hears(h.t, p, "all done", words(h.said))
	hearsTone(h.t, p, "the dial tone", 350, 440)
	p.Hang()
}

func within(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("waited %s for %s", d, what)
		}
	}
}

// hears waits until this exact sound was heard.
func hears(t *testing.T, p *simline.Phone, what string, sound []byte) {
	t.Helper()
	within(t, 25*time.Second, what, func() bool { return bytes.Contains(p.Heard(2*time.Minute), sound[:min(len(sound), 6000)]) })
}

// hearsTone waits until the newest half second is made of these tones.
func hearsTone(t *testing.T, p *simline.Phone, what string, hz ...float64) {
	t.Helper()
	within(t, 12*time.Second, what, func() bool {
		b, sum := p.Heard(200*time.Millisecond), 0.0
		for _, f := range hz {
			sum += media.Share(b, f)
		}
		return len(b) == 1600 && sum > .9
	})
}

var (
	high = media.Tone(1000, .3, 1000) // a whole number of waves, so it repeats without a click
	low  = media.Tone(1000, .3, 600)
)

func TestBackupStopsAppRingbackWhileDialing(t *testing.T) {
	p := simline.New("kitchen")
	defer p.Close()
	p.Lift()
	d := desk{line: p, call: "one", phase: trying}
	ring := protocol.Down{Type: protocol.Calling, Call: "one", State: "ringing"}
	d.server(ring)
	if !bytes.Equal(d.loop, ringback) || p.Queued() == 0 {
		t.Fatal("no app ringback")
	}
	d.server(protocol.Down{Type: protocol.Calling, Call: "one", State: "trying", Peer: &protocol.Peer{Contact: "dad", Via: "number"}})
	if !bytes.Equal(d.loop, tryingLine) || p.Queued() > 4*time.Second || p.Queued() == 0 {
		t.Fatal("app ringback was still playing during the handoff")
	}
	d.server(ring)
	if !bytes.Equal(d.loop, ringback) || p.Queued() > 6*time.Second || p.Queued() == 0 {
		t.Fatal("the line's ringback was queued behind the handoff")
	}
}

// till is a line that keeps what it was told, because a call over it costs money.
type till struct {
	pretend
	told chan string
}

func (l till) Dial(to store.Line, number string, up func(protocol.Up)) func(protocol.Down) {
	l.pretend.Dial(to, number, up)
	return func(m protocol.Down) { l.told <- m.Type }
}

// A phone on bad WiFi may be back in a moment, or not. Until then nobody hears the call, so nobody should pay for it.
func TestNobodyPaysForAPhoneThatIsAway(t *testing.T) {
	t.Parallel()
	money := till{make(pretend, 10), make(chan string, 10)}
	h := newHomeWith(t, money)
	june, mom := h.child("June"), h.people()["Mom"].ID
	entry := ""
	if err := h.db.Do(func(tx *store.Tx) error {
		w, err := tx.World()
		c, _ := w.Knows(june, mom)
		entry = c.ID
		return errors.Join(err, tx.AddLine(store.Line{ID: "l", HomeID: w.Owner, Name: "Home", Country: "1", Rings: []string{june}}))
	}); err != nil {
		t.Fatal(err)
	}
	h.do("PATCH", "crew/"+entry, map[string]any{"fallback": map[string]any{"number": "(505) 555-0142", "line": "l"}}, nil)
	a := simline.New("tin")
	h.plug(a)
	h.adopt(a, june)
	for _, early := range []bool{false, true} {
		a.Lift()
		hearsTone(t, a, "the dial tone", 350, 440)
		a.Dial(h.key(june, mom))
		if early { // before the operator has even called
			a.Away()
		}
		select {
		case n := <-money.pretend:
			if n != "15055550142" {
				t.Errorf("it called %q", n)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("no call to the backup number")
		}
		if !early {
			time.Sleep(500 * time.Millisecond)
			if len(money.told) > 0 {
				t.Errorf("the line hears %q, though she waits", <-money.told)
			}
			a.Away()
		}
		select {
		case m := <-money.told:
			if m != protocol.Stop {
				t.Errorf("the line hears %q", m)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("the number still rings")
		}
		a.Plug()
		a.Hang()
	}
}

func TestAnOldPhoneCallsAnother(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	june, theo := h.child("June"), h.child("Theo")
	a, b := simline.New("kitchen"), simline.New("hall")
	h.plug(a, b)
	h.adopt(a, june)
	h.adopt(b, theo)

	key := h.key(june, theo)
	a.Say(high)
	b.Say(low)
	a.Lift()
	hearsTone(t, a, "the dial tone", 350, 440)
	a.Dial(key)
	hearsTone(t, a, "it ringing", 440, 480)
	within(t, 5*time.Second, "the bell", func() bool { c, on := b.Bell(); return on && c.Name == "June" })
	b.Lift()
	hearsTone(t, a, "Theo", 600)
	hearsTone(t, b, "June", 1000)

	// The voice arrives without holes.
	time.Sleep(time.Second)
	a.Forget()
	time.Sleep(1200 * time.Millisecond)
	if s := media.Share(a.Heard(time.Second), 600); s < .97 {
		t.Errorf("only %.3f of what June hears is Theo", s)
	}

	b.Hang()
	hears(t, a, "the end", bye)
	hearsTone(t, a, "a fresh dial tone", 350, 440)
	a.Hang()

	// After a restart both telephones are still part of the home.
	h.unplug()
	h.plug(a, b)
	within(t, 5*time.Second, "both to come back", func() bool { return strings.Count(h.log.String(), "connected to the server") >= 4 })
	b.Lift()
	hearsTone(t, b, "the dial tone", 350, 440)
	b.Hang()
}

// Somebody on key 9 and somebody on key 1 must never pick up a call to 911, not even when it is dialed slowly.
func TestNineOneOneIsNotNineOrOne(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	june := h.child("June")
	for _, name := range []string{"Ada", "Ben", "Cleo", "Dov", "Edie", "Finn", "Gus", "Hana"} {
		h.child(name)
	}
	people := h.people()
	on := map[string]bool{}
	for name, p := range people {
		if name != "June" {
			on[h.key(june, p.ID)] = true
		}
	}
	if !on["1"] || !on["9"] {
		t.Fatalf("keys 1 and 9 need somebody on them: %v", on)
	}
	p := simline.New("kitchen")
	h.plug(p)
	h.adopt(p, june)

	p.Lift()
	hearsTone(t, p, "the dial tone", 350, 440)
	for _, d := range []string{"9", "1", "1"} {
		p.Dial(d)
		time.Sleep(2 * time.Second) // a kid who looks for the next key
	}
	hears(t, p, "that it can't", words(protocol.WhyEmergency))
	p.Hang()
	var called []string
	if err := h.db.Do(func(tx *store.Tx) error {
		l, err := tx.Calls(people["Mom"].HomeID, time.Time{}, 50)
		for _, c := range l {
			called = append(called, c.To.Name)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(called) != 1 || called[0] != "911" {
		t.Errorf("the only call should be the one to 911, not %q", called)
	}
}

// pretend is a line that always works, and only says what was dialed.
type pretend chan string

func (p pretend) Dial(_ store.Line, number string, _ func(protocol.Up)) func(protocol.Down) {
	p <- number
	return func(protocol.Down) {}
}
func (pretend) Lines([]store.Line)            {}
func (pretend) Retry(string)                  {}
func (pretend) State(string) (string, string) { return "ready", "" }

// Somebody needs 911 while the telephone rings, so the first key answers it.
func TestNineOneOneWhileItRings(t *testing.T) {
	t.Parallel()
	dialed := make(pretend, 9)
	h := newHomeWith(t, dialed)
	june, theo := h.child("June"), h.child("Theo")
	a, b := simline.New("kitchen"), simline.New("hall")
	h.plug(a, b)
	h.adopt(a, june)
	h.adopt(b, theo)
	key := h.key(theo, june)
	b.Say(low)
	call := func() {
		t.Helper()
		b.Lift()
		hearsTone(t, b, "the dial tone", 350, 440)
		b.Dial(key)
		within(t, 5*time.Second, "the bell", func() bool { _, on := a.Bell(); return on })
		a.Forget()
		a.Lift()
	}

	// Without a line for it the call goes on: Theo may help.
	call()
	a.Dial("911")
	hearsTone(t, a, "Theo", 600)
	a.Hang()
	b.Hang()

	house := h.people()["Mom"].HomeID
	if err := h.db.Do(func(tx *store.Tx) error {
		return tx.AddLine(store.Line{ID: "l", HomeID: house, Name: "Phone company", Server: "sip.example.com", Transport: "udp", User: "u", Country: "1", Emergency: true})
	}); err != nil {
		t.Fatal(err)
	}
	h.do("POST", "people/"+june+"/hush", map[string]any{"minutes": 0}, nil) // so that the server looks again
	call()
	hearsTone(t, a, "Theo", 600)
	for _, d := range []string{"9", "1", "1"} {
		a.Dial(d)
		time.Sleep(500 * time.Millisecond)
	}
	select {
	case n := <-dialed:
		if n != "911" {
			t.Errorf("it dialed %q", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nobody called 911")
	}
	hears(t, b, "that the call is over", bye)
	a.Hang()
	b.Hang()

	// The other side hangs up in the middle of the number.
	call()
	hearsTone(t, a, "Theo", 600)
	a.Dial("91")
	b.Hang()
	hears(t, a, "that the call is over", bye)
	a.Dial("1")
	select {
	case n := <-dialed:
		if n != "911" {
			t.Errorf("it dialed %q", n)
		}
	case <-time.After(2 * time.Second):
		t.Error("nobody called 911")
	}
	a.Hang()

	// Another call, soon after one that was answered: these keys are no part of that.
	call()
	a.Dial("91")
	a.Hang()
	b.Hang()
	a.Forget()
	a.Lift()
	hearsTone(t, a, "the dial tone", 350, 440)
	a.Dial("1#")
	time.Sleep(time.Second)
	a.Hang()
	if len(dialed) > 0 {
		t.Errorf("it dialed %q", <-dialed)
	}

	// Later in a call the keys are for the other side.
	call()
	hearsTone(t, a, "Theo", 600)
	time.Sleep(insteadFor)
	a.Dial("911")
	hearsTone(t, a, "Theo still", 600)
	if len(dialed) > 0 {
		t.Errorf("it dialed %q in the middle of a call", <-dialed)
	}
}

// In another country it's another number. A keypad whose first key answers has to know which one.
func TestAnotherNumberWhileItRings(t *testing.T) {
	t.Parallel()
	dialed := make(pretend, 9)
	h := newHomeWith(t, dialed, "000", "112")
	june, theo := h.child("June"), h.child("Theo")
	a, b := simline.New("hat"), simline.New("hall")
	hat := open{keys: new(atomic.Bool), number: new(atomic.Value), events: make(chan line.Event, 256)}
	hat.keys.Store(true)
	h.lines(both{opened{simline.Phones{a}, hat}, simline.Phones{b}})
	h.adopt(a, june)
	h.adopt(b, theo)
	within(t, 3*time.Second, "the keypad to know the number", func() bool { return hat.number.Load() == "000" })
	house := h.people()["Mom"].HomeID
	if err := h.db.Do(func(tx *store.Tx) error {
		return tx.AddLine(store.Line{ID: "l", HomeID: house, Name: "Phone company", Server: "sip.example.com", Transport: "udp", User: "u", Country: "61", Emergency: true})
	}); err != nil {
		t.Fatal(err)
	}
	h.do("POST", "people/"+june+"/hush", map[string]any{"minutes": 0}, nil)
	called := func(when string) {
		t.Helper()
		select {
		case n := <-dialed:
			if n != "000" {
				t.Errorf("%s it dialed %q", when, n)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s nobody called 000", when)
		}
	}
	for _, keys := range []string{"000", "5000"} { // the second one answered first, and then dialed
		b.Lift()
		hearsTone(t, b, "the dial tone", 350, 440)
		b.Dial(h.key(theo, june))
		within(t, 5*time.Second, "the bell", func() bool { _, on := a.Bell(); return on })
		b.Forget()
		a.Lift()
		a.Dial(keys)
		called("with " + keys)
		hears(t, b, "that the call is over", bye)
		a.Hang()
		b.Hang()
	}

	// Zero alone is Help. Somebody who dials slowly has time for the rest of the number.
	a.Lift()
	for range 3 {
		a.Dial("0")
		time.Sleep(2 * time.Second)
	}
	called("slowly")
}

// Where the number is 102, a key that was too late to answer may come before the zero of Help.
func TestHelpAfterALateKey(t *testing.T) {
	t.Parallel()
	h := newHomeWith(t, nil, "102")
	june, mom := h.child("June"), h.people()["Mom"].ID
	a, b := simline.New("kitchen"), simline.New("hall")
	h.plug(a, b)
	h.adopt(a, june)
	h.adopt(b, mom)
	a.Lift()
	hearsTone(t, a, "the dial tone", 350, 440)
	a.Dial("10")
	within(t, numberWait+3*time.Second, "Help to ring Mom", func() bool { c, on := b.Bell(); return on && c.Name == "June" })
}

func TestWhatAnOldPhoneSays(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	june, theo := h.child("June"), h.child("Theo")
	p := simline.New("kitchen")
	h.plug(p)
	h.adopt(p, june)

	// Help. A pound key after the number doesn't cut that off.
	p.Lift()
	hearsTone(t, p, "the dial tone", 350, 440)
	p.Dial("911")
	time.Sleep(500 * time.Millisecond)
	p.Dial("#")
	within(t, 15*time.Second, "all of the sentence that it can't", func() bool {
		return bytes.Contains(p.Heard(time.Minute), words(protocol.WhyEmergency))
	})
	p.Hang()

	p.Lift()
	p.Dial("7")
	hears(t, p, "nobody is on 7", words(string(rules.NotInCrew)))
	hearsTone(t, p, "the dial tone again", 350, 440)
	p.Dial("5551234567#")
	house := h.people()["Mom"].HomeID
	within(t, 5*time.Second, "the call in the log", func() bool {
		n := 0
		_ = h.db.Do(func(tx *store.Tx) error {
			l, err := tx.Calls(house, time.Time{}, 50)
			for _, c := range l {
				if c.To.Number == "5551234567" {
					n++
				}
			}
			return err
		})
		return n == 1
	})
	p.Hang()

	// Hushed.
	h.do("POST", "people/"+june+"/hush", map[string]any{"minutes": 60}, nil)
	p.Lift()
	p.Dial(h.key(june, theo))
	hears(t, p, "that it is hushed", words(string(rules.Hushed)))
	hears(t, p, "when to try again", words("try-at"))
	p.Hang()
	h.do("POST", "people/"+june+"/hush", map[string]any{"minutes": 0}, nil)

	// The supper bell.
	h.do("POST", "bell", map[string]any{}, nil)
	within(t, 3*time.Second, "the supper bell", func() bool { _, on := p.Bell(); return on })
	p.Lift()
	hears(t, p, "who rang", words("bell"))
	p.Hang()
	h.do("POST", "bell", map[string]any{}, nil)
	within(t, 3*time.Second, "the bell again", func() bool { _, on := p.Bell(); return on })
	within(t, 6*time.Second, "it to stop", func() bool { _, on := p.Bell(); return !on })

	// Taken out of the home: it says so and shows new numbers.
	p.Lift()
	hearsTone(t, p, "the dial tone", 350, 440)
	var d []store.Device
	_ = h.db.Do(func(tx *store.Tx) (err error) { d, err = tx.Devices(june); return err })
	h.do("DELETE", "devices/"+d[0].ID, struct{}{}, nil)
	hears(t, p, "that it was taken out", words("out"))
	hears(t, p, "that it is new", words("new"))
}

// open is a telephone without a handset. Its keypad can be plugged in and out.
type open struct {
	line.Line
	keys   *atomic.Bool
	number *atomic.Value // for help
	events chan line.Event
}

func (open) Handsfree()                  {}
func (o open) Keyless() bool             { return !o.keys.Load() }
func (o open) Events() <-chan line.Event { return o.events }

func (o open) Emergency(n string) { o.number.Store(n) }

func (o open) plug(in bool) {
	o.keys.Store(in)
	o.events <- line.Event{Kind: line.Keys}
}

type opened struct {
	line.Provider
	as open
}

func (o opened) Run(ctx context.Context, found func(line.Line)) error {
	return o.Provider.Run(ctx, func(l line.Line) {
		o.as.Line = l
		go func() {
			for e := range l.Events() {
				o.as.events <- e
			}
			close(o.as.events)
		}()
		found(o.as)
	})
}

// both finds the telephones of two providers.
type both [2]line.Provider

func (b both) Run(ctx context.Context, found func(line.Line)) error {
	first := make(chan error, 1)
	go func() { first <- b[0].Run(ctx, found) }()
	defer func() { <-first }()
	return b[1].Run(ctx, found)
}

// keyless is what the server knows about the only telephone of a person.
func (h *home) keyless(person string) (no bool) {
	h.t.Helper()
	if err := h.db.Do(func(tx *store.Tx) error {
		d, err := tx.Devices(person)
		if len(d) != 1 {
			h.t.Fatalf("%d telephones", len(d))
		}
		no = d[0].NoKeys
		return err
	}); err != nil {
		h.t.Fatal(err)
	}
	return no
}

// A microphone that nobody hangs up must not record the room after a call that nobody answered.
func TestNoMessageWithoutAHandset(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	june, theo := h.child("June"), h.child("Theo")
	h.do("PATCH", "people/"+theo, map[string]any{"takesMessages": true}, nil)
	a := simline.New("hat")
	hat := open{keys: new(atomic.Bool), number: new(atomic.Value), events: make(chan line.Event, 256)}
	h.lines(opened{simline.Phones{a}, hat})
	h.said = "paired-button"
	h.adopt(a, june)
	a.Lift()
	a.Dial(h.key(june, theo))
	hears(t, a, "why nobody answers", words(protocol.WhyOffline))
	// Nobody can call 911 on it. The server has to know, so that the Helm says so.
	if !h.keyless(june) {
		t.Error("the server doesn't know that it has no keys")
	}
	// Then somebody plugs a keypad in, and pulls it out again. No call or connection has to end for that.
	hat.plug(true)
	within(t, 3*time.Second, "the server to know about the keypad", func() bool { return !h.keyless(june) })
	if all := h.now.Telephones(); len(all) != 1 || !all[0].Keys {
		t.Errorf("the box doesn't know about the keypad: %+v", all)
	}
	hat.plug(false)
	within(t, 3*time.Second, "the server to know that the keypad is gone", func() bool { return h.keyless(june) })
	time.Sleep(3 * time.Second)
	if bytes.Contains(a.Heard(time.Minute), words("leave")[:3000]) {
		t.Error("it asks for a message")
	}
}

func TestAMessageOnAnOldPhone(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	june, theo := h.child("June"), h.child("Theo")
	h.do("PATCH", "people/"+theo, map[string]any{"takesMessages": true}, nil)
	a, b := simline.New("kitchen"), simline.New("hall")
	h.plug(a, b)
	h.adopt(a, june)
	h.adopt(b, theo)
	b.Lift() // busy with nothing: he hears a knock, and then he goes away
	b.Hang()
	b.Unplug()
	time.Sleep(100 * time.Millisecond)

	a.Lift()
	a.Dial(h.key(june, theo))
	hears(t, a, "that his phone is off", words(protocol.WhyOffline))
	hears(t, a, "that she can leave a message", words("leave"))
	hearsTone(t, a, "the beep", 1000)
	a.Say(low)
	time.Sleep(2500 * time.Millisecond)
	a.Hang()
	within(t, 5*time.Second, "the message", func() bool {
		var m []store.Message
		_ = h.db.Do(func(tx *store.Tx) (err error) { m, err = tx.Messages(theo); return err })
		return len(m) == 1 && m[0].Seconds >= 2
	})

	b.Plug()
	within(t, 5*time.Second, "him to come back", func() bool { return strings.Count(h.log.String(), "connected to the server") >= 3 })
	time.Sleep(200 * time.Millisecond)
	b.Lift()
	b.Dial("*") // as a keypad does that has no handset. It must not get in the way of the new message
	hears(t, b, "that there is one", words("message"))
	hearsTone(t, b, "what she said", 600)
	hearsTone(t, b, "the dial tone", 350, 440)
	b.Hang()
	b.Forget()
	time.Sleep(200 * time.Millisecond)
	b.Lift()
	hearsTone(t, b, "the dial tone at once", 350, 440)
	if bytes.Contains(b.Heard(time.Minute), words("message")[:3000]) {
		t.Error("it played a message he has heard")
	}
	b.Dial("*")
	hearsTone(t, b, "it again with star", 600)
}

// The handset went down while the server was away: the call it still holds for this telephone must end.
// The battery is empty in the middle of a message. What was said until then still arrives.
func TestAMessageFromAPhoneThatIsGone(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	june, theo := h.child("June"), h.child("Theo")
	h.do("PATCH", "people/"+theo, map[string]any{"takesMessages": true}, nil)
	a := simline.New("tin")
	h.plug(a)
	h.adopt(a, june)
	a.Lift()
	a.Dial(h.key(june, theo))
	hearsTone(t, a, "the beep", 1000)
	a.Say(low)
	time.Sleep(2500 * time.Millisecond)
	_ = a.Close()
	within(t, 5*time.Second, "the message", func() bool {
		var m []store.Message
		_ = h.db.Do(func(tx *store.Tx) (err error) { m, err = tx.Messages(theo); return err })
		return len(m) == 1 && m[0].Seconds >= 2
	})
}

// anybody is a telephone from the internet that belongs to nobody yet.
type anybody struct{ line.Line }

func (anybody) Key() (string, bool) { return "line:whatever", false }
func (anybody) Name() string        { return "" }
func (anybody) From() string        { return "203.0.113.7" }

// Strangers can lift and hang up all day while the server turns them away. That must not fill the log.
func TestStrangersCannotFillTheLog(t *testing.T) {
	for want, l := range map[bool]line.Line{false: anybody{simline.New("tin")}, true: simline.New("kitchen")} {
		log := &logbook{}
		d := desk{b: &Bridge{}, line: l, phase: pairing, log: slog.New(slog.NewTextHandler(log, nil))}
		d.pairedWith(t.Context(), paired{err: errors.New("too many phones are waiting")})
		if got := log.String(); (got != "") != want {
			t.Errorf("the log says %q", got)
		}
		_ = l.Close()
	}
}

func TestACallThatIsOverHereEnds(t *testing.T) {
	out := make(chan protocol.Up, 9)
	d := &desk{link: &link{out: out}}
	for _, m := range []protocol.Down{{Type: protocol.Join, Call: "c"}, {Type: protocol.Join, Call: "c", Ref: "r"}, {Type: protocol.Calling, Call: "c", State: "ringing"}, {Type: protocol.Calling, Call: "c", Ref: "r"}} {
		d.server(m)
		if len(out) != 1 {
			t.Fatalf("%s: it said %d things", m.Type, len(out))
		}
		if u := <-out; u.Type != protocol.HangUp || u.Call != "c" {
			t.Errorf("%s: it said %+v", m.Type, u)
		}
	}
}

// cable is a network between the home and its server that can be pulled out.
type cable struct {
	net.Listener
	to    string
	mu    sync.Mutex
	conns []net.Conn
}

func (c *cable) run() {
	for {
		a, err := c.Accept()
		if err != nil {
			return
		}
		b, err := net.Dial("tcp", c.to)
		if err != nil {
			a.Close()
			continue
		}
		c.mu.Lock()
		c.conns = append(c.conns, a, b)
		c.mu.Unlock()
		go func() { io.Copy(a, b); a.Close() }() //nolint:errcheck // it is cut
		go func() { io.Copy(b, a); b.Close() }() //nolint:errcheck
	}
}

func (c *cable) pull() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, x := range c.conns {
		x.Close()
	}
	c.conns = nil
}

// Somebody who waits for help doesn't have to dial again after a short break, and nobody stops ringing because of it.
func TestHelpGoesOnAfterABreak(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	june, mom := h.child("June"), h.people()["Mom"].ID
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	wire := &cable{Listener: l, to: strings.TrimPrefix(h.url, "http://")}
	defer wire.Close()
	go wire.run()
	direct := h.url
	h.url = "http://" + l.Addr().String()
	a, b := simline.New("kitchen"), simline.New("hall")
	h.plug(a, b)
	h.url = direct
	h.adopt(a, june)
	h.adopt(b, mom)
	rings := func() bool { c, on := b.Bell(); return on && c.Name == "June" }

	a.Say(high)
	b.Say(low)
	a.Lift()
	hearsTone(t, a, "the dial tone", 350, 440)
	a.Dial("0")
	hearsTone(t, a, "it ringing", 440, 480)
	within(t, 5*time.Second, "the bell", rings)
	wire.pull()
	within(t, 5*time.Second, "the bell to stop", func() bool { return !rings() })
	a.Forget()
	within(t, 10*time.Second, "the bell again", rings)
	hearsTone(t, a, "it ringing again", 440, 480)
	time.Sleep(2 * time.Second)
	if !rings() {
		t.Error("the bell stopped, and June still waits")
	}
	b.Lift()
	hearsTone(t, a, "Mom", 600)
	hearsTone(t, b, "June", 1000)
	b.Hang()
	hears(t, a, "the end", bye)
	a.Hang()

	// Whoever hangs up during the break is not called back to the telephone.
	a.Lift()
	hearsTone(t, a, "the dial tone", 350, 440)
	a.Dial("0")
	within(t, 10*time.Second, "the bell", rings)
	wire.pull()
	a.Hang()
	within(t, 5*time.Second, "the bell to stop", func() bool { return !rings() })
	time.Sleep(4 * time.Second)
	if rings() {
		t.Error("the bell rings for somebody who has hung up")
	}
}
