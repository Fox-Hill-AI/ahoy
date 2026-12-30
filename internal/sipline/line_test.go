package sipline

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/sipua"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

func TestDialFailureOmitsProviderText(t *testing.T) {
	for _, tc := range []struct {
		err          error
		code         int
		problem, why string
	}{
		{&sipua.CallError{Code: 403, Reason: "sip:15055550142@example.test"}, 403, "", protocol.WhyNoLine},
		{&sipua.CallError{Code: 503}, 503, "", protocol.WhyNoLine},
		{&sipua.CallError{Code: 486}, 486, "", protocol.WhyBusy},
		{&sipua.CallError{Code: 408, Reason: "no answer from server"}, 408, "", protocol.WhyNoAnswer},
		{&sipua.CallError{Code: 408, Local: true}, 0, "timeout", protocol.WhyNoLine},
		{&sipua.CallError{Code: 488, Local: true}, 0, "audio", protocol.WhyNoLine},
		{&sipua.CallError{Code: 488}, 488, "", protocol.WhyNoLine},
		{fmt.Errorf("account: %w", sipua.ErrBadCredentials), 0, "auth", protocol.WhyNoLine},
		{errors.New("private destination"), 0, "connection", protocol.WhyNoLine},
	} {
		if r := lineReply(tc.err); r.Code != tc.code || r.Problem != tc.problem || whyFrom(tc.err) != tc.why {
			t.Errorf("%v became %+v and %q", tc.err, r, whyFrom(tc.err))
		}
	}
}

type ahoy struct{ numbers chan string }

func (ahoy) LineChanged() {}
func (a ahoy) FromLine(_, number, name string, _ func(protocol.Down)) (func(protocol.Up), error) {
	a.numbers <- number + " " + name
	return nil, errors.New(protocol.WhyBusy)
}

// provider answers every request with "200 OK" and keeps what else it hears.
func provider(t *testing.T, at string) (net.PacketConn, chan string) {
	c, answers, _ := registrar(t, at)
	return c, answers
}

// registrar is a provider that also tells from where somebody signed in.
func registrar(t *testing.T, at string) (net.PacketConn, chan string, chan string) {
	t.Helper()
	c, err := net.ListenPacket("udp4", at)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	answers, guests := make(chan string, 20), make(chan string, 20)
	go func() {
		b := make([]byte, 8192)
		for {
			n, from, err := c.ReadFrom(b)
			if err != nil {
				return
			}
			m := string(b[:n])
			if strings.HasPrefix(m, "SIP/2.0") {
				answers <- strings.SplitN(m, "\r\n", 2)[0]
				continue
			}
			if strings.HasPrefix(m, "REGISTER") {
				guests <- from.String()
			}
			r := "SIP/2.0 200 OK\r\n"
			for l := range strings.SplitSeq(m, "\r\n") {
				for _, h := range []string{"Via:", "From:", "To:", "Call-ID:", "CSeq:", "Contact:"} {
					if strings.HasPrefix(l, h) {
						r += l + "\r\n"
					}
				}
			}
			_, _ = c.WriteTo([]byte(r+"Content-Length: 0\r\n\r\n"), from)
		}
	}()
	return c, answers, guests
}

func invite(t *testing.T, c net.PacketConn, to, id string) {
	t.Helper()
	sound := "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\nm=audio 40000 RTP/AVP 0\r\n"
	at, err := net.ResolveUDPAddr("udp4", to)
	if err != nil {
		t.Fatal(err)
	}
	_, err = fmt.Fprintf(writer{c, at}, "INVITE sip:15055550100@%s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=z9hG4bK%s\r\nFrom: \"Rose\" <sip:+15055550142@x>;tag=%[3]s\r\nTo: <sip:15055550100@x>\r\nCall-ID: %[3]s\r\nCSeq: 1 INVITE\r\nContact: <sip:%[2]s>\r\nContent-Type: application/sdp\r\nContent-Length: %[4]d\r\n\r\n%[5]s", to, c.LocalAddr(), id, len(sound), sound)
	if err != nil {
		t.Fatal(err)
	}
}

type writer struct {
	c  net.PacketConn
	to net.Addr
}

func (w writer) Write(b []byte) (int, error) { return w.c.WriteTo(b, w.to) }

func TestALineWithoutRegistration(t *testing.T) {
	c, answers := provider(t, "127.0.0.1:0")
	stranger, silence := provider(t, "127.0.0.2:0")
	eng, err := media.NewEngine(media.Config{Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	a := ahoy{make(chan string, 5)}
	tr := New(Config{Server: a, Media: eng})
	defer tr.Close()
	tr.Lines([]store.Line{{ID: "l", Name: "Provider", Server: c.LocalAddr().String(), Transport: "udp", User: "15055550100"}})
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		s, why := tr.State("l")
		if s == "ready" && why == "" {
			break
		}
		if time.Now().After(end) {
			t.Skipf("the line is %s: %s", s, why) // the usual port may be taken on this computer
		}
	}
	if all, ready := tr.Now(); !slices.Equal(all, []string{"l"}) || !slices.Equal(ready, all) {
		t.Errorf("lines %q, of which %q work", all, ready)
	}
	invite(t, stranger, "127.0.0.1:5060", "s")
	invite(t, c, "127.0.0.1:5060", "p")
	select {
	case n := <-a.numbers:
		if n != "+15055550142 Rose" {
			t.Errorf("got %q", n)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the provider's call didn't come in")
	}
	for { // 100 Trying comes first
		if x := <-answers; strings.Contains(x, "486") {
			break
		}
	}
	select {
	case n := <-a.numbers:
		t.Errorf("a stranger rang: %s", n)
	case x := <-silence:
		t.Errorf("a stranger got an answer: %s", x)
	case <-time.After(300 * time.Millisecond):
	}
}

// After "Try again" a line signs in anew, even with the settings it had. The phone company may have changed its mind.
func TestRetry(t *testing.T) {
	c, _, guests := registrar(t, "127.0.0.1:0")
	eng, err := media.NewEngine(media.Config{Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	tr := New(Config{Server: ahoy{make(chan string, 5)}, Media: eng})
	defer tr.Close()
	lines := []store.Line{{ID: "l", Name: "Provider", Server: c.LocalAddr().String(), Transport: "udp", User: "15055550100", Password: "p", Register: true}}
	tr.Lines(lines)
	first := ""
	select {
	case first = <-guests:
	case <-time.After(5 * time.Second):
		t.Fatal("nobody signs in")
	}
	tr.Lines(lines)
	select {
	case <-guests:
		t.Fatal("signs in again although nothing has changed")
	case <-time.After(300 * time.Millisecond):
	}
	tr.Retry("l")
	tr.Retry("nobody")
	tr.Lines(lines)
	for late := time.After(5 * time.Second); ; {
		select {
		case at := <-guests: // the old connection signs out first
			if at != first {
				return
			}
		case <-late:
			t.Fatal("doesn't sign in again")
		}
	}
}
