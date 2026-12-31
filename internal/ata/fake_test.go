package ata

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pion/rtp"
)

// fake is a phone adapter with a phone on it, written from the SIP standard and not from our own code, so that a
// mistake on one side shows. A hand lifts the handset, dials and hangs up; everything else is the adapter's work.
type fake struct {
	t          *testing.T
	user, pass string
	box        netip.AddrPort
	sip, rtp   *net.UDPConn
	number     string // dialed by itself on lift

	mu     sync.Mutex
	seq    int
	wait   map[string]chan string // by branch
	call   *fakeCall
	bell   string // caller shown and ring pattern while it rings
	rang   int
	heard  []byte // sound in the earpiece
	mute   bool   // answers nothing, like a pulled plug
	silent bool   // sends no sound
	noRing bool   // answers a ring with nothing but "trying"
	info   bool   // sends digits as messages
	bare   bool   // leaves out where it wants to be asked
	junk   bool   // sends nonsense, so the box may know it by a spoiled name
	ts     uint32
	hook   func(m string) bool // sees every request first, and says if it has dealt with it
}

type fakeCall struct {
	id, local, remote string // Call-ID and tags
	to                string // where requests go
	media             netip.AddrPort
	invite            string // their INVITE while it rings
	up                bool
	stop              chan struct{}
}

func newFake(t *testing.T, box netip.AddrPort, p Port) *fake {
	t.Helper()
	return newFakeAt(t, netip.MustParseAddr("127.0.0.1"), box, p)
}

