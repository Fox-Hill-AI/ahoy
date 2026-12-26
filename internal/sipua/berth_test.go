package sipua

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"math/big"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// names is a pretend name server. Like a real one, it starts with another address every time.
type names struct {
	mu    sync.Mutex
	hosts map[string][]string // name to addresses
	srv   map[string][]string // service to "name port"
	n     int
}

func newNames(t *testing.T, hosts, srv map[string][]string) *names {
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	d := &names{hosts: hosts, srv: srv}
	go func() {
		b := make([]byte, 1500)
		for {
			n, from, err := c.ReadFrom(b)
			if err != nil {
				return
			}
			var m dnsmessage.Message
			if m.Unpack(b[:n]) != nil {
				continue
			}
			d.answer(&m)
			if out, err := m.Pack(); err == nil {
				_, _ = c.WriteTo(out, from)
			}
		}
	}()
	was := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp4", c.LocalAddr().String())
	}}
	t.Cleanup(func() { net.DefaultResolver = was; c.Close() })
	return d
}

func (d *names) answer(m *dnsmessage.Message) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.n++
	q := m.Questions[0]
	name := strings.TrimSuffix(q.Name.String(), ".")
	turned := func(all []string) []string {
		if len(all) == 0 {
			return nil
		}
		i := d.n % len(all)
		return slices.Concat(all[i:], all[:i])
	}
	head := dnsmessage.ResourceHeader{Name: q.Name, Type: q.Type, Class: q.Class, TTL: 1}
	m.Response, m.Authoritative, m.Additionals = true, true, nil
	switch q.Type {
	case dnsmessage.TypeA:
		for _, a := range turned(d.hosts[name]) {
			m.Answers = append(m.Answers, dnsmessage.Resource{Header: head, Body: &dnsmessage.AResource{A: [4]byte(net.ParseIP(a).To4())}})
		}
	case dnsmessage.TypeSRV:
		for _, r := range turned(d.srv[name]) {
			var port uint16
			var host string
			fmt.Sscan(r, &host, &port)
			m.Answers = append(m.Answers, dnsmessage.Resource{Header: head, Body: &dnsmessage.SRVResource{Priority: 20, Port: port, Target: dnsmessage.MustNewName(host + ".")}})
		}
	}
	if len(d.hosts[name]) == 0 && len(d.srv[name]) == 0 {
		m.RCode = dnsmessage.RCodeNameError
	}
}

// one is one of the many servers behind a name. It knows only the nonces that it
// gave out itself, as the servers of big calling services do.
type one struct {
	c     net.PacketConn
	mu    sync.Mutex
	got   []string // the first words of what came in, in turn
	quiet bool
	seen  string // the last REGISTER with a password
	via   string // what it adds to the Via, for a phone behind a router
}

func newOne(t *testing.T, at string) *one {
	c, err := net.ListenPacket("udp4", at)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	o := &one{c: c}
	nonce := "of-" + strings.NewReplacer(".", "-", ":", "-").Replace(c.LocalAddr().String())
	go func() {
		b := make([]byte, 8192)
		for {
			n, from, err := c.ReadFrom(b)
			if err != nil {
				return
			}
			m := string(b[:n])
			word, _, _ := strings.Cut(m, " ")
			o.mu.Lock()
			if o.quiet {
				o.mu.Unlock()
				continue
			}
			o.got = append(o.got, word)
			ok := word == "OPTIONS" || strings.Contains(m, `nonce="`+nonce+`"`)
			if ok && word == "REGISTER" {
				o.seen = m
			}
			via := o.via
			o.mu.Unlock()
			switch line, h := "200 OK", []string{"Expires: 3600"}; {
			case word == "ACK":
			case ok && word == "INVITE":
				line, h = "486 Busy Here", nil
				fallthrough
			default:
				if !ok { // also when the password belongs to another server's question
					line, h = "401 Unauthorized", []string{`WWW-Authenticate: Digest realm="many", nonce="` + nonce + `", algorithm=MD5`}
				}
				r := response(m, line, "", h...)
				if via != "" {
					r = strings.Replace(r, ";rport", via, 1)
				}
				_, _ = c.WriteTo([]byte(r), from)
			}
		}
	}()
	return o
}

