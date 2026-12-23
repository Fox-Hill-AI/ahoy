package sipua

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// How the PBX reacts to our keepalive OPTIONS, and how big our INVITEs are.
func TestPingAndSizes(t *testing.T) {
	e := newEP(t, Config{})
	a := acct("101")
	register(t, e, a)
	before := len(ast("log"))
	if _, err := e.Ping(ctxT(t, 3*time.Second), a); err != nil {
		t.Fatal(err)
	}
	t.Log("log after ping: ", ast("log")[before:])
	w := newWire(t)
	b := acct("101")
	b.SRTP, b.Server = true, w.addr()
	go e.Dial(ctxT(t, time.Second), b, "+15551234567", DialOptions{})
	m := w.want("INVITE")
	w.reply(m, "407 Proxy Authentication Required", "", `Proxy-Authenticate: Digest realm="sip.example.com", nonce="`+strings.Repeat("a", 60)+`", algorithm=SHA-256, qop="auth"`)
	w.want("ACK")
	m = w.want("INVITE")
	t.Logf("INVITE with SRTP and SHA-256 answer: %d bytes (sipgo refuses UDP above 1300)\n%s", len(m), m)
	w.reply(m, "486 Busy Here", "")
}

func TestPBXRestart(t *testing.T) {
	if testing.Short() {
		t.Skip("takes 35 s")
	}
	e := newEP(t, Config{})
	ctx, cancel := context.WithCancel(context.Background())
	state := make(chan RegState, 20)
	var loops sync.WaitGroup
	defer func() { cancel(); loops.Wait() }() // Register unregisters before it returns
	for _, tr := range []string{"tcp", "udp"} {
		a := acct("101")
		a.Transport = tr
		loops.Go(func() { e.Register(ctx, a, func(s RegState) { state <- s }) })
		if s := <-state; !s.OK {
			t.Fatal(s)
		}
		if tr == "tcp" {
			ast("stop")
			if err := startPBX(); err != nil {
				t.Fatal(err)
			}
			t0 := time.Now()
			s := <-state
			t.Logf("%s: %+v after %v", tr, s, time.Since(t0).Round(time.Second))
			if !s.OK || !strings.Contains(ast("cli", "pjsip show contacts"), "Avail") {
				t.Fatal("not back")
			}
		}
	}
}

func TestIntervalTooBrief(t *testing.T) { // Twilio wants at least 600 s
	e, w := newEP(t, Config{}), newWire(t)
	a := &Account{Server: w.addr(), User: "u", Password: "p", Expires: time.Minute}
	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan RegState, 1)
	go e.Register(ctx, a, func(s RegState) { got <- s })
	w.reply(w.want("REGISTER"), "423 Interval Too Brief", "", "Min-Expires: 600")
	m := w.want("REGISTER")
	if field(m, "Expires")[0] != "600" {
		t.Fatal(m)
	}
	// two phones on one extension: only our contact's time counts
	w.reply(m, "200 OK", "", "Contact: <sip:other@10.0.0.9>;expires=55", "Contact: "+strings.Split(field(m, "Contact")[0], ";")[0]+";expires=599")
	if s := <-got; !s.OK || s.Expires != 599*time.Second {
		t.Fatalf("%+v", s)
	}
	cancel()
	m = w.want("REGISTER")
	if !strings.Contains(field(m, "Contact")[0], "expires=0") {
		t.Fatal(m)
	}
	w.reply(m, "200 OK", "")
}