func newFakeAt(t *testing.T, at netip.Addr, box netip.AddrPort, p Port) *fake {
	t.Helper()
	open := func() *net.UDPConn {
		c, err := net.ListenUDP("udp", &net.UDPAddr{IP: at.AsSlice()})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	f := &fake{t: t, user: p.User, pass: p.Password, box: box, sip: open(), rtp: open(), wait: map[string]chan string{}, seq: 10, number: liftNumber}
	go f.listen()
	go f.listenSound()
	t.Cleanup(func() { f.sip.Close(); f.rtp.Close() })
	return f
}

func head(m, name string) string {
	r := regexp.MustCompile(`(?im)^` + name + `\s*:\s*(.*?)\r?$`).FindStringSubmatch(m)
	if r == nil {
		return ""
	}
	return r[1]
}

func tagOf(h string) string {
	if r := regexp.MustCompile(`;tag=([^;>\s]+)`).FindStringSubmatch(h); r != nil {
		return r[1]
	}
	return ""
}

func (f *fake) me() string { return f.sip.LocalAddr().String() }
func (f *fake) sdp() string {
	a := f.rtp.LocalAddr().(*net.UDPAddr)
	return fmt.Sprintf("v=0\r\no=%[1]s 8000 8000 IN IP4 %[3]s\r\ns=SIP Call\r\nc=IN IP4 %[3]s\r\nt=0 0\r\nm=audio %[2]d RTP/AVP 0 101\r\na=sendrecv\r\na=rtpmap:0 PCMU/8000\r\na=ptime:20\r\na=rtpmap:101 telephone-event/8000\r\na=fmtp:101 0-15\r\n", f.user, a.Port, a.IP)
}

func (f *fake) write(s string) { f.sip.WriteToUDPAddrPort([]byte(s), f.box) }

// request sends one request and returns the final answer, or "" if none comes.
func (f *fake) request(method, uri, from, to, id string, cseq int, extra, body string) string {
	branch := fmt.Sprintf("z9hG4bK%d", rand.Uint64())
	ch := make(chan string, 10)
	f.mu.Lock()
	f.wait[branch] = ch
	f.mu.Unlock()
	m := fmt.Sprintf("%s %s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=%s;rport\r\nFrom: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %d %s\r\nContact: <sip:%s@%s;ob>\r\nMax-Forwards: 70\r\nUser-Agent: Fake 1.0\r\n%sContent-Length: %d\r\n\r\n%s",
		method, uri, f.me(), branch, from, to, id, cseq, method, f.user, f.me(), extra, len(body), body)
	for i := range 4 {
		f.write(m)
		select {
		case r := <-ch:
			for strings.HasPrefix(r, "SIP/2.0 1") {
				r = <-ch
			}
			return r
		case <-time.After(time.Duration(100<<i) * time.Millisecond):
		}
	}
	return ""
}

func hash(s string) string { h := md5.Sum([]byte(s)); return hex.EncodeToString(h[:]) }

func (f *fake) auth(res, method, uri, pass string) string {
	ch := head(res, "WWW-Authenticate")
	get := func(k string) string {
		r := regexp.MustCompile(k + `="?([^",]+)`).FindStringSubmatch(ch)
		if r == nil {
			return ""
		}
		return r[1]
	}
	ha := hash(f.user + ":" + get("realm") + ":" + pass)
	r := hash(ha + ":" + get("nonce") + ":00000001:abcd:auth:" + hash(method+":"+uri))
	return fmt.Sprintf("Authorization: Digest username=\"%s\", realm=\"%s\", nonce=\"%s\", uri=\"%s\", qop=auth, nc=00000001, cnonce=\"abcd\", response=\"%s\", algorithm=MD5\r\n", f.user, get("realm"), get("nonce"), uri, r)
}

func (f *fake) register(expires int) string {
	uri := "sip:" + f.box.Addr().String()
	aor := fmt.Sprintf("<sip:%s@%s>", f.user, f.box.Addr())
	id := strconv.FormatUint(rand.Uint64(), 36)
	x := fmt.Sprintf("Expires: %d\r\n", expires)
	res := f.request("REGISTER", uri, aor+";tag=r1", aor, id, 1, x, "")
	if strings.HasPrefix(res, "SIP/2.0 401") {
		res = f.request("REGISTER", uri, aor+";tag=r1", aor, id, 2, x+f.auth(res, "REGISTER", uri, f.pass), "")
	}
	line, _, _ := strings.Cut(res, "\r\n")
	return line
}

// lift takes the handset off the hook: it answers a ring, or calls the box at once.
func (f *fake) lift() string {
	f.mu.Lock()
	c := f.call
	if c != nil && c.invite != "" {
		inv := c.invite
		c.invite, c.up, f.bell = "", true, ""
		c.stop = make(chan struct{})
		f.mu.Unlock()
		f.answer(inv, "200 OK", c.local, "Content-Type: application/sdp\r\n", f.sdp())
		go f.speak(c)
		return "200"
	}
	f.mu.Unlock()
	uri := "sip:" + f.number + "@" + f.box.Addr().String()
	id, tag := strconv.FormatUint(rand.Uint64(), 36), strconv.FormatUint(rand.Uint64(), 36)
	from := fmt.Sprintf("<sip:%s@%s>;tag=%s", f.user, f.box.Addr(), tag)
	x := "Content-Type: application/sdp\r\nAllow: INVITE, ACK, OPTIONS, CANCEL, BYE, INFO, UPDATE\r\n"
	res := f.request("INVITE", uri, from, "<"+uri+">", id, 1, x, f.sdp())
	if strings.HasPrefix(res, "SIP/2.0 401") {
		f.ack(uri, from, head(res, "To"), id, 1)
		res = f.request("INVITE", uri, from, "<"+uri+">", id, 2, x+f.auth(res, "INVITE", uri, f.pass), f.sdp())
	}
	if !strings.HasPrefix(res, "SIP/2.0 200") {
		line, _, _ := strings.Cut(res, "\r\n")
		return line
	}
	c = &fakeCall{id: id, local: tag, remote: tagOf(head(res, "To")), to: strings.Trim(head(res, "Contact"), "<>"), up: true, stop: make(chan struct{})}
	c.media = mediaOf(res)
	f.ack(c.to, from, head(res, "To"), id, 2)
	f.mu.Lock()
	f.call, f.seq, f.heard = c, 2, nil
	f.mu.Unlock()
	go f.speak(c)
	return "200"
}

func mediaOf(m string) netip.AddrPort {
	p := regexp.MustCompile(`m=audio (\d+)`).FindStringSubmatch(m)
	a := regexp.MustCompile(`c=IN IP4 (\S+)`).FindStringSubmatch(m)
	if p == nil || a == nil {
		return netip.AddrPort{}
	}
	return netip.MustParseAddrPort(a[1] + ":" + p[1])
}

func (f *fake) ack(uri, from, to, id string, cseq int) {
	f.write(fmt.Sprintf("ACK %s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=z9hG4bK%d;rport\r\nFrom: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %d ACK\r\nMax-Forwards: 70\r\nContent-Length: 0\r\n\r\n",
		uri, f.me(), rand.Uint64(), from, to, id, cseq))
}

// inside sends a request within the running call.
func (f *fake) inside(method, extra, body string) string {
	f.mu.Lock()
	c := f.call
	if c == nil {
		f.mu.Unlock()
		return "no call"
	}
	f.seq++
	n := f.seq
	f.mu.Unlock()
	b := f.box.Addr()
	res := f.request(method, c.to, fmt.Sprintf("<sip:%s@%s>;tag=%s", f.user, b, c.local), fmt.Sprintf("<sip:0@%s>;tag=%s", b, c.remote), c.id, n, extra, body)
	line, _, _ := strings.Cut(res, "\r\n")
	return line
}

func (f *fake) hang() string {
	r := f.inside("BYE", "", "")
	f.over()
	return r
}

func (f *fake) over() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.call != nil && f.call.up {
		close(f.call.stop)
	}
	f.call, f.bell = nil, ""
}