func (o *one) words() []string    { o.mu.Lock(); defer o.mu.Unlock(); return slices.Clone(o.got) }
func (o *one) hush(quiet bool)    { o.mu.Lock(); defer o.mu.Unlock(); o.quiet, o.got = quiet, nil }
func (o *one) port() string       { _, p, _ := net.SplitHostPort(o.c.LocalAddr().String()); return p }
func (o *one) registered() string { o.mu.Lock(); defer o.mu.Unlock(); return o.seen }

// used lists the servers that have got anything.
func used(all []*one) (l []int) {
	for i, o := range all {
		if len(o.words()) > 0 {
			l = append(l, i)
		}
	}
	return l
}

// signIn keeps an account registered until the test ends.
func signIn(t *testing.T, e *Endpoint, a *Account) chan RegState {
	ctx, cancel := context.WithCancel(context.Background())
	got, done := make(chan RegState, 50), make(chan struct{})
	go func() { defer close(done); e.Register(ctx, a, func(s RegState) { got <- s }) }()
	t.Cleanup(func() { cancel(); <-done })
	return got
}

func ready(t *testing.T, got chan RegState, fails int) {
	t.Helper()
	for late := time.After(15 * time.Second); ; {
		select {
		case s := <-got:
			if s.OK {
				return
			}
			if fails--; fails < 0 {
				t.Fatalf("%+v", s)
			}
		case <-late:
			t.Fatal("doesn't sign in")
		}
	}
}

