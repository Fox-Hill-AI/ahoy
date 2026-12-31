package twine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/server"
	"github.com/Fox-Hill-AI/ahoy/line"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

const secret = "k7w2m9qzx4c1v8b5n3a6s0d2f4g6h8j1"

// workshop is an exchange with nobody behind it but the test.
type workshop struct {
	t     *testing.T
	x     *Exchange
	url   string
	from  atomic.Value
	known sync.Map
	lines chan line.Line
}

func newWorkshop(t *testing.T) *workshop {
	t.Helper()
	w := &workshop{t: t, lines: make(chan line.Line, 100)}
	w.from.Store("192.168.1.30")
	w.x = New(Config{Known: func(k string) bool { _, ok := w.known.Load(k); return ok }, Good: server.GoodKey,
		From: func(*http.Request) string { return w.from.Load().(string) }, At: "https://ahoy.example.org", Near: func() string { return "192.168.1.20:443" }})
	ctx, stop := context.WithCancel(context.Background())
	ran := make(chan struct{})
	go func() { _ = w.x.Run(ctx, func(l line.Line) { w.lines <- l }); close(ran) }()
	web := httptest.NewServer(w.x)
	w.url = web.URL
	t.Cleanup(func() { stop(); <-ran; web.CloseClientConnections(); web.Close() })
	return w
}

// maker is a phone that somebody made.
type maker struct {
	t     *testing.T
	c     *websocket.Conn
	mu    sync.Mutex
	news  []protocol.LineDown
	sound []byte
	n     int
	ended chan struct{}
}

func (w *workshop) tie(m protocol.LineUp) *maker {
	w.t.Helper()
	p := &maker{t: w.t, ended: make(chan struct{})}
	ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(w.url, "http"), nil)
	if err != nil {
		w.t.Fatal(err)
	}
	p.c = c
	w.t.Cleanup(func() { _ = c.CloseNow() })
	m.Type = protocol.LineHello
	p.say(m)
	go p.listen()
	return p
}

func (p *maker) listen() {
	defer close(p.ended)
	for {
		kind, b, err := p.c.Read(context.Background())
		if err != nil {
			return
		}
		p.mu.Lock()
		if kind == websocket.MessageBinary {
			p.sound = append(p.sound, b...)
			p.n++
		} else {
			var m protocol.LineDown
			_ = json.Unmarshal(b, &m)
			p.news = append(p.news, m)
		}
		p.mu.Unlock()
	}
}

func (p *maker) say(m protocol.LineUp) {
	p.t.Helper()
	b, _ := json.Marshal(m)
	if err := p.c.Write(context.Background(), websocket.MessageText, b); err != nil {
		p.t.Fatal(err)
	}
}

func (p *maker) talk(b []byte) { _ = p.c.Write(context.Background(), websocket.MessageBinary, b) }

func (p *maker) gets(what string) (m protocol.LineDown) {
	p.t.Helper()
	within(p.t, "the phone to get "+what, func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		for i, x := range p.news {
			if x.Type == what {
				m, p.news = x, p.news[i+1:]
				return true
			}
		}
		return false
	})
	return m
}

func (p *maker) heard() (frames int, sound []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.n, bytes.Clone(p.sound)
}

func within(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("waited in vain for %s", what)
}

func (w *workshop) line() line.Line {
	w.t.Helper()
	select {
	case l := <-w.lines:
		return l
	case <-time.After(5 * time.Second):
		w.t.Fatal("no new line")
		return nil
	}
}

// next is what the line says next. A string that ended is only worth a word where the test asks for it: whether the line
// notices before the phone is back depends on who is faster.
func next(l line.Line, wait time.Duration, strings bool) (e line.Event, more, said bool) {
	end := time.After(wait)
	for {
		select {
		case e, more = <-l.Events():
			if strings || !more || e.Kind != line.Away && e.Kind != line.Ready {
				return e, more, true
			}
		case <-end:
			return line.Event{}, true, false
		}
	}
}

