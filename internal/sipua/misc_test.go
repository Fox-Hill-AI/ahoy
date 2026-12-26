package sipua

import (
	"bufio"
	"context"
	"io"
	"net"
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

// Some calling services never answer a ping, and some block an address that signs in too often.
func TestSilentPings(t *testing.T) {
	for _, answers := range []bool{false, true} {
		e, w := newEP(t, Config{}), newWire(t)
		e.pingEvery, e.pingWait = 100*time.Millisecond, 50*time.Millisecond
		ctx, cancel := context.WithCancel(context.Background())
		go e.Register(ctx, &Account{Server: w.addr(), User: "u", Password: "p"}, nil)
		w.reply(w.want("REGISTER"), "200 OK", "", "Expires: 3600")
		if answers {
			w.reply(w.want("OPTIONS"), "200 OK", "")
		}
		// From now on the server says nothing.
		again := false
		b := make([]byte, 8192)
		w.c.SetReadDeadline(time.Now().Add(time.Second))
		for !again {
			n, _, err := w.c.ReadFrom(b)
			if err != nil {
				break
			}
			again = strings.HasPrefix(string(b[:n]), "REGISTER")
		}
		if again != answers {
			t.Errorf("a server that answered pings before: %v, signs in again: %v", answers, again)
		}
		cancel()
	}
}

// The same service closes the TCP connection between two pings. Calls would go there and be lost, so Ahoy signs in anew.
func TestSilentPingsNewConnection(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	in := make(chan int, 10) // the number of the connection that somebody signs in over
	go func() {
		for i := 1; ; i++ {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				r := bufio.NewReader(c)
				for m := ""; ; {
					l, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if m += l; l != "\r\n" || m == l {
						continue
					}
					if strings.HasPrefix(m, "REGISTER") {
						io.WriteString(c, response(m, "200 OK", "", "Expires: 3600"))
						in <- i
						if i == 1 {
							time.Sleep(50 * time.Millisecond)
							return
						}
					}
					m = ""
				}
			}()
		}
	}()
	e := newEP(t, Config{})
	e.pingEvery, e.pingWait = 200*time.Millisecond, 100*time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go e.Register(ctx, &Account{Server: ln.Addr().String(), User: "u", Password: "p", Transport: "tcp"}, nil)
	for want := 1; want <= 2; want++ {
		select {
		case got := <-in:
			if got != want {
				t.Fatalf("signs in over connection %d, not %d", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("doesn't sign in over connection %d", want)
		}
	}
	select {
	case got := <-in:
		t.Errorf("signs in again over connection %d, and nothing was wrong", got)
	case <-time.After(time.Second):
	}
}
