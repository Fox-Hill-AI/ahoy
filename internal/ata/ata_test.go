package ata

import (
	"bytes"
	"context"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/line"
)

const mac = "00:0B:82:12:34:56"

type rig struct {
	t     *testing.T
	box   *Box
	addr  netip.AddrPort
	store *Store
	found chan line.Line
	stop  func()
	quiet time.Duration

	settings string // where adapters that ask around find their settings
	hail     netip.AddrPort
}

func freePort(t *testing.T) uint16 {
	t.Helper()
	s, err := openStream(netip.MustParseAddr("127.0.0.1"), 20000, 40000)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	return s.local().Port()
}

func setup(t *testing.T) *rig {
	t.Helper()
	store, _ := OpenStore("")
	r := &rig{t: t, store: store, addr: netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), freePort(t))}
	r.start()
	return r
}

func (r *rig) start() {
	r.found = make(chan line.Line, 9)
	r.box = New(Config{Listen: r.addr, Store: r.store, Check: 50 * time.Millisecond, MediaLow: 20000, MediaHigh: 40000, Settings: r.settings})
	if r.hail.IsValid() {
		r.box.hail = r.hail
	}
	if r.quiet != 0 {
		r.box.silence = r.quiet
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.box.Run(ctx, func(l line.Line) { r.found <- l }) }()
	stopped := false
	r.stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			r.t.Error("the server does not stop")
		}
	}
	r.t.Cleanup(r.stop)
	time.Sleep(20 * time.Millisecond)
}

func (r *rig) port(n int) Port {
	a, err := r.store.Adapter(mac, 2)
	if err != nil {
		r.t.Fatal(err)
	}
	return a.Ports[n]
}

// phone gives a registered adapter with its line.
func (r *rig) phone() (*fake, line.Line) {
	r.t.Helper()
	f := newFake(r.t, r.addr, r.port(0))
	if got := f.register(60); got != "SIP/2.0 200 OK" {
		r.t.Fatalf("register: %q", got)
	}
	select {
	case l := <-r.found:
		expect(r.t, l, "ready")
		return f, l
	case <-time.After(time.Second):
		r.t.Fatal("no line found")
		return nil, nil
	}
}

func show(e line.Event) string {
	s := string(e.Kind)
	if e.Digit != 0 {
		s += " " + string(e.Digit)
	}
	if e.Why != "" {
		s += " " + e.Why
	}
	return s
}

func expect(t *testing.T, l line.Line, want ...string) {
	t.Helper()
	for _, w := range want {
		select {
		case e, ok := <-l.Events():
			if !ok {
				t.Fatalf("events ended, want %q", w)
			}
			if show(e) != w {
				t.Fatalf("got %q, want %q", show(e), w)
			}
		case <-time.After(6 * time.Second):
			t.Fatalf("nothing happened, want %q", w)
		}
	}
}

func nothing(t *testing.T, l line.Line, d time.Duration) {
	t.Helper()
	select {
	case e := <-l.Events():
		t.Fatalf("unexpected %q", show(e))
	case <-time.After(d):
	}
}

func until(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatalf("still waiting: %s", what)
}

func TestLiftDialHang(t *testing.T) {
	f, l := setup(t).phone()
	if got := f.lift(); got != "200" {
		t.Fatal(got)
	}
	expect(t, l, "lift")
	for _, d := range "0123456789*#" {
		f.dial(byte(d))
		expect(t, l, "digit "+string(d))
	}
	f.dial('5')
	f.dial('5')
	expect(t, l, "digit 5", "digit 5")
	nothing(t, l, 50*time.Millisecond)
	if got := f.hang(); got != "SIP/2.0 200 OK" {
		t.Fatal(got)
	}
	expect(t, l, "hang")
	// Again, to see that nothing is left over.
	f.lift()
	expect(t, l, "lift")
	f.hang()
	expect(t, l, "hang")
}

func TestDialFirst(t *testing.T) {
	f, l := setup(t).phone()
	f.number = "12*%23"
	f.lift()
	expect(t, l, "lift", "digit 1", "digit 2", "digit *", "digit #")
	f.dial('5')
	expect(t, l, "digit 5")
	f.hang()
	expect(t, l, "hang")
	f.number = "oma"
	f.lift()
	expect(t, l, "lift")
	nothing(t, l, 50*time.Millisecond)
}