// A big calling service has many servers under one name. The question for the
// password, the answer, the pings and the calls all have to go to the same one.
func TestStaysWithOneServer(t *testing.T) {
	first := newOne(t, "127.0.0.11:0")
	all := []*one{first, newOne(t, "127.0.0.12:"+first.port()), newOne(t, "127.0.0.13:"+first.port()), newOne(t, "127.0.0.14:"+first.port()), newOne(t, "127.0.0.15:"+first.port())}
	newNames(t, map[string][]string{"sip.many.example": {"127.0.0.11", "127.0.0.12", "127.0.0.13", "127.0.0.14", "127.0.0.15"}}, nil)
	e := newEP(t, Config{})
	e.pingEvery, e.pingWait = 30*time.Millisecond, 300*time.Millisecond
	a := &Account{Server: "sip.many.example:" + first.port(), User: "u", Password: "p"}
	got := signIn(t, e, a)
	ready(t, got, 0)
	time.Sleep(300 * time.Millisecond)
	for range 3 {
		if _, err := e.Dial(ctxT(t, 3*time.Second), a, "15055550142", DialOptions{}); err == nil || !strings.Contains(err.Error(), "486") {
			t.Fatal(err)
		}
	}
	u := used(all)
	if len(u) != 1 {
		t.Fatalf("%v of the servers got something", u)
	}
	w := all[u[0]].words()
	if n := len(slices.DeleteFunc(slices.Clone(w), func(s string) bool { return s != "REGISTER" })); n != 2 || !slices.Contains(w, "OPTIONS") {
		t.Fatal(w)
	}
	// This one goes away. The others take over, all with the same one again.
	all[u[0]].hush(true)
	ready(t, got, 1)
	for _, o := range all {
		if o != all[u[0]] {
			o.mu.Lock()
			o.got = slices.DeleteFunc(o.got, func(s string) bool { return s == "REGISTER" })
			o.mu.Unlock()
		}
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := e.Dial(ctxT(t, 3*time.Second), a, "15055550142", DialOptions{}); err == nil || !strings.Contains(err.Error(), "486") {
		t.Fatal(err)
	}
	if now := used(all); len(now) != 1 || now[0] == u[0] {
		t.Fatal(u, now)
	}
}

// Without a port in the settings, the service's own list of servers counts, with
// their ports. Some of them may not answer from here.
func TestListedServers(t *testing.T) {
	all := []*one{newOne(t, "127.0.0.21:0"), newOne(t, "127.0.0.22:0"), newOne(t, "127.0.0.23:0")}
	var list []string
	hosts := map[string][]string{"sip.many.example": {"127.0.0.24"}, "sip.plain.example": {"127.0.0.25", "127.0.0.26"}}
	for i, o := range all {
		name := fmt.Sprintf("bravo%d.many.example", i)
		hosts[name] = []string{fmt.Sprintf("127.0.0.%d", 21+i)}
		list = append(list, name+" "+o.port())
	}
	newNames(t, hosts, map[string][]string{"_sip._udp.sip.many.example": list, "_sip._udp.sip.wrong.example": {"nowhere.example 5060"}})
	ctx := ctxT(t, 10*time.Second)
	l := Servers(ctx, "Sip.Many.example", "udp")
	if len(l) != 4 || l[1] != "127.0.0.24:5060" || !slices.Contains(l, all[2].c.LocalAddr().String()) {
		t.Fatal(l)
	}
	if l := Servers(ctx, "sip.many.example:5070", "udp"); !slices.Equal(l, []string{"127.0.0.24:5070"}) {
		t.Fatal(l)
	}
	if l := Servers(ctx, "sip.plain.example", "tls"); len(l) != 2 || !slices.Contains(l, "127.0.0.25:5061") {
		t.Fatal(l)
	}
	if l := Servers(ctx, "sip.wrong.example", "udp"); len(l) != 0 {
		t.Fatal(l)
	}
	if l := Servers(ctx, "192.0.2.9", "udp"); !slices.Equal(l, []string{"192.0.2.9:5060"}) {
		t.Fatal(l)
	}
	e := newEP(t, Config{})
	a := &Account{Server: "sip.many.example", User: "u", Password: "p"}
	for i := range 6 { // only the second of the three answers
		e.Settle(ctx, a, i > 0)
		if b := e.berths["sip.many.example:5060"]; b.at == all[1].c.LocalAddr().String() {
			break
		} else if i == 5 {
			t.Fatal("never comes to it")
		}
	}
	ready(t, signIn(t, e, a), 0)
	if u := used(all); !slices.Equal(u, []int{1}) {
		t.Fatal(u)
	}
	if e.Settle(ctx, a, false); e.berths["sip.many.example:5060"].at != all[1].c.LocalAddr().String() {
		t.Fatal("goes elsewhere although this one answers")
	}
}

// The certificate has to be for the name in the settings, although the connection goes to an address.
func TestCertificateOfTheName(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	like := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"sip.many.example"}, NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, like, like, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	ln, err := tls.Listen("tcp4", "127.0.0.31:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				b := make([]byte, 8192)
				for {
					n, err := c.Read(b)
					if err != nil {
						return
					}
					if m := string(b[:n]); strings.Contains(m, "CSeq") {
						_, _ = c.Write([]byte(response(m, "200 OK", "", "Expires: 3600")))
					}
				}
			}()
		}
	}()
	newNames(t, map[string][]string{"sip.many.example": {"127.0.0.31"}, "sip.other.example": {"127.0.0.31"}}, nil)
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	for host, good := range map[string]bool{"sip.many.example": true, "sip.other.example": false} {
		e := newEP(t, Config{TLS: &tls.Config{RootCAs: roots}})
		s := <-signIn(t, e, &Account{Server: host + ":" + port, Transport: "tls", User: "u", Password: "p"})
		if s.OK != good || !good && !strings.Contains(s.Err.Error(), "x509") {
			t.Errorf("%s: %+v", host, s)
		}
	}
}

// Behind a router, the server first hears of an address that it can't reach. It
// has to forget that one, or it sends every call twice.
func TestForgetsTheOldAddress(t *testing.T) {
	e, o := newEP(t, Config{}), newOne(t, "127.0.0.1:0")
	o.via = ";received=203.0.113.7;rport=40321"
	a := &Account{Server: o.c.LocalAddr().String(), User: "u", Password: "p"}
	got := signIn(t, e, a)
	ready(t, got, 0)
	c := field(o.registered(), "Contact")
	if len(c) != 1 || !strings.Contains(c[0], "@203.0.113.7:40321") {
		t.Fatal(c) // the question for the password has told it the right one already
	}
	o.mu.Lock()
	o.via = ";received=203.0.113.7;rport=40322" // the router has started again
	o.mu.Unlock()
	if moved, err := e.Ping(ctxT(t, 3*time.Second), a); err != nil || !moved {
		t.Fatal(moved, err)
	}
	cseq := uint32(100)
	if _, _, moved, err := e.registerOnce(ctxT(t, 3*time.Second), a, "again", &cseq, time.Hour); err != nil || moved {
		t.Fatal(moved, err)
	}
	c = field(o.registered(), "Contact")
	if len(c) != 2 || !strings.Contains(c[0], "@203.0.113.7:40322") || !strings.Contains(c[1], "@203.0.113.7:40321") || !strings.HasSuffix(c[1], ">;expires=0") {
		t.Fatal(c)
	}
}