func does(t *testing.T, l line.Line, want line.Kind) line.Event {
	t.Helper()
	e, more, said := next(l, 5*time.Second, want == line.Away || want == line.Ready)
	switch {
	case !said:
		t.Fatalf("the line never says %s", want)
	case !more || e.Kind != want:
		t.Fatalf("the line says %+v, not %s", e, want)
	}
	return e
}

func nothing(t *testing.T, l line.Line) {
	t.Helper()
	if e, more, said := next(l, 100*time.Millisecond, false); said {
		t.Fatalf("the line says %+v %v", e, more)
	}
}

func ends(t *testing.T, l line.Line, otherwise string) {
	t.Helper()
	if e, more, said := next(l, 5*time.Second, false); !said || more {
		t.Fatalf("%s: %+v", otherwise, e)
	}
}

func TestWhatAHandDoes(t *testing.T) {
	w := newWorkshop(t)
	p := w.tie(protocol.LineUp{Secret: secret, Name: "  Tin\ncan ", Keys: true})
	l := w.line()
	if m := p.gets(protocol.LineIs); m.State != protocol.LineNew || m.At != "https://ahoy.example.org" || m.Near != "" {
		t.Errorf("a new phone hears %+v", m)
	}
	k := l.(line.Keyed)
	if key, known := k.Key(); key != protocol.LineSecret+secret || known || k.Name() != "Tin can" || k.From() != "192.168.1.30" || strings.Contains(l.ID(), secret[:4]) {
		t.Errorf("the line is %s %v %q %s", l.ID(), known, k.Name(), k.From())
	}
	if _, open := l.(line.Handsfree); open {
		t.Error("a handset isn't a speaker")
	}
	if l.(line.Keyless).Keyless() {
		t.Error("it has said that it has keys")
	}
	p.say(protocol.LineUp{Type: protocol.LineKey, Key: "5"}) // with the handset down
	p.say(protocol.LineUp{Type: protocol.LineLift})
	does(t, l, line.Lift)
	for _, k := range []string{"1", "*", "x", "12", "", "#"} {
		p.say(protocol.LineUp{Type: protocol.LineKey, Key: k})
	}
	for _, want := range "1*#" {
		if e := does(t, l, line.Digit); e.Digit != byte(want) {
			t.Errorf("the key was %c, not %c", e.Digit, want)
		}
	}
	p.say(protocol.LineUp{Type: "dance"}) // from a newer phone
	p.say(protocol.LineUp{Type: protocol.LineHang})
	does(t, l, line.Hang)

	w.x.Tell(l.ID(), protocol.LineReady)
	if m := p.gets(protocol.LineIs); m.State != protocol.LineReady {
		t.Errorf("a phone that was added hears %+v", m)
	}
}