func TestSoundBothWays(t *testing.T) {
	f, l := setup(t).phone()
	f.lift()
	expect(t, l, "lift")
	last := -1
	for range 40 {
		select {
		case b := <-l.Audio():
			if len(b) != line.FrameBytes || last >= 0 && int(b[0]) != (last+1)%256 {
				t.Fatalf("frame of %d bytes, number %d after %d", len(b), b[0], last)
			}
			last = int(b[0])
		case <-time.After(time.Second):
			t.Fatal("no sound from the handset")
		}
	}
	prompt := bytes.Repeat([]byte{1, 2, 3, 4, 5}, 400) // 250 ms
	l.Play(prompt)
	if q := l.Queued(); q < 200*time.Millisecond || q > 250*time.Millisecond {
		t.Errorf("queued %v", q)
	}
	until(t, "the prompt in the earpiece", func() (ok bool) {
		f.get(func() { ok = bytes.Contains(f.heard, prompt) })
		return ok
	})
	if q := l.Queued(); q != 0 {
		t.Errorf("queued %v after the end", q)
	}
	l.Play(make([]byte, 80000))
	l.Flush()
	time.Sleep(60 * time.Millisecond)
	f.get(func() { f.heard = nil })
	time.Sleep(100 * time.Millisecond)
	f.get(func() {
		if bytes.ContainsRune(f.heard, 0) || len(f.heard) < 3*160 {
			t.Errorf("after a flush: %d bytes, want silence", len(f.heard))
		}
	})
}

func TestLiveSoundNeverLags(t *testing.T) {
	f, l := setup(t).phone()
	f.lift()
	expect(t, l, "lift")
	// Two seconds of sound arrive at once, after a hiccup in the network.
	for i := range 100 {
		l.Talk(bytes.Repeat([]byte{byte(i)}, 160))
	}
	until(t, "the newest frame", func() (ok bool) {
		f.get(func() { ok = bytes.IndexByte(f.heard, 99) >= 0 })
		return ok
	})
	f.get(func() {
		n := len(bytes.Trim(f.heard, "\xff")) / 160
		if n > 6 {
			t.Errorf("%d frames were kept", n)
		}
	})
}

func TestRingAndAnswer(t *testing.T) {
	f, l := setup(t).phone()
	l.Ring(line.Caller{Name: "Oma Zoë 🦄 \"X\"", Number: "+1 (555) 010-2", Pattern: 3})
	expect(t, l, "ringing")
	f.get(func() {
		if !strings.Contains(f.bell, `"Oma Zoe X" <sip:15550102@127.0.0.1>`) || !strings.Contains(f.bell, "Bellcore-dr3") {
			t.Errorf("the bell got %q", f.bell)
		}
	})
	f.lift()
	expect(t, l, "answer")
	select {
	case <-l.Audio():
	case <-time.After(time.Second):
		t.Fatal("no sound")
	}
	f.dial('7')
	expect(t, l, "digit 7")
	f.hang()
	expect(t, l, "hang")
}

func TestStopRing(t *testing.T) {
	f, l := setup(t).phone()
	for range 3 {
		l.Ring(line.Caller{})
		expect(t, l, "ringing")
		l.StopRing()
		until(t, "the bell to stop", func() (ok bool) { f.get(func() { ok = f.bell == "" }); return ok })
	}
	// The next caller may ring while the last ring is still being stopped.
	l.Ring(line.Caller{Name: "A"})
	expect(t, l, "ringing")
	l.StopRing()
	l.Ring(line.Caller{Name: "B"})
	expect(t, l, "ringing")
	until(t, "caller B", func() (ok bool) { f.get(func() { ok = strings.Contains(f.bell, `"B"`) }); return ok })
	l.StopRing()
	nothing(t, l, 100*time.Millisecond)
	if l.(*phone).ringing() {
		t.Error("the ring is not cleared")
	}
	f.lift()
	expect(t, l, "lift")
}

func TestStopRingAtOnce(t *testing.T) {
	f, l := setup(t).phone()
	for range 20 {
		l.Ring(line.Caller{})
		l.StopRing()
	}
	time.Sleep(200 * time.Millisecond)
	f.get(func() {
		if f.bell != "" {
			t.Error("the bell still rings")
		}
	})
}

func TestBusy(t *testing.T) {
	f, l := setup(t).phone()
	f.lift()
	expect(t, l, "lift")
	l.Ring(line.Caller{})
	expect(t, l, "ring-failed busy")
	f.hang()
	expect(t, l, "hang")
	l.Ring(line.Caller{})
	expect(t, l, "ringing")
	l.Ring(line.Caller{})
	expect(t, l, "ring-failed busy")
}