// speak sends a frame every 20 ms. Its bytes count up, so a test can see order and gaps.
func (f *fake) speak(c *fakeCall) {
	ssrc, seq := rand.Uint32(), uint16(65500)
	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	for n := byte(0); ; n++ {
		select {
		case <-c.stop:
			return
		case <-t.C:
		}
		f.mu.Lock()
		f.ts += 160
		ts, quiet := f.ts, f.silent || f.mute
		f.mu.Unlock()
		if quiet {
			continue
		}
		b := make([]byte, 160)
		for i := range b {
			b[i] = n
		}
		f.packet(c, rtp.Header{Version: 2, PayloadType: 0, SequenceNumber: seq, Timestamp: ts, SSRC: ssrc}, b)
		seq++
	}
}

func (f *fake) packet(c *fakeCall, h rtp.Header, b []byte) {
	raw, _ := (&rtp.Packet{Header: h, Payload: b}).Marshal()
	f.rtp.WriteToUDPAddrPort(raw, c.media)
}

// dial presses one key, or lets the rotary dial run back: the adapter reports both the same way.
func (f *fake) dial(d byte) {
	f.mu.Lock()
	c, info := f.call, f.info
	f.ts += 800
	ts := f.ts
	f.mu.Unlock()
	if info {
		f.inside("INFO", "Content-Type: application/dtmf-relay\r\n", fmt.Sprintf("Signal=%c\r\nDuration=100\r\n", d))
		return
	}
	e := byte(strings.IndexByte("0123456789*#", d))
	for i := range 8 {
		end := byte(0)
		if i >= 5 {
			end = 0x80 // the last packet is sent three times
		}
		n := min(i, 5) * 160
		f.packet(c, rtp.Header{Version: 2, Marker: i == 0, PayloadType: 101, SequenceNumber: uint16(i), Timestamp: ts, SSRC: 7}, []byte{e, end | 10, byte(n >> 8), byte(n)})
	}
}

func (f *fake) listenSound() {
	buf := make([]byte, 2048)
	for {
		n, _, err := f.rtp.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		var p rtp.Packet
		if p.Unmarshal(buf[:n]) == nil && p.PayloadType == 0 {
			f.mu.Lock()
			f.heard = append(f.heard, p.Payload...)
			f.mu.Unlock()
		}
	}
}