// A server that knows two addresses of ours sends a call to both.
func TestTheSameCallTwice(t *testing.T) {
	calls := make(chan *Call, 5)
	e, w := newEP(t, Config{OnCall: func(c *Call) { calls <- c }, Known: func(string) bool { return true }}), newWire(t)
	to, _ := net.ResolveUDPAddr("udp4", e.Addr())
	send := func(branch string, seq int) {
		fmt.Fprintf(wireTo{w.c, to}, "INVITE sip:me@%s SIP/2.0\r\nVia: SIP/2.0/UDP %s;rport;branch=z9hG4bK%s\r\nFrom: <sip:oma@x>;tag=1\r\nTo: <sip:me@y>\r\nCall-ID: twice\r\nCSeq: %d INVITE\r\nContact: <sip:oma@%s>\r\nContent-Type: application/sdp\r\nContent-Length: %d\r\n\r\n%s",
			e.Addr(), w.addr(), branch, seq, w.addr(), len(peerSDP), peerSDP)
	}
	send("a", 1)
	c := <-calls
	send("b", 1)
	if m := w.want("482"); !strings.Contains(field(m, "Via")[0], "z9hG4bKb") {
		t.Fatal(m)
	}
	c.Reject(486, "Busy Here")
	w.want("486")
	send("c", 1) // the first one is over
	select {
	case c = <-calls:
		c.Reject(486, "Busy Here")
	case <-time.After(3 * time.Second):
		t.Fatal("doesn't ring")
	}
}

// A call that has come through many servers brings all their names, and the answer has to repeat them.
func TestThroughManyServers(t *testing.T) {
	calls := make(chan *Call, 1)
	e, w := newEP(t, Config{OnCall: func(c *Call) { calls <- c }, Known: func(string) bool { return true }}), newWire(t)
	to, _ := net.ResolveUDPAddr("udp4", e.Addr())
	way, back := "", ""
	for i := range 8 {
		way += fmt.Sprintf("Via: SIP/2.0/UDP proxy%d.many.example:5080;branch=z9hG4bK%d.%s\r\n", i, i, strings.Repeat("a", 40))
		back += fmt.Sprintf("Record-Route: <sip:%s;lr;ftag=%s%d>\r\n", w.addr(), strings.Repeat("b", 40), i)
	}
	send := func(m, tag, body string) {
		fmt.Fprintf(wireTo{w.c, to}, "%s sip:me@%s SIP/2.0\r\nVia: SIP/2.0/UDP %s;rport;branch=z9hG4bK%s\r\n%s%sFrom: <sip:oma@x>;tag=1\r\nTo: <sip:me@y>%s\r\nCall-ID: far\r\nCSeq: 1 %s\r\nContact: <sip:oma@%s>\r\nContent-Type: application/sdp\r\nContent-Length: %d\r\n\r\n%s",
			m, e.Addr(), w.addr(), m, way, back, tag, m, w.addr(), len(body), body)
	}
	send("INVITE", "", peerSDP)
	c := <-calls
	res := make(chan error, 1)
	go func() { res <- c.Answer() }()
	m := w.want("200 OK")
	if len(m) < 1500 || len(field(m, "Via")) != 9 || len(field(m, "Record-Route")) != 8 {
		t.Fatal(len(m), m)
	}
	send("ACK", ";tag="+strings.SplitN(field(m, "To")[0], ";tag=", 2)[1], "")
	if err := <-res; err != nil {
		t.Fatal(err)
	}
	go c.Hangup()
	w.reply(w.want("BYE"), "200 OK", "")
	<-c.Done()
}

type wireTo struct {
	c  net.PacketConn
	to net.Addr
}

func (w wireTo) Write(b []byte) (int, error) { return w.c.WriteTo(b, w.to) }
