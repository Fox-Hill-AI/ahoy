package sipua

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

// wire is a hand-driven SIP peer on a raw UDP socket, for the cases a healthy PBX never shows.
type wire struct {
	t  *testing.T
	c  net.PacketConn
	to net.Addr
}

func newWire(t *testing.T) *wire {
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return &wire{t: t, c: c}
}
func (w *wire) addr() string { return w.c.LocalAddr().String() }

// want reads until a message whose first line contains s arrives.
func (w *wire) want(s string) string {
	w.t.Helper()
	b := make([]byte, 8192)
	w.c.SetReadDeadline(time.Now().Add(6 * time.Second))
	for {
		n, a, err := w.c.ReadFrom(b)
		if err != nil {
			w.t.Fatalf("waiting for %s: %v", s, err)
		}
		w.to = a
		if m := string(b[:n]); strings.Contains(strings.SplitN(m, "\r\n", 2)[0], s) {
			return m
		}
	}
}

func field(m, name string) (all []string) {
	for l := range strings.SplitSeq(m, "\r\n") {
		if l == "" {
			break
		}
		if k, v, ok := strings.Cut(l, ":"); ok && strings.EqualFold(k, name) {
			all = append(all, strings.TrimSpace(v))
		}
	}
	return all
}

func (w *wire) reply(req, line, body string, hdr ...string) {
	w.c.WriteTo([]byte(response(req, line, body, hdr...)), w.to)
}

func response(req, line, body string, hdr ...string) string {
	var b strings.Builder
	b.WriteString("SIP/2.0 " + line + "\r\n")
	for _, v := range field(req, "Via") {
		b.WriteString("Via: " + v + "\r\n")
	}
	to := field(req, "To")[0]
	if !strings.Contains(to, ";tag=") && !strings.HasPrefix(line, "100") {
		to += ";tag=peer"
	}
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %s\r\n", field(req, "From")[0], to, field(req, "Call-ID")[0], field(req, "CSeq")[0])
	for _, h := range hdr {
		b.WriteString(h + "\r\n")
	}
	if body != "" {
		b.WriteString("Content-Type: application/sdp\r\n")
	}
	fmt.Fprintf(&b, "Content-Length: %d\r\n\r\n%s", len(body), body)
	return b.String()
}

const peerSDP = "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\nm=audio 40000 RTP/AVP 0 101\r\na=rtpmap:101 telephone-event/8000\r\n"

type dialed struct {
	c   *Call
	err error
}

func (w *wire) dial(e *Endpoint, ctx context.Context, o DialOptions) chan dialed {
	ch := make(chan dialed, 1)
	go func() {
		c, err := e.Dial(ctx, &Account{Server: w.addr(), User: "me", Password: "x"}, "you", o)
		ch <- dialed{c, err}
	}()
	return ch
}

func TestWireRoutingAndTargetRefresh(t *testing.T) {
	e, w := newEP(t, Config{}), newWire(t)
	n := 0
	ch := w.dial(e, context.Background(), DialOptions{OnProgress: func(int, bool) { n++ }})
	inv := w.want("INVITE")
	w.reply(inv, "422 Session Interval Too Small", "", "Min-SE: 3600")
	w.want("ACK")
	inv = w.want("INVITE")
	if se := field(inv, "Session-Expires"); len(se) != 1 || se[0] != "3600" {
		t.Fatal(se)
	}
	for range 13 { // sipgo's own dialog type gives up here
		w.reply(inv, "183 Session Progress", peerSDP)
		time.Sleep(3 * time.Millisecond) // sipgo handles every datagram on its own goroutine: back to back they overtake each other
	}
	ok := func() {
		w.reply(inv, "200 OK", peerSDP, "Contact: <sip:you@"+w.addr()+";x=1>",
			"Record-Route: <sip:far.example;lr>", "Record-Route: <sip:"+w.addr()+";lr>")
	}
	ok()
	ack := w.want("ACK")
	if r := field(ack, "Route"); len(r) != 2 || !strings.Contains(r[0], w.addr()) || !strings.Contains(r[1], "far.example") {
		t.Fatal(r)
	}
	if !strings.HasPrefix(ack, "ACK sip:you@"+w.addr()+";x=1 ") {
		t.Fatal(ack)
	}
	ok() // our ACK "got lost"
	w.want("ACK")
	d := <-ch
	if d.err != nil || n < 11 {
		t.Fatal(d.err, n)
	}
	// the peer moves to another contact and puts us on hold
	held := make(chan bool, 2)
	d.c.OnHold(func(h bool) { held <- h })
	from, to := field(inv, "From")[0], field(ack, "To")[0]
	req := func(m string, seq int, body string) {
		s := fmt.Sprintf("%s sip:me@%s SIP/2.0\r\nVia: SIP/2.0/UDP %s;rport;branch=z9hG4bK%s%d\r\nFrom: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %d %s\r\nContact: <sip:moved@%s>\r\nContent-Type: application/sdp\r\nContent-Length: %d\r\n\r\n%s",
			m, e.Addr(), w.addr(), m, seq, to, from, field(inv, "Call-ID")[0], seq, m, w.addr(), len(body), body)
		w.c.WriteTo([]byte(s), w.to)
	}
	req("INVITE", 7, peerSDP+"a=sendonly\r\n")
	res := w.want("200 OK")
	if !strings.Contains(res, "a=recvonly") {
		t.Fatal(res)
	}
	res = w.want("200 OK") // repeated because we sent no ACK yet
	req("ACK", 7, "")
	if !<-held {
		t.Fatal("not held")
	}
	req("UPDATE", 8, peerSDP) // resume with UPDATE, as 3CX and Telnyx may
	if res = w.want("200 OK"); !strings.Contains(res, "a=sendrecv") || <-held {
		t.Fatal(res)
	}
	go d.c.Hangup()
	bye := w.want("BYE")
	if !strings.HasPrefix(bye, "BYE sip:moved@") || len(field(bye, "Route")) != 2 {
		t.Fatal(bye)
	}
	w.reply(bye, "200 OK", "")
	<-d.c.Done()
}