func (f *fake) answer(req, status, tag, extra, body string) {
	to := head(req, "To")
	if tag != "" && tagOf(to) == "" {
		to += ";tag=" + tag
	}
	var bare bool
	f.get(func() { bare = f.bare })
	if !bare {
		extra += fmt.Sprintf("Contact: <sip:%s@%s>\r\n", f.user, f.me())
	}
	f.write(fmt.Sprintf("SIP/2.0 %s\r\nVia: %s\r\nFrom: %s\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %s\r\n%sContent-Length: %d\r\n\r\n%s",
		status, head(req, "Via"), head(req, "From"), to, head(req, "Call-ID"), head(req, "CSeq"), extra, len(body), body))
}

func (f *fake) listen() {
	buf := make([]byte, 8192)
	for {
		n, _, err := f.sip.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		m := string(buf[:n])
		f.mu.Lock()
		mute := f.mute
		f.mu.Unlock()
		if mute {
			continue
		}
		if strings.HasPrefix(m, "SIP/2.0 ") {
			r := regexp.MustCompile(`branch=([^;\s]+)`).FindStringSubmatch(head(m, "Via"))
			if r == nil {
				continue // the answer to a message that was broken itself
			}
			f.mu.Lock()
			ch := f.wait[r[1]]
			f.mu.Unlock()
			if ch != nil {
				select {
				case ch <- m:
				default:
				}
			}
			continue
		}
		f.serve(m)
	}
}

func (f *fake) serve(m string) {
	method, _, _ := strings.Cut(m, " ")
	f.mu.Lock()
	c, hook, junk := f.call, f.hook, f.junk
	same := c != nil && c.id == head(m, "Call-ID")
	f.mu.Unlock()
	if hook != nil && hook(m) {
		return
	}
	switch method {
	case "INVITE":
		if same {
			return // sent again
		}
		if c != nil {
			f.answer(m, "486 Busy Here", "b1", "", "")
			return
		}
		if to := fmt.Sprintf("INVITE sip:%s@%s;ob SIP/2.0\r\n", f.user, f.me()); !junk && !strings.HasPrefix(m, to) {
			f.t.Errorf("the ring is not for the address we gave: %.60q", m)
		}
		tag := strconv.FormatUint(rand.Uint64(), 36)
		f.mu.Lock()
		if f.noRing {
			f.mu.Unlock()
			f.answer(m, "100 Trying", "", "", "")
			return
		}
		f.call = &fakeCall{id: head(m, "Call-ID"), local: tag, remote: tagOf(head(m, "From")), to: strings.Trim(head(m, "Contact"), "<>"), media: mediaOf(m), invite: m}
		f.bell = head(m, "From") + " " + head(m, "Alert-Info")
		f.rang++
		f.seq, f.heard = 100, nil
		f.mu.Unlock()
		f.answer(m, "100 Trying", "", "", "") // only now: a CANCEL may follow at once, and has to find the call
		f.answer(m, "180 Ringing", tag, "", "")
	case "CANCEL":
		if !same {
			f.answer(m, "481 Call/Transaction Does Not Exist", "c1", "", "")
			return
		}
		f.answer(m, "200 OK", "c1", "", "")
		if c.invite != "" {
			f.answer(c.invite, "487 Request Terminated", c.local, "", "")
			f.over()
		}
	case "BYE":
		if same {
			f.over()
		}
		f.answer(m, "200 OK", "", "", "")
	case "OPTIONS":
		f.answer(m, "200 OK", "o1", "", "")
	case "UPDATE":
		if same {
			f.answer(m, "200 OK", "", "", "")
		} else {
			f.answer(m, "481 Call/Transaction Does Not Exist", "", "", "")
		}
	}
}

func (f *fake) get(g func()) { f.mu.Lock(); defer f.mu.Unlock(); g() }