func TestTheBell(t *testing.T) {
	w := newWorkshop(t)
	w.known.Store(protocol.LineSecret+secret, true)
	p := w.tie(protocol.LineUp{Secret: secret, Kind: protocol.KindSpeaker})
	l := w.line()
	if m := p.gets(protocol.LineIs); m.State != protocol.LineWait || m.Near == "" {
		t.Errorf("a phone that belongs to somebody hears %+v", m)
	}
	if _, open := l.(line.Handsfree); !open {
		t.Error("a speaker is no handset")
	}
	if !l.(line.Keyless).Keyless() { // or the Helm would say that it can call 911
		t.Error("it hasn't said that it has keys")
	}
	l.Ring(line.Caller{Name: "Mia", Number: "2", Pattern: 3})
	if m := p.gets(protocol.LineRing); m.Name != "Mia" || m.Number != "2" || m.Pattern != 3 {
		t.Errorf("it rings for %+v", m)
	}
	does(t, l, line.Ringing)
	l.StopRing()
	p.gets(protocol.LineQuiet)
	l.Ring(line.Caller{Name: "Mia"})
	does(t, l, line.Ringing)
	p.say(protocol.LineUp{Type: protocol.LineLift})
	does(t, l, line.Answer)
	p.gets(protocol.LineQuiet)
	l.Ring(line.Caller{Name: "Leo"})
	if e := does(t, l, line.RingFailed); e.Why != "busy" {
		t.Errorf("it can't ring because of %q", e.Why)
	}
	l.(interface{ Release() }).Release() // nobody is there any more
	does(t, l, line.Hang)
	p.gets(protocol.LineHang)
	l.Ring(line.Caller{Name: "Leo"}) // without a handset it is down now, though it says nothing
	p.gets(protocol.LineRing)
	does(t, l, line.Ringing)
	p.say(protocol.LineUp{Type: protocol.LineLift})
	does(t, l, line.Answer)
	l.(interface{ Release() }).Release()
	does(t, l, line.Hang)
	p.say(protocol.LineUp{Type: protocol.LineLift})
	does(t, l, line.Lift)

	_ = p.c.CloseNow() // it misses that we hang up
	within(t, "the string to end", func() bool { return l.(open).away() })
	l.(interface{ Release() }).Release()
	does(t, l, line.Hang)
	p = w.tie(protocol.LineUp{Secret: secret, Kind: protocol.KindSpeaker, Up: true})
	p.gets(protocol.LineHang)
	nothing(t, l)
}