func TestWireCancelRaces(t *testing.T) {
	e, w := newEP(t, Config{}), newWire(t)
	ctx, cancel := context.WithCancel(context.Background())
	ch := w.dial(e, ctx, DialOptions{})
	inv := w.want("INVITE")
	cancel()
	time.Sleep(100 * time.Millisecond)
	w.reply(inv, "180 Ringing", "")
	cn := w.want("CANCEL") // only now is it allowed
	if field(cn, "CSeq")[0] != strings.Replace(field(inv, "CSeq")[0], "INVITE", "CANCEL", 1) || field(cn, "Via")[0] != field(inv, "Via")[0] {
		t.Fatal(cn)
	}
	w.reply(cn, "200 OK", "")
	w.reply(inv, "200 OK", peerSDP, "Contact: <sip:you@"+w.addr()+">") // but they had already picked up
	w.want("ACK")
	w.reply(w.want("BYE"), "200 OK", "")
	if d := <-ch; !errors.Is(d.err, context.Canceled) {
		t.Fatal(d.err)
	}
}

func TestWireInboundOddities(t *testing.T) {
	calls := make(chan *Call, 1)
	e, w := newEP(t, Config{OnCall: func(c *Call) { calls <- c }, Known: func(string) bool { return true }}), newWire(t)
	to, _ := net.ResolveUDPAddr("udp4", e.Addr())
	send := func(m, id string, tag, body string, hdr ...string) {
		s := fmt.Sprintf("%s sip:me@%s SIP/2.0\r\nVia: SIP/2.0/UDP %s;rport;branch=z9hG4bK%s%s\r\nFrom: \"Oma\" <sip:oma@x>;tag=1\r\nTo: <sip:me@y>%s\r\nCall-ID: %s\r\nCSeq: 1 %s\r\nContact: <sip:oma@%s>\r\n%sContent-Length: %d\r\n\r\n%s",
			m, e.Addr(), w.addr(), id, m, tag, id, m, w.addr(), strings.Join(append(hdr, ""), "\r\n"), len(body), body)
		w.c.WriteTo([]byte(s), to)
	}
	send("INVITE", "prack", "", peerSDP, "Require: 100rel")
	if m := w.want("420"); field(m, "Unsupported")[0] != "100rel" {
		t.Fatal(m)
	}
	send("INVITE", "video", "", strings.Replace(peerSDP, "RTP/AVP 0 101", "RTP/AVP 18 9", 1))
	w.want("488")
	send("INVITE", "short", "", peerSDP, "Supported: timer", "Session-Expires: 30")
	if m := w.want("422"); field(m, "Min-SE")[0] != "90" {
		t.Fatal(m)
	}
	// an offer with video first, and rtpmap-less mu-law
	send("INVITE", "multi", "", strings.Replace(peerSDP, "m=audio", "m=video 5000 RTP/AVP 96\r\na=sendonly\r\nm=audio", 1))
	c := <-calls
	go c.Answer()
	m := w.want("200 OK")
	if !strings.Contains(m, "m=video 0 RTP/AVP 96\r\nm=audio") || c.FromName != "Oma" {
		t.Fatal(m)
	}
	tag := ";tag=" + strings.SplitN(field(m, "To")[0], ";tag=", 2)[1]
	send("ACK", "multi", tag, "")
	time.Sleep(50 * time.Millisecond)
	go c.Hangup()
	w.reply(w.want("BYE"), "200 OK", "")
	<-c.Done()
	// delayed offer: no SDP in the INVITE, the answer comes with the ACK
	send("INVITE", "late", "", "")
	c = <-calls
	res := make(chan error, 1)
	go func() { res <- c.Answer() }()
	m = w.want("200 OK")
	tag = ";tag=" + strings.SplitN(field(m, "To")[0], ";tag=", 2)[1]
	send("ACK", "late", tag, peerSDP, "Content-Type: application/sdp")
	if err := <-res; err != nil || c.Media.Remote() != "127.0.0.1:40000" {
		t.Fatal(err, c.Media.Remote())
	}
	go c.Hangup()
	w.reply(w.want("BYE"), "200 OK", "")
	// an unknown dialog
	send("BYE", "ghost", ";tag=zz", "")
	w.want("481")
}
