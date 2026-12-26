package ata

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/line"
)

// What goes wrong between a box and an adapter: lost packets, pulled plugs, restarts, and two things at the same moment.

func id() string { return strconv.FormatUint(rand.Uint64(), 36) }

func (l *phone) up() bool { l.mu.Lock(); defer l.mu.Unlock(); return l.call != nil }

func (f *fake) set(g func(m string) bool) { f.get(func() { f.hook = g }) }

// impatient makes the box ask about silent calls after a short time.
func impatient(t *testing.T) *rig {
	r := setup(t)
	r.stop()
	r.quiet = 400 * time.Millisecond
	r.start()
	return r
}

// invite builds a lift with the password in it, so that a test can send it any way it likes.
func (f *fake) invite(id, tag, branch string) (msg, from, uri string) {
	uri = "sip:" + f.number + "@" + f.box.Addr().String()
	from = fmt.Sprintf("<sip:%s@%s>;tag=%s", f.user, f.box.Addr(), tag)
	x := "Content-Type: application/sdp\r\n"
	res := f.request("INVITE", uri, from, "<"+uri+">", id, 1, x, f.sdp())
	f.ack(uri, from, head(res, "To"), id, 1)
	body := f.sdp()
	return fmt.Sprintf("INVITE %s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=%s;rport\r\nFrom: %s\r\nTo: <%s>\r\nCall-ID: %s\r\nCSeq: 2 INVITE\r\nContact: <sip:%s@%s;ob>\r\nMax-Forwards: 70\r\n%sContent-Length: %d\r\n\r\n%s",
		uri, f.me(), branch, from, uri, id, f.user, f.me(), x+f.auth(res, "INVITE", uri, f.pass), len(body), body), from, uri
}

// The adapter had a short power cut. It is back so fast that nobody missed it, but it knows nothing of its call.
func TestAdapterForgetsCall(t *testing.T) {
	f, l := impatient(t).phone()
	for _, ring := range []bool{false, true} {
		want := "lift"
		if ring {
			l.Ring(line.Caller{})
			expect(t, l, "ringing")
			want = "answer"
		}
		f.lift()
		expect(t, l, want)
		nothing(t, l, 600*time.Millisecond)
		f.over()
		f.register(60)
		expect(t, l, "hang")
		l.Ring(line.Caller{})
		expect(t, l, "ringing")
		l.StopRing()
		until(t, "the bell to stop", func() (ok bool) { f.get(func() { ok = f.bell == "" }); return ok })
	}
}

// An adapter that saves its breath while nobody speaks must not lose the call.
func TestSilentCallStays(t *testing.T) {
	f, l := impatient(t).phone()
	f.silent = true
	f.lift()
	expect(t, l, "lift")
	nothing(t, l, 2*time.Second)
	f.hang()
	expect(t, l, "hang")
}

func TestCableOutAndBack(t *testing.T) {
	f, l := impatient(t).phone()
	f.lift()
	expect(t, l, "lift")
	f.get(func() { f.mute = true })
	expect(t, l, "hang", "lost")
	f.get(func() { f.mute = false })
	f.register(60)
	expect(t, l, "ready")
	until(t, "the adapter to end its call", func() (ok bool) { f.get(func() { ok = f.call == nil }); return ok })
	l.Ring(line.Caller{})
	expect(t, l, "ringing")
}

// The cable or the plug is pulled while the bell rings, and is back while we still try to say goodbye to the old ring.
// Without its plug the adapter has forgotten the ring. Without its cable it still rings.
func TestLostWhileRinging(t *testing.T) {
	for _, what := range []string{"cable", "plug"} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			f, l := setup(t).phone()
			l.Ring(line.Caller{Name: "A"})
			expect(t, l, "ringing")
			f.get(func() { f.mute = true })
			expect(t, l, "ring-failed lost", "lost")
			if what == "plug" {
				f.over()
			}
			f.get(func() { f.mute = false })
			f.register(60)
			expect(t, l, "ready")
			l.Ring(line.Caller{Name: "B"})
			expect(t, l, "ringing")
			nothing(t, l, time.Second)
			var bell string
			f.get(func() { bell = f.bell })
			if !strings.HasPrefix(bell, `"B"`) {
				t.Error("the bell rings for", bell)
			}
			f.lift()
			expect(t, l, "answer")
		})
	}
}

// An adapter that never says where it wants to be asked is asked where it was rung.
func TestAnswerWithoutContact(t *testing.T) {
	f, l := impatient(t).phone()
	f.get(func() { f.silent, f.bare = true, true })
	l.Ring(line.Caller{})
	expect(t, l, "ringing")
	f.lift()
	expect(t, l, "answer")
	nothing(t, l, 2*time.Second)
	f.hang()
	expect(t, l, "hang")
}