// The string of a speaker is dead, and nobody has noticed yet. Ahoy hangs up, and a friend calls. The phone comes back and
// still believes that it is up, but there may be nobody in the room.
func TestASpeakerDoesNotAnswerByItself(t *testing.T) {
	w := newWorkshop(t)
	hello := protocol.LineUp{Type: protocol.LineHello, Secret: secret, Kind: protocol.KindSpeaker, Up: true}
	c, _, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(w.url, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	b, _ := json.Marshal(hello)
	if err := c.Write(t.Context(), websocket.MessageText, b); err != nil { // and it never reads
		t.Fatal(err)
	}
	l := w.line()
	does(t, l, line.Lift)
	l.(interface{ Release() }).Release()
	does(t, l, line.Hang)
	l.Ring(line.Caller{Name: "Mia"})
	p := w.tie(hello)
	p.gets(protocol.LineHang)
	p.gets(protocol.LineRing)
	does(t, l, line.Ringing)
	nothing(t, l)
	within(t, "it to know that the phone is down", func() bool {
		q := l.(open).phone
		q.mu.Lock()
		defer q.mu.Unlock()
		return !q.let
	})
	_ = p.c.CloseNow() // now somebody presses the button while it's away
	p = w.tie(hello)
	does(t, l, line.Answer)
	p.gets(protocol.LineQuiet)
}

func TestAHandsetThatLiesNextToThePhone(t *testing.T) {
	w := newWorkshop(t)
	p := w.tie(protocol.LineUp{Secret: secret, Up: true})
	l := w.line()
	does(t, l, line.Lift)
	l.(interface{ Release() }).Release()
	does(t, l, line.Hang)
	l.Ring(line.Caller{Name: "Leo"})
	if e := does(t, l, line.RingFailed); e.Why != "busy" {
		t.Errorf("it can't ring because of %q", e.Why)
	}
	p.say(protocol.LineUp{Type: protocol.LineHang})
	within(t, "the phone to ring", func() bool {
		l.Ring(line.Caller{Name: "Leo"})
		return (<-l.Events()).Kind == line.Ringing
	})
}

func TestSoundBothWays(t *testing.T) {
	for _, format := range []string{"", protocol.SoundUlaw, protocol.SoundPCM} {
		t.Run(format, func(t *testing.T) {
			w := newWorkshop(t)
			p := w.tie(protocol.LineUp{Secret: secret, Sound: format, Up: true}) // it was off the hook already
			l := w.line()
			does(t, l, line.Lift)
			tone := media.Tone(400, .3, 600)
			l.Play(tone)
			if q := l.Queued(); q != 400*time.Millisecond {
				t.Errorf("%v wait", q)
			}
			within(t, "all of the sound", func() bool { n, _ := p.heard(); return n == 20 })
			_, got := p.heard()
			if format == protocol.SoundPCM {
				got = toUlaw(got)
			}
			if !bytes.Equal(got, tone) {
				t.Error("it isn't the same sound")
			}
			go func() {
				up := tone
				if format == protocol.SoundPCM {
					up = toPCM(tone)
				}
				for i := 0; i < len(up); i += len(up) / 20 {
					p.talk(up[i : i+len(up)/20])
					time.Sleep(20 * time.Millisecond)
				}
			}()
			var said []byte
			for range 18 { // the last frames wait for more
				select {
				case f := <-l.Audio():
					said = append(said, f...)
				case <-time.After(time.Second):
					t.Fatalf("only %d bytes of the voice", len(said))
				}
			}
			if !bytes.Equal(said, tone[:len(said)]) {
				t.Error("the voice isn't the same")
			}
			p.say(protocol.LineUp{Type: protocol.LineHang})
			does(t, l, line.Hang)
			p.talk(tone)
			select {
			case <-l.Audio():
				t.Error("it listens while the handset is down")
			case <-time.After(150 * time.Millisecond):
			}
		})
	}
}

func TestABadMomentOnTheWifi(t *testing.T) {
	w := newWorkshop(t)
	w.known.Store(protocol.LineSecret+secret, true)
	hello := protocol.LineUp{Secret: secret}
	p := w.tie(hello)
	l := w.line()
	p.say(protocol.LineUp{Type: protocol.LineLift})
	does(t, l, line.Lift)
	_ = p.c.CloseNow()
	hello.Up = true
	p = w.tie(hello)
	p.gets(protocol.LineIs)
	nothing(t, l) // and nobody noticed
	l.Play(media.Tone(100, .3, 600))
	within(t, "sound on the new string", func() bool { n, _ := p.heard(); return n == 5 })

	old := p // the same phone again, though the old string hasn't ended
	p = w.tie(hello)
	select {
	case <-old.ended:
	case <-time.After(5 * time.Second):
		t.Error("two strings for one phone")
	}
	nothing(t, l)
	_ = p.c.CloseNow()
	hello.Up = false // somebody hung up while it was away
	p = w.tie(hello)
	does(t, l, line.Hang)

	_ = p.c.CloseNow()
	l.Ring(line.Caller{Name: "Mia"})
	nothing(t, l)
	p = w.tie(hello)
	p.gets(protocol.LineRing)
	does(t, l, line.Ringing)
	_ = p.c.CloseNow()
	within(t, "the string to end", l.(*phone).away)
	l.StopRing() // Mia gave up while it was away
	w.tie(hello).gets(protocol.LineQuiet)

	hello.Kind = protocol.KindSpeaker // it was rebuilt
	w.tie(hello)
	if _, open := w.line().(line.Handsfree); !open {
		t.Error("it's still a handset")
	}
	ends(t, l, "the old line goes on")
}

// A call that costs money must not start for a phone that isn't there, so the operator wants to know at once.
func TestTheOperatorHearsThatAPhoneIsAway(t *testing.T) {
	w := newWorkshop(t)
	w.known.Store(protocol.LineSecret+secret, true)
	p := w.tie(protocol.LineUp{Secret: secret})
	l := w.line()
	p.say(protocol.LineUp{Type: protocol.LineLift})
	does(t, l, line.Lift)
	_ = p.c.CloseNow()
	does(t, l, line.Away)
	w.tie(protocol.LineUp{Secret: secret}) // and somebody has put it down
	does(t, l, line.Ready)
	does(t, l, line.Hang)
}

func TestAPhoneThatIsGone(t *testing.T) {
	w := newWorkshop(t)
	w.x.back = 50 * time.Millisecond
	w.known.Store(protocol.LineSecret+secret, true)
	p := w.tie(protocol.LineUp{Secret: secret})
	l := w.line()
	_ = p.c.CloseNow()
	ends(t, l, "the line goes on")
	w.tie(protocol.LineUp{Secret: secret})
	if again := w.line(); again.ID() != l.ID() || again == l {
		t.Error("it isn't found again")
	}
}

// A phone is added while it's switched off. Whoever calls it soon hears that it isn't there.
func TestAPhoneThatIsAddedWhileItIsAway(t *testing.T) {
	w := newWorkshop(t)
	w.x.back = 50 * time.Millisecond
	p := w.tie(protocol.LineUp{Secret: secret})
	l := w.line()
	p.gets(protocol.LineIs)
	_ = p.c.CloseNow()
	within(t, "the string to end", l.(*phone).away)
	w.x.Tell(l.ID(), protocol.LineReady)
	ends(t, l, "it counts as being here")
}

// Somebody writes down the six numbers and carries the phone to another room. They must still be good.
func TestANewPhoneThatIsCarriedAround(t *testing.T) {
	w := newWorkshop(t)
	w.x.back = 10 * time.Millisecond
	tie := func(i int) *maker {
		p := w.tie(protocol.LineUp{Secret: fmt.Sprintf("%s%04d", secret, i)})
		p.gets(protocol.LineIs)
		return p
	}
	p := tie(0)
	first := w.line()
	_ = p.c.CloseNow()
	time.Sleep(100 * time.Millisecond)
	p = tie(0)
	nothing(t, first)
	for i := 1; i < maxNewHome; i++ {
		tie(i)
	}
	_ = p.c.CloseNow()
	within(t, "the string to end", first.(*phone).away)
	tie(maxNewHome) // somebody else needs the place
	ends(t, first, "a phone that isn't there keeps its place")
	w.tie(protocol.LineUp{Secret: secret}).gets(protocol.LineError)
}

func TestTwoStringsAtOnce(t *testing.T) {
	w := newWorkshop(t)
	w.known.Store(protocol.LineSecret+secret, true)
	go func() {
		for range w.lines { //nolint:revive // nobody speaks for them
		}
	}()
	var all []*maker
	for i := range 60 {
		all = append(all, w.tie(protocol.LineUp{Secret: secret, Keys: i%2 == 0}))
	}
	within(t, "all but one to be closed", func() bool {
		open := 0
		for _, p := range all {
			select {
			case <-p.ended:
			default:
				open++
			}
		}
		return open <= 1
	})
}

// One place gets free, and many want it at the same moment.
func TestOnePlaceForMany(t *testing.T) {
	for round := range 10 {
		w := newWorkshop(t)
		w.from.Store("203.0.113.7")
		key := func(i int) protocol.LineUp { return protocol.LineUp{Secret: fmt.Sprintf("%s%04d", secret, i)} }
		var first *maker
		for i := range maxNew {
			p := w.tie(key(i))
			p.gets(protocol.LineIs)
			if i == 0 {
				first = p
			}
		}
		l := w.line()
		_ = first.c.CloseNow()
		within(t, "the string to end", l.(*phone).away)
		var all sync.WaitGroup
		for i := range 2 * maxNew {
			all.Go(func() { w.tie(key(100*(round+1) + i)) })
		}
		all.Wait()
		time.Sleep(50 * time.Millisecond)
		w.x.mu.Lock()
		n := len(w.x.phones)
		w.x.mu.Unlock()
		if n > maxNew {
			t.Fatalf("%d new phones from one address", n)
		}
	}
}

func TestWhoIsTurnedAway(t *testing.T) {
	w := newWorkshop(t)
	for _, m := range []protocol.LineUp{{}, {Secret: "tooshort"}, {Secret: strings.Repeat("ab", 16)}, {Secret: secret, Kind: "banana"}, {Secret: secret, Sound: "mp3"}} {
		p := w.tie(m)
		if p.gets(protocol.LineError).Say == "" {
			t.Errorf("%+v isn't told why", m)
		}
		<-p.ended
	}
	key := func(i int) string { return fmt.Sprintf("%s%04d", secret, i) }
	enough := func(from string, first, most int) {
		t.Helper()
		w.from.Store(from)
		for i := range most {
			w.tie(protocol.LineUp{Secret: key(first + i)}).gets(protocol.LineIs)
		}
		w.tie(protocol.LineUp{Secret: key(first + most)}).gets(protocol.LineError)
	}
	enough("203.0.113.7", 0, maxNew)
	w.known.Store(protocol.LineSecret+key(50), true)
	w.tie(protocol.LineUp{Secret: key(50)}).gets(protocol.LineIs) // a phone of the family doesn't suffer from that
	w.tie(protocol.LineUp{Secret: key(0)}).gets(protocol.LineIs)  // and who is here already may come back
	enough("192.168.1.31", 100, maxNewHome)
	for i := range maxNewAll/maxNew - 1 {
		w.from.Store(fmt.Sprintf("198.51.100.%d", i))
		for j := range maxNew {
			w.tie(protocol.LineUp{Secret: key(1000 + 10*i + j)}).gets(protocol.LineIs)
		}
	}
	w.from.Store("198.51.100.200")
	w.tie(protocol.LineUp{Secret: key(5000)}).gets(protocol.LineError)
	w.from.Store("192.168.1.32") // at home there's still room
	w.tie(protocol.LineUp{Secret: key(5001)}).gets(protocol.LineIs)
}

func TestTooOften(t *testing.T) {
	w := newWorkshop(t)
	left := 2 * knock
	w.x.cfg.Spend = func(_ string, n float64) bool { left -= int(n); return left >= 0 }
	w.tie(protocol.LineUp{Secret: secret}).gets(protocol.LineIs)
	w.tie(protocol.LineUp{Secret: secret}).gets(protocol.LineIs)
	w.tie(protocol.LineUp{Secret: secret}).gets(protocol.LineError)
	w.known.Store(protocol.LineSecret+secret, true) // that never happens to a phone of the family
	w.tie(protocol.LineUp{Secret: secret}).gets(protocol.LineIs)
}

func TestWhoAsks(t *testing.T) {
	w := newWorkshop(t)
	for origin, ok := range map[string]bool{"": true, w.url: true, "file://": true, "null": false, "https://example.org": false} {
		h := http.Header{}
		if origin != "" {
			h.Set("Origin", origin)
		}
		c, _, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(w.url, "http"), &websocket.DialOptions{HTTPHeader: h})
		if (err == nil) != ok {
			t.Errorf("a page from %q: %v", origin, err)
		}
		if c != nil {
			_ = c.CloseNow()
		}
	}
}

