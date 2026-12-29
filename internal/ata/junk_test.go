package ata

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/line"
)

// Messages that lack something or are full of nonsense. The box must live through all of them, because a child may need
// the phone afterwards. A crash ends the whole test program, so nothing in here has to look for one.

var (
	methods = []string{"INVITE", "ACK", "BYE", "CANCEL", "INFO", "UPDATE", "OPTIONS", "NOTIFY", "REGISTER", "MESSAGE", "NONSENSE"}
	must    = []string{"Via", "From", "To", "Call-ID", "CSeq"}
)

// without takes a header out of a message.
func without(m, name string) string {
	a, b, _ := strings.Cut(m, "\r\n"+name+": ")
	_, b, _ = strings.Cut(b, "\r\n")
	return a + "\r\n" + b
}

// message builds a request like the adapter's own, with its password, within the running call if there is one.
func (f *fake) message(method, auth string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	uri := "sip:0@" + f.box.Addr().String()
	call, tag, to := id(), id(), ""
	if f.call != nil {
		call, tag, to = f.call.id, f.call.local, ";tag="+f.call.remote
	}
	body := f.sdp()
	return fmt.Sprintf("%s %s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=z9hG4bK%s;rport\r\nFrom: \"Oma\" <sip:%s@x>;tag=%s\r\nTo: <%s>%s\r\nCall-ID: %s\r\nCSeq: %d %s\r\nContact: <sip:%s@%s;ob>\r\nMax-Forwards: 70\r\nExpires: 60\r\n%sContent-Type: application/sdp\r\nContent-Length: %d\r\n\r\n%s",
		method, uri, f.me(), id(), f.user, tag, uri, to, call, 100+rand.IntN(1000), method, f.user, f.me(), auth, len(body), body)
}

// passwords gives the header with the right password for every method.
func (f *fake) passwords() map[string]string {
	uri, aor := "sip:"+f.box.Addr().String(), fmt.Sprintf("<sip:%s@%s>", f.user, f.box.Addr())
	res := f.request("REGISTER", uri, aor+";tag=r1", aor, id(), 1, "", "")
	all := map[string]string{}
	for _, m := range methods {
		all[m] = f.auth(res, m, uri, f.pass)
	}
	return all
}

func (f *fake) works(l line.Line) {
	f.t.Helper()
	if got := f.lift(); got != "200" {
		f.t.Fatalf("lift: %s", got)
	}
	expect(f.t, l, "lift")
	f.dial('7')
	expect(f.t, l, "digit 7")
	f.hang()
	expect(f.t, l, "hang")
	l.Ring(line.Caller{})
	expect(f.t, l, "ringing")
	f.lift()
	expect(f.t, l, "answer")
	f.hang()
	expect(f.t, l, "hang")
}

func TestRequestsLackParts(t *testing.T) {
	f, l := setup(t).phone()
	auth := f.passwords()
	all := func() {
		for _, m := range methods {
			for _, h := range must {
				f.write(without(f.message(m, auth[m]), h))
			}
		}
		nothing(t, l, 200*time.Millisecond)
	}
	all()
	f.lift()
	expect(t, l, "lift")
	all()
	f.hang()
	expect(t, l, "hang")
	l.Ring(line.Caller{})
	expect(t, l, "ringing")
	all()
	f.lift()
	expect(t, l, "answer")
	all()
	f.hang()
	expect(t, l, "hang")
	f.works(l)
}

func TestAnswersLackParts(t *testing.T) {
	for _, status := range []string{"180 Ringing", "200 OK", "486 Busy Here"} {
		for _, h := range append([]string{"Contact"}, must...) {
			t.Run(status+" without "+h, func(t *testing.T) {
				t.Parallel()
				f, l := impatient(t).phone()
				sent := 0
				f.set(func(m string) bool {
					if sent > 50 || strings.HasPrefix(m, "ACK") {
						return false
					}
					sent++
					body := f.sdp()
					f.write(without(fmt.Sprintf("SIP/2.0 %s\r\nVia: %s\r\nFrom: %s\r\nTo: %s;tag=p\r\nCall-ID: %s\r\nCSeq: %s\r\nContact: <sip:%s@%s>\r\nContent-Type: application/sdp\r\nContent-Length: %d\r\n\r\n%s",
						status, head(m, "Via"), head(m, "From"), head(m, "To"), head(m, "Call-ID"), head(m, "CSeq"), f.user, f.me(), len(body), body), h))
					return true
				})
				l.Ring(line.Caller{})
				time.Sleep(300 * time.Millisecond)
				l.StopRing()
				time.Sleep(300 * time.Millisecond)
				f.set(nil)
				f.register(60)
				until(t, "the line to be free", func() bool { p := l.(*phone); return !p.up() && !p.ringing() })
				for len(l.Events()) > 0 || f.drain(l) {
				}
				f.works(l)
			})
		}
	}
}

