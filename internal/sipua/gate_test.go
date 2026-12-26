package sipua

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

const options = "OPTIONS sip:%s@x SIP/2.0\r\nVia: SIP/2.0/%s 127.0.0.1:9;rport;branch=z9hG4bK%d\r\nFrom: <sip:a@b>;tag=1\r\nTo: <sip:c@d>\r\nCall-ID: %[3]d\r\nCSeq: 1 OPTIONS\r\nContent-Length: 0\r\n\r\n"

// heard says whether anything comes back within a moment.
func heard(t *testing.T, c net.Conn, send string) bool {
	t.Helper()
	if _, err := c.Write([]byte(send)); err != nil {
		return false
	}
	_ = c.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
	n, _ := c.Read(make([]byte, 4096))
	return n > 0
}

func TestStrangersGetNoAnswer(t *testing.T) {
	e := newEP(t, Config{})
	a := &Account{Server: "127.0.0.1:5", User: "me"}
	for _, network := range []string{"udp", "tcp"} {
		open := func() net.Conn {
			c, err := net.Dial(network, e.Addr())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = c.Close() })
			return c
		}
		if heard(t, open(), fmt.Sprintf(options, "100", strings.ToUpper(network), rand.Int())) {
			t.Errorf("%s: a stranger got an answer", network)
		}
		c := open()
		if !heard(t, c, fmt.Sprintf(options, a.contact(e).User, strings.ToUpper(network), rand.Int())) {
			t.Errorf("%s: whoever knows the address got none", network)
		}
	}
	known := newEP(t, Config{Known: func(h string) bool { return h == "127.0.0.1" }})
	c, err := net.Dial("udp", known.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if !heard(t, c, fmt.Sprintf(options, "100", "UDP", rand.Int())) {
		t.Error("a provider without registration got no answer")
	}
}