// The handset goes up and down again before we have answered.
func TestLiftTakenBack(t *testing.T) {
	r := setup(t)
	f, l := r.phone()
	p := l.(*phone)
	for i := range 300 {
		call, tag, br := id(), id(), "z9hG4bK"+id()
		msg, from, uri := f.invite(call, tag, br)
		ch := make(chan string, 20)
		f.get(func() { f.wait[br] = ch })
		f.write(msg)
		for at := time.Now(); time.Since(at) < time.Duration(i%15)*20*time.Microsecond; {
		}
		f.write(fmt.Sprintf("CANCEL %s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=%s;rport\r\nFrom: %s\r\nTo: <%s>\r\nCall-ID: %s\r\nCSeq: 2 CANCEL\r\nMax-Forwards: 70\r\nContent-Length: 0\r\n\r\n", uri, f.me(), br, from, uri, call))
		cancelled := false
		for end := time.After(15 * time.Millisecond); !cancelled; {
			select {
			case m := <-ch:
				if strings.Contains(head(m, "CSeq"), "INVITE") && strings.HasPrefix(m, "SIP/2.0 487") {
					cancelled = true
					f.write(fmt.Sprintf("ACK %s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=%s;rport\r\nFrom: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: 2 ACK\r\nMax-Forwards: 70\r\nContent-Length: 0\r\n\r\n", uri, f.me(), br, from, head(m, "To"), call))
				}
				continue
			case <-end:
			}
			break
		}
		if cancelled {
			until(t, "the end of a call that was taken back", func() bool { return !p.up() })
		}
		time.Sleep(time.Millisecond)
		p.mu.Lock()
		k := p.call
		p.mu.Unlock()
		p.finish(k) // the handset goes down
	}
}

// The handset goes up in the moment we stop the bell. Some adapters then don't know the ring any more.
func TestLiftWhileStopping(t *testing.T) {
	f, l := setup(t).phone()
	for _, code := range []string{"481 Call/Transaction Does Not Exist", "200 OK"} {
		answered, done := "", make(chan bool)
		f.set(func(m string) bool {
			if strings.HasPrefix(m, "ACK ") && answered != "" {
				close(done)
				f.set(nil)
			}
			if !strings.HasPrefix(m, "CANCEL ") {
				return false
			}
			if answered == "" {
				f.get(func() { answered = f.call.invite; f.call.invite = "" })
				local := f.call.local
				ok := func() { f.answer(answered, "200 OK", local, "Content-Type: application/sdp\r\n", f.sdp()) }
				ok()
				go func() { // again and again until it is confirmed
					for {
						select {
						case <-done:
							return
						case <-time.After(300 * time.Millisecond):
							ok()
						}
					}
				}()
				time.Sleep(2 * time.Millisecond)
			}
			f.answer(m, code, "c1", "", "")
			return true
		})
		l.Ring(line.Caller{})
		expect(t, l, "ringing")
		l.StopRing()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal(code, ": the adapter never got a word")
		}
		if code[0] == '2' {
			expect(t, l, "lift")
			f.get(func() { f.call = nil })
			l.(*phone).finish(l.(*phone).call)
			expect(t, l, "hang")
		} else {
			until(t, "the goodbye", func() (ok bool) { f.get(func() { ok = f.call == nil }); return ok })
			nothing(t, l, 50*time.Millisecond)
		}
		l.Ring(line.Caller{})
		expect(t, l, "ringing")
		l.StopRing()
		until(t, "the bell to stop", func() (ok bool) { f.get(func() { ok = f.bell == "" }); return ok && !l.(*phone).ringing() })
	}
}

// An adapter that has just started answers a ring too late. Its bell must not go on without us.
func TestLateBell(t *testing.T) {
	f, l := setup(t).phone()
	first := true
	f.set(func(m string) bool {
		if !strings.HasPrefix(m, "INVITE ") {
			return false
		}
		if first {
			first = false
			time.AfterFunc(3300*time.Millisecond, func() { f.set(nil); f.serve(m) })
		}
		return true
	})
	l.Ring(line.Caller{})
	expect(t, l, "ring-failed lost")
	until(t, "a late bell that stops", func() (ok bool) { f.get(func() { ok = f.rang == 1 && f.bell == "" }); return ok })
	l.Ring(line.Caller{})
	expect(t, l, "ringing")
}

// Two lifts wait in the queue of a box that was stuck.
func TestTwoLiftsAtOnce(t *testing.T) {
	f, l := setup(t).phone()
	streams := func() int {
		buf := make([]byte, 16<<20)
		return strings.Count(string(buf[:runtime.Stack(buf, true)]), "ata.(*stream).send(")
	}
	before := streams()
	for range 60 {
		a, _, _ := f.invite(id(), id(), "z9hG4bK"+id())
		b, _, _ := f.invite(id(), id(), "z9hG4bK"+id())
		f.write(a)
		f.write(b)
		expect(t, l, "lift", "hang", "lift")
		time.Sleep(5 * time.Millisecond)
		p := l.(*phone)
		p.mu.Lock()
		k := p.call
		p.mu.Unlock()
		p.finish(k)
		expect(t, l, "hang")
	}
	until(t, "all streams to end", func() bool { return streams() <= before })
}