// drain throws away what happened until now.
func (f *fake) drain(l line.Line) bool {
	select {
	case <-l.Events():
		return true
	case <-time.After(100 * time.Millisecond):
		return false
	}
}

// spoil breaks a message in one to three places.
func spoil(m string) string {
	for range 1 + rand.IntN(3) {
		lines := strings.Split(m, "\r\n")
		i := rand.IntN(len(lines))
		at := rand.IntN(len(lines[i]) + 1)
		switch rand.IntN(7) {
		case 0: // a line is missing
			lines = append(lines[:i:i], lines[i+1:]...)
		case 1: // or there twice
			lines = append(lines[:i+1:i+1], lines[i:]...)
		case 2: // or cut short
			lines[i] = lines[i][:at]
		case 3: // or without a value
			lines[i], _, _ = strings.Cut(lines[i], ":")
			lines[i] += ":"
		case 4: // or with something else in it
			odd := []string{"-1", "99999999999999999999", "\x00", ";", "<", ">", "\"", ",", "@", "sip:", "%zz", "[::1", "\t", "=", ";tag=", ":", "/", strings.Repeat("9", 3000), "é", "\r", "\n"}
			lines[i] = lines[i][:at] + odd[rand.IntN(len(odd))] + lines[i][at:]
		case 5: // or in another place
			j := rand.IntN(len(lines))
			lines[i], lines[j] = lines[j], lines[i]
		case 6: // or a number is another one
			lines[i] = strings.Map(func(r rune) rune {
				if r >= '0' && r <= '9' && rand.IntN(3) == 0 {
					return '0' + rune(rand.IntN(10))
				}
				return r
			}, lines[i])
		}
		m = strings.Join(lines, "\r\n")
	}
	return m
}

// noise sends a sound packet or a key press with nonsense in it.
func (f *fake) noise() {
	f.mu.Lock()
	c := f.call
	f.mu.Unlock()
	if c == nil || !c.media.IsValid() {
		return
	}
	b := make([]byte, rand.IntN(40))
	for i := range b {
		b[i] = byte(rand.Uint32())
	}
	if len(b) > 1 && rand.IntN(4) > 0 { // mostly with a proper beginning, or nobody would look at the rest
		b[0], b[1] = 0x80, []byte{0, 101, 0xE5}[rand.IntN(3)]
	}
	f.rtp.WriteToUDPAddrPort(b, c.media)
}

// AHOY_JUNK=5m makes it try for longer.
func TestJunk(t *testing.T) {
	long := 3 * time.Second
	if d, err := time.ParseDuration(os.Getenv("AHOY_JUNK")); err == nil {
		long = d
	}
	r := impatient(t)
	f, l := r.phone()
	auth := f.passwords()
	f.get(func() { f.junk = true })
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { // somebody is always there to listen and to ring
		defer close(done)
		for {
			select {
			case <-l.Events():
			case <-l.Audio():
			case <-time.After(20 * time.Millisecond):
				switch rand.IntN(4) {
				case 0:
					l.Ring(line.Caller{Name: "Oma"})
				case 1:
					l.StopRing()
				case 2:
					l.Play(make([]byte, 800))
				}
			case <-stop:
				return
			}
		}
	}()
	f.set(func(m string) bool {
		if strings.HasPrefix(m, "ACK") || rand.IntN(3) > 0 {
			return false
		}
		body := f.sdp()
		for _, status := range []string{"100 Trying", "180 Ringing", "200 OK", "401 Unauthorized", "486 Busy Here"} {
			if rand.IntN(3) == 0 {
				f.write(spoil(fmt.Sprintf("SIP/2.0 %s\r\nVia: %s\r\nFrom: %s\r\nTo: %s;tag=p\r\nCall-ID: %s\r\nCSeq: %s\r\nContact: <sip:%s@%s>\r\nWWW-Authenticate: Digest realm=\"x\", nonce=\"y\"\r\nContent-Type: application/sdp\r\nContent-Length: %d\r\n\r\n%s",
					status, head(m, "Via"), head(m, "From"), head(m, "To"), head(m, "Call-ID"), head(m, "CSeq"), f.user, f.me(), len(body), body)))
			}
		}
		return rand.IntN(2) == 0
	})
	n := 0
	for end := time.Now().Add(long); time.Now().Before(end); n++ {
		if n%40 == 0 {
			f.over()
			f.register(60)
			f.lift()
		}
		m := methods[rand.IntN(len(methods))]
		f.write(spoil(f.message(m, auth[m])))
		f.noise()
		time.Sleep(time.Millisecond) // the library remembers every request for half a minute
	}
	t.Log(n, "messages")
	close(stop)
	<-done
	f.set(nil)
	f.over()
	r.stop()
	r.start()
	f.get(func() { f.junk = false })
	f.register(60)
	l = <-r.found
	expect(t, l, "ready")
	f.works(l)
}