func TestTooMuch(t *testing.T) {
	w := newWorkshop(t)
	p := w.tie(protocol.LineUp{Secret: secret, Up: true})
	w.line()
	go func() {
		for range 1000 {
			p.talk(make([]byte, 4000))
		}
	}()
	select {
	case <-p.ended:
	case <-time.After(10 * time.Second):
		t.Error("it may say as much as it likes")
	}
}

// A phone that takes nothing for a while must not get old sound afterwards, but a sentence goes on where it was.
func TestAStringThatIsStuck(t *testing.T) {
	w := newWorkshop(t)
	ctx := context.Background()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(w.url, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	b, _ := json.Marshal(protocol.LineUp{Type: protocol.LineHello, Secret: secret, Up: true})
	if err := c.Write(ctx, websocket.MessageText, b); err != nil {
		t.Fatal(err)
	}
	l := w.line()
	does(t, l, line.Lift)
	frame := func(i int) []byte { return bytes.Repeat([]byte{byte(i)}, line.FrameBytes) }
	for i := range 100 { // two seconds of a call, and it doesn't read
		l.Talk(frame(i))
		time.Sleep(20 * time.Millisecond)
	}
	var got []int
	read := make(chan struct{})
	go func() {
		defer close(read)
		for len(got) == 0 || got[len(got)-1] != 200 {
			kind, b, err := c.Read(ctx)
			if err != nil {
				return
			}
			if kind == websocket.MessageBinary {
				got = append(got, int(b[0]))
			}
		}
	}()
	time.Sleep(300 * time.Millisecond)
	l.Talk(frame(200))
	select {
	case <-read:
	case <-time.After(5 * time.Second):
		t.Fatal("the sound never goes on")
	}
	if n := len(got) - 1; n > onItsWay || n < onItsWay/2 {
		t.Errorf("%d old frames came", n)
	}
	l.Play(bytes.Repeat(frame(7), 50))
	time.Sleep(100 * time.Millisecond)
	if q := l.Queued(); q < 600*time.Millisecond {
		t.Errorf("only %v of a sentence is left", q)
	}
}

// Grandma's phone is on another continent. All of her call arrives, only later.
func TestFarAway(t *testing.T) {
	w := newWorkshop(t)
	const oneWay = 150 * time.Millisecond
	w.url = "http://" + far(t, strings.TrimPrefix(w.url, "http://"), oneWay)
	p := w.tie(protocol.LineUp{Secret: secret, Up: true})
	l := w.line()
	does(t, l, line.Lift)
	time.Sleep(3 * oneWay)
	const frames = 150
	begin := time.Now()
	for i := range frames {
		time.Sleep(time.Until(begin.Add(time.Duration(i) * tick)))
		l.Talk(bytes.Repeat([]byte{byte(i)}, line.FrameBytes))
	}
	time.Sleep(3 * oneWay)
	if n, _ := p.heard(); n < frames-2 {
		t.Errorf("only %d of %d frames came", n, frames)
	}
}

// far is a way that takes its time, in both directions.
func far(t *testing.T, to string, oneWay time.Duration) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	carry := func(from, to net.Conn) {
		type piece struct {
			b  []byte
			at time.Time
		}
		way := make(chan piece, 10_000)
		go func() {
			defer to.Close()
			for x := range way {
				time.Sleep(time.Until(x.at))
				_, _ = to.Write(x.b)
			}
		}()
		defer close(way)
		for {
			b := make([]byte, 4096)
			n, err := from.Read(b)
			if err != nil {
				return
			}
			way <- piece{b[:n], time.Now().Add(oneWay)}
		}
	}
	go func() {
		for {
			a, err := ln.Accept()
			if err != nil {
				return
			}
			b, err := net.Dial("tcp", to)
			if err != nil {
				_ = a.Close()
				return
			}
			go carry(a, b)
			go carry(b, a)
		}
	}()
	return ln.Addr().String()
}

func TestSteady(t *testing.T) {
	var s steady
	frame := func(i int) []byte { return bytes.Repeat([]byte{byte(i)}, line.FrameBytes) }
	s.put(frame(1))
	s.put(frame(2)[:100]) // a phone may send pieces of any length
	if s.next() != nil {
		t.Error("it begins with too little")
	}
	s.put(frame(2)[100:])
	s.put(frame(3))
	for i := 1; i <= 3; i++ {
		if f := s.next(); f == nil || f[0] != byte(i) || len(f) != line.FrameBytes {
			t.Fatalf("frame %d is %v", i, f)
		}
	}
	if s.next() != nil {
		t.Error("sound from nowhere")
	}
	for i := range 60 { // everything at once, after a hole
		s.put(frame(i))
	}
	if f := s.next(); f[0] < 50 {
		t.Errorf("it plays frame %d, which is old", f[0])
	}
	s.clear()
	for i := range 6 { // six frames wait, and it would do with fewer
		s.put(frame(i))
	}
	for range 5 * watch {
		s.next()
		s.put(frame(9))
	}
	if n := len(s.b) / line.FrameBytes; n > 3 {
		t.Errorf("%d frames still wait", n)
	}
}