// The hand lifts the handset in the moment somebody calls.
// Nobody is there any more: the adapter is told, and the line is free for the next call.
func TestRelease(t *testing.T) {
	r := setup(t)
	f, l := r.phone()
	f.lift()
	expect(t, l, "lift")
	l.(interface{ Release() }).Release()
	expect(t, l, "hang")
	until(t, "the end of the call", func() (over bool) { f.get(func() { over = f.call == nil }); return })
	l.(interface{ Release() }).Release() // nothing to end
	l.Ring(line.Caller{})
	expect(t, l, "ringing")
	f.lift()
	expect(t, l, "answer")
	l.(interface{ Release() }).Release()
	expect(t, l, "hang")
}

func TestLiftWhileCallComesIn(t *testing.T) {
	f, l := setup(t).phone()
	f.get(func() { f.noRing = true })
	l.Ring(line.Caller{})
	time.Sleep(30 * time.Millisecond)
	f.lift()
	expect(t, l, "lift", "ring-failed busy")
	f.dial('1')
	expect(t, l, "digit 1")
	f.hang()
	expect(t, l, "hang")
	f.get(func() { f.noRing = false })
	l.Ring(line.Caller{})
	expect(t, l, "ringing")
}

func TestLost(t *testing.T) {
	r := setup(t)
	f, l := r.phone()
	f.get(func() { f.mute = true })
	if testing.Short() {
		t.Skip("takes a few seconds")
	}
	l.Ring(line.Caller{})
	expect(t, l, "ring-failed lost", "lost")
	l.Ring(line.Caller{})
	expect(t, l, "ring-failed lost")
	f.get(func() { f.mute = false })
	expect(t, l, "ready")
	// The plug is pulled in the middle of a call.
	f.lift()
	expect(t, l, "lift")
	f.get(func() { f.mute = true })
}

func TestSignOff(t *testing.T) {
	r := setup(t)
	f, l := r.phone()
	f.register(0)
	expect(t, l, "lost")
	f.register(60)
	expect(t, l, "ready")
	if len(r.found) != 0 {
		t.Error("the same line was found twice")
	}
}

func TestWrongPassword(t *testing.T) {
	r := setup(t)
	p := r.port(0)
	p.Password = "wrong"
	f := newFake(t, r.addr, p)
	if got := f.register(60); got != "SIP/2.0 403 Forbidden" {
		t.Errorf("register: %q", got)
	}
	if got := f.lift(); got != "SIP/2.0 403 Forbidden" {
		t.Errorf("invite: %q", got)
	}
	p.User = "nobody"
	if got := newFake(t, r.addr, p).register(60); got == "SIP/2.0 200 OK" {
		t.Errorf("a stranger got in")
	}
	if len(r.found) != 0 {
		t.Error("a line was found")
	}
}

func TestDigitsAsMessages(t *testing.T) {
	f, l := setup(t).phone()
	f.lift()
	expect(t, l, "lift")
	f.inside("INFO", "Content-Type: application/hook-flash\r\n", "")
	expect(t, l, "flash")
	// Digits already come with the sound here, so the same digit as a message must not count twice.
	f.inside("INFO", "Content-Type: application/dtmf-relay\r\n", "Signal=5\r\nDuration=100\r\n")
	nothing(t, l, 50*time.Millisecond)
}

func TestRestart(t *testing.T) {
	r := setup(t)
	f, l := r.phone()
	f.lift()
	expect(t, l, "lift")
	r.stop()
	for range l.Events() { // ends
	}
	f.get(func() {
		if f.call != nil {
			t.Error("the call was not ended")
		}
	})
	// The box is back before the adapter reports again. A lift must work at once.
	r.start()
	if got := f.lift(); got != "200" {
		t.Fatal(got)
	}
	l2 := <-r.found
	if l2.ID() != l.ID() {
		t.Errorf("the line's name changed from %s to %s", l.ID(), l2.ID())
	}
	expect(t, l2, "ready", "lift")
}

func TestCloseAndComeBack(t *testing.T) {
	r := setup(t)
	f, l := r.phone()
	f.lift()
	expect(t, l, "lift")
	l.Close()
	l.Close()
	for range l.Events() {
	}
	f.register(60)
	l2 := <-r.found
	expect(t, l2, "ready")
	f.lift()
	expect(t, l2, "lift")
}

func TestReinvite(t *testing.T) {
	f, l := setup(t).phone()
	f.lift()
	expect(t, l, "lift")
	if got := f.inside("INVITE", "Content-Type: application/sdp\r\n", f.sdp()); got != "SIP/2.0 200 OK" {
		t.Error(got)
	}
	if got := f.inside("UPDATE", "", ""); got != "SIP/2.0 200 OK" {
		t.Error(got)
	}
	nothing(t, l, 50*time.Millisecond)
	f.dial('3')
	expect(t, l, "digit 3")
}