func TestLiftWhileClosing(t *testing.T) {
	f, l := setup(t).phone()
	f.lift()
	expect(t, l, "lift")
	f.set(func(m string) bool { return strings.HasPrefix(m, "BYE ") }) // the goodbye gets lost
	done := make(chan bool)
	go func() { l.Close(); close(done) }()
	time.Sleep(200 * time.Millisecond)
	f.over()
	if got := f.lift(); !strings.Contains(got, " 503 ") {
		t.Errorf("a lift on a closing line: %q", got)
	}
	<-done
	if l.(*phone).up() {
		t.Error("a call on a closed line")
	}
}

// One caller gives up, the next one calls, and the handset goes up for the first.
func TestNextCallerIsTold(t *testing.T) {
	f, l := setup(t).phone()
	f.set(func(m string) bool {
		if strings.HasPrefix(m, "CANCEL ") {
			f.set(nil)
			time.Sleep(20 * time.Millisecond)
			f.answer(m, "200 OK", "c1", "", "")
			f.lift()
			return true
		}
		return false
	})
	l.Ring(line.Caller{Name: "A"})
	expect(t, l, "ringing")
	l.StopRing()
	l.Ring(line.Caller{Name: "B"})
	expect(t, l, "lift", "ring-failed busy")
}

// No password may leave that would be another one after a restart.
func TestStoreThatCantSave(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gone")
	p := filepath.Join(dir, "adapters.json")
	s, _ := OpenStore(p)
	for range 2 {
		if _, err := s.Adapter(mac, 1); err == nil {
			t.Error("an unsaved password was given out")
		}
	}
	os.Mkdir(dir, 0o700)
	a, err := s.Adapter(mac, 1)
	if err != nil {
		t.Fatal(err)
	}
	s, _ = OpenStore(p)
	if b, _ := s.Adapter(mac, 1); b.Ports[0] != a.Ports[0] {
		t.Error("another password after a restart")
	}
	at := netip.MustParseAddr("192.168.1.44")
	os.Rename(dir, dir+"-away")
	if s.give("000b82123456", at) == nil {
		t.Error("nobody notices that it isn't saved")
	}
	os.Rename(dir+"-away", dir)
	if err := s.give("000b82123456", at); err != nil {
		t.Error(err)
	}
	s, _ = OpenStore(p)
	if b, _ := s.get("000b82123456"); !b.Taken || b.At != at {
		t.Error("forgotten after a restart:", b)
	}
}

// The call ends in the very moment the handset goes up.
func TestReleaseAtLift(t *testing.T) {
	r := setup(t)
	f, l := r.phone()
	for range 5 {
		f.lift()
		expect(t, l, "lift")
		l.(interface{ Release() }).Release()
		expect(t, l, "hang")
	}
}

// Our goodbye gets lost. The adapter must hear it later, or the phone would stay busy.
func TestLostGoodbye(t *testing.T) {
	r := setup(t)
	f, l := r.phone()
	f.lift()
	expect(t, l, "lift")
	var mu sync.Mutex
	deaf, heard := true, make(chan bool, 9)
	f.set(func(m string) bool {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasPrefix(m, "BYE ") && !deaf {
			heard <- true
		}
		return strings.HasPrefix(m, "BYE ") && deaf
	})
	l.(interface{ Release() }).Release()
	expect(t, l, "hang")
	mu.Lock()
	deaf = false
	mu.Unlock()
	f.register(60)
	select {
	case <-heard:
	case <-time.After(3 * time.Second):
		t.Error("the adapter never hears that the call is over")
	}
}

// When the box can't hear the adapters any more, whoever started it has to know.
func TestBoxEnds(t *testing.T) {
	store, _ := OpenStore("")
	b := New(Config{Listen: netip.MustParseAddrPort("127.0.0.1:0"), Store: store})
	if err := b.open(); err != nil {
		t.Fatal(err)
	}
	defer b.close()
	soon := func() error {
		select {
		case err := <-b.broken:
			return err
		case <-time.After(3 * time.Second):
			return nil
		}
	}
	b.conn.SetReadDeadline(time.Now())
	if err := soon(); err == nil {
		t.Error("deaf, and nobody notices")
	}
	is := func(as ...string) (l []net.Addr) {
		for _, a := range as {
			ip, n, _ := net.ParseCIDR(a)
			l = append(l, &net.IPNet{IP: ip, Mask: n.Mask})
		}
		return l
	}
	here, elsewhere := is("127.0.0.1/8", "192.168.1.20/24"), is("127.0.0.1/8", "192.168.1.21/24")
	b.ip = netip.MustParseAddr("192.168.1.20")
	steps := [][]net.Addr{here, is("127.0.0.1/8"), is("127.0.0.1/8"), is("127.0.0.1/8", "169.254.1.1/16"), elsewhere, elsewhere, here, elsewhere, elsewhere, elsewhere}
	n := 0
	go b.stay(5*time.Millisecond, func() ([]net.Addr, error) { n++; return steps[min(n, len(steps))-1], nil })
	if err := soon(); !errors.Is(err, ErrMoved) || n != len(steps) {
		t.Error("it has moved:", err, n)
	}
	b = New(Config{Listen: netip.MustParseAddrPort("127.0.0.1:0"), Store: store})
	b.fail(ErrMoved)
	if err := b.Run(t.Context(), nil); !errors.Is(err, ErrMoved) {
		t.Error(err)
	}
}