func TestStrangersCannotTakeEveryConnection(t *testing.T) {
	e := newEP(t, Config{})
	var all []net.Conn
	for range maxGuests + 5 {
		c, err := net.Dial("tcp", e.Addr())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		all = append(all, c)
	}
	time.Sleep(guestWait + 500*time.Millisecond)
	for i, c := range all {
		_ = c.SetReadDeadline(time.Now().Add(time.Second))
		if _, err := c.Read(make([]byte, 1)); err == nil || strings.Contains(err.Error(), "timeout") {
			t.Fatalf("connection %d is still open: %v", i, err)
		}
	}
	a := &Account{Server: "127.0.0.1:5", User: "me"}
	c, err := net.Dial("tcp", e.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if !heard(t, c, fmt.Sprintf(options, a.contact(e).User, "TCP", 1)) {
		t.Error("the phone system can't come in any more")
	}
}

// TestJunk sends broken messages to an endpoint. Nothing in here fails with a
// message: a crash is the only way to lose. AHOY_JUNK=5m makes it try for longer.
func TestJunk(t *testing.T) {
	long := 1500 * time.Millisecond
	if d, err := time.ParseDuration(os.Getenv("AHOY_JUNK")); err == nil {
		long = d
	}
	e := newEP(t, Config{Known: func(string) bool { return true }, OnCall: func(c *Call) {
		switch rand.IntN(3) {
		case 0:
			_ = c.Ring()
			c.Reject(486, "Busy Here")
		default:
			go func() { time.Sleep(200 * time.Millisecond); c.Hangup() }()
			_ = c.Answer()
		}
	}})
	head := func(first, via, tag, id string, seq int, method, more, body string) string {
		return fmt.Sprintf("%s\r\nVia: SIP/2.0/UDP %s\r\nFrom: \"Oma\" <sip:oma@x;user=phone>;tag=1\r\nTo: <sip:me@y>%s\r\nCall-ID: %s\r\nCSeq: %d %s\r\nMax-Forwards: 70\r\nContact: <sip:oma@127.0.0.1:9;transport=udp>\r\n%sContent-Type: application/sdp\r\nContent-Length: %d\r\n\r\n%s", first, via, tag, id, seq, method, more, len(body), body)
	}
	sound := strings.Replace(peerSDP, "t=0 0\r\n", "t=0 0\r\nm=video 5000 RTP/AVP 96\r\na=sendonly\r\n", 1) + "a=crypto:1 AES_CM_128_HMAC_SHA1_80 inline:MTIzNDU2Nzg5MDEyMzQ1Njc4OTAxMjM0NTY3ODkw|2^20|1:4\r\na=sendrecv\r\nm=audio 9 RTP/SAVP 8 0\r\n"
	more := "Session-Expires: 1800;refresher=uac\r\nMin-SE: 90\r\nSupported: timer, replaces\r\nRecord-Route: <sip:127.0.0.1:9;lr>, <sip:b;lr>\r\nP-Asserted-Identity: <sip:+1555@x>\r\nRequire: timer\r\n"
	breaks := func(m string) []byte {
		b := []byte(m)
		for range 1 + rand.IntN(3) {
			lines := bytes.Split(b, []byte("\r\n"))
			i := rand.IntN(len(lines))
			switch rand.IntN(8) {
			case 0: // a line is missing
				lines = append(lines[:i:i], lines[i+1:]...)
			case 1: // or there twice
				lines = append(lines[:i+1:i+1], lines[i:]...)
			case 2: // or cut short
				lines[i] = lines[i][:rand.IntN(len(lines[i])+1)]
			case 3: // or without a value
				if k, _, ok := bytes.Cut(lines[i], []byte(":")); ok {
					lines[i] = append(bytes.Clone(k), ':')
				}
			case 4: // or with something else in it
				odd := []string{"-1", "99999999999999999999", "\x00", ";", "<", ">", "\"", ",", "@", "sip:", "%", "%zz", "[::1", "\t", " ", "=", ";tag=", strings.Repeat("9", 3000), "é", "\r", "\n"}
				at := rand.IntN(len(lines[i]) + 1)
				lines[i] = append(append(bytes.Clone(lines[i][:at]), odd[rand.IntN(len(odd))]...), lines[i][at:]...)
			case 5: // or with other bytes
				l := bytes.Clone(lines[i])
				for range 1 + rand.IntN(3) {
					if len(l) > 0 {
						l[rand.IntN(len(l))] = byte(rand.IntN(256))
					}
				}
				lines[i] = l
			case 6: // or in another place
				j := rand.IntN(len(lines))
				lines[i], lines[j] = lines[j], lines[i]
			case 7: // or a number is another one
				lines[i] = bytes.Map(func(r rune) rune {
					if r >= '0' && r <= '9' && rand.IntN(3) == 0 {
						return '0' + rune(rand.IntN(10))
					}
					return r
				}, lines[i])
			}
			b = bytes.Join(lines, []byte("\r\n"))
		}
		return b
	}
	var c net.Conn
	open := func() {
		if c != nil {
			_ = c.Close()
		}
		var err error
		if c, err = net.Dial("udp", e.Addr()); err != nil {
			t.Fatal(err)
		}
	}
	buf := make([]byte, 65536)
	n := 0
	for end := time.Now().Add(long); time.Now().Before(end); n++ {
		if n%20 == 0 {
			open()
		}
		id, tag := fmt.Sprint(rand.Int()), ""
		via := func() string { return fmt.Sprintf("%s;rport;branch=z9hG4bK%d", c.LocalAddr(), rand.Int()) }
		first := via()
		whole := rand.IntN(3) == 0 // so that a call begins, and what follows is broken
		invite := head("INVITE sip:me@"+e.Addr()+" SIP/2.0", first, "", id, 1, "INVITE", more, sound)
		if whole {
			_, _ = c.Write([]byte(head("INVITE sip:me@"+e.Addr()+" SIP/2.0", first, "", id, 1, "INVITE", "Supported: timer\r\n", peerSDP)))
			_ = c.SetReadDeadline(time.Now().Add(30 * time.Millisecond))
			for {
				k, err := c.Read(buf)
				if err != nil {
					break
				}
				if to := field(string(buf[:k]), "To"); len(to) > 0 && strings.Contains(to[0], "tag=") {
					tag = ";tag=" + strings.SplitN(to[0], ";tag=", 2)[1]
					break
				}
			}
		} else {
			_, _ = c.Write(breaks(invite))
		}
		for i, m := range []string{"ACK", "INFO", "UPDATE", "INVITE", "CANCEL", "BYE", "OPTIONS", "NOTIFY", "REGISTER"} {
			v := via()
			if m == "CANCEL" {
				v = first
			}
			_, _ = c.Write(breaks(head(m+" sip:me@"+e.Addr()+" SIP/2.0", v, tag, id, i+1, m, more, sound)))
		}
		for _, r := range []string{"100 Trying", "200 OK", "401 Unauthorized", "422 No"} {
			_, _ = c.Write(breaks(head("SIP/2.0 "+r, first, tag, id, 1, "INVITE", more, sound)))
		}
		time.Sleep(time.Millisecond) // the library remembers every request for half a minute
	}
	t.Log(n, "rounds")

	// A phone system that answers nonsense.
	w := newWire(t)
	go func() {
		b := make([]byte, 65536)
		for {
			k, from, err := w.c.ReadFrom(b)
			if err != nil {
				return
			}
			m := string(b[:k])
			if strings.HasPrefix(m, "SIP/2.0") || len(field(m, "Via")) == 0 {
				continue
			}
			for _, r := range []string{"180 Ringing", "401 Unauthorized", "407 Proxy", "422 No", "423 No", "200 OK"} {
				if rand.IntN(3) > 0 {
					continue
				}
				a := head("SIP/2.0 "+r, "X", ";tag=p", "X", 1, "X", more+"WWW-Authenticate: Digest realm=\"x\", nonce=\"y\", qop=\"auth\", algorithm=MD5\r\nMin-Expires: 60\r\nExpires: 60\r\n", sound)
				for h, v := range map[string]string{"Via": "SIP/2.0/UDP X", "Call-ID": "X", "CSeq": "1 X"} {
					a = strings.Replace(a, h+": "+v, h+": "+field(m, h)[0], 1)
				}
				_, _ = w.c.WriteTo(breaks(a), from)
			}
		}
	}()
	for end := time.Now().Add(long); time.Now().Before(end); {
		ctx, cancel := context.WithTimeout(t.Context(), 60*time.Millisecond)
		a := &Account{Server: w.addr(), User: "me", Password: "x"}
		seq := uint32(1)
		_, _, _, _ = e.registerOnce(ctx, a, "id", &seq, time.Minute)
		if call, err := e.Dial(ctx, a, "you", DialOptions{}); err == nil {
			go call.Hangup()
		}
		cancel()
	}
	if !heard(t, c, fmt.Sprintf(options, "100", "UDP", rand.Int())) {
		t.Error("nobody answers any more")
	}
}