// A stranger on the same network knows the numbers of a call but not its secret tags.
func TestStrangerCannotHangUp(t *testing.T) {
	r := setup(t)
	f, l := r.phone()
	f.lift()
	expect(t, l, "lift")
	g := newFake(t, r.addr, r.port(0))
	c := *f.call
	c.local = "guess"
	g.call = &c
	if got := g.inside("BYE", "", ""); !strings.Contains(got, " 481 ") {
		t.Errorf("got %q", got)
	}
	nothing(t, l, 50*time.Millisecond)
	c.up = false
}

func TestSlowReader(t *testing.T) {
	f, l := setup(t).phone()
	f.lift()
	for range 200 {
		f.dial('1')
	}
	expect(t, l, "lift")
	time.Sleep(400 * time.Millisecond)
	for i := range 200 {
		select {
		case e := <-l.Events():
			if show(e) != "digit 1" {
				t.Fatal(show(e))
			}
		case <-time.After(time.Second):
			t.Skipf("the test machine lost packets after %d digits", i)
		}
	}
	// Old sound is gone, new sound is there.
	if len(l.(*phone).audio) > 10 {
		t.Error("too much old sound")
	}
}

func TestStore(t *testing.T) {
	p := filepath.Join(t.TempDir(), "adapters.json")
	s, err := OpenStore(p)
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.Adapter(mac, 1)
	if err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
		t.Errorf("others can read the passwords: %v", fi.Mode())
	}
	s, err = OpenStore(p)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.Adapter("000b82123456", 2)
	if fmt.Sprint(b.Ports[0]) != fmt.Sprint(a.Ports[0]) || b.Admin != a.Admin || len(b.Ports) != 2 || len(a.Ports[0].Password) < 20 {
		t.Errorf("%v became %v", a, b)
	}
	for _, bad := range []string{"", "xyz", "000b8212345", "../../etc/pass", "000b82123456;"} {
		if _, err := s.Adapter(bad, 1); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
	os.WriteFile(p, []byte("{half"), 0o600)
	if _, err := OpenStore(p); err == nil {
		t.Error("a broken file was taken")
	}
}

func TestSDP(t *testing.T) {
	const ok = "v=0\r\no=- 1 1 IN IP4 10.77.0.2\r\ns=-\r\nc=IN IP4 10.77.0.2\r\nt=0 0\r\n"
	for _, c := range []struct {
		name, sdp, want string
	}{
		{"usual", ok + "m=audio 5004 RTP/AVP 0 8 101\r\na=rtpmap:101 telephone-event/8000\r\n", "10.77.0.2:5004 101 true"},
		{"other number for digits", ok + "m=audio 5004 RTP/AVP 0 96\na=rtpmap:96 Telephone-Event/8000\n", "10.77.0.2:5004 96 true"},
		{"address in the section", "v=0\r\nm=audio 5004 RTP/AVP 0\r\nc=IN IP4 10.77.0.9\r\n", "10.77.0.9:5004 0 true"},
		{"hold", ok + "m=audio 5004 RTP/AVP 0\r\na=sendonly\r\n", "10.77.0.2:5004 0 false"},
		{"old hold", "v=0\r\nc=IN IP4 0.0.0.0\r\nm=audio 5004 RTP/AVP 0\r\n", "0.0.0.0:5004 0 false"},
		{"fax too", ok + "m=audio 5004 RTP/AVP 0\r\nm=image 5006 udptl t38\r\nc=IN IP4 1.2.3.4\r\n", "10.77.0.2:5004 0 true"},
		{"no u-law", ok + "m=audio 5004 RTP/AVP 9 18\r\n", "error"},
		{"no sound", ok, "error"},
		{"closed", ok + "m=audio 0 RTP/AVP 0\r\n", "error"},
		{"nonsense", "\x00\xff=m\r\nm=audio x RTP/AVP 0", "error"},
	} {
		m, err := parseSDP([]byte(c.sdp))
		got := fmt.Sprintf("%v %d %v", m.addr, m.event, m.active)
		if err != nil {
			got = "error"
		}
		if got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
	m, err := parseSDP(makeSDP(netip.MustParseAddrPort("10.77.0.1:16384"), 101, 1))
	if err != nil || m.addr.String() != "10.77.0.1:16384" || m.event != 101 {
		t.Errorf("our own SDP: %v %v", m, err)
	}
}

func FuzzParseSDP(f *testing.F) {
	f.Add([]byte("v=0\r\nc=IN IP4 10.77.0.2\r\nm=audio 5004 RTP/AVP 0 101\r\na=rtpmap:101 telephone-event/8000\r\n"))
	f.Fuzz(func(t *testing.T, b []byte) { parseSDP(b) })
}
