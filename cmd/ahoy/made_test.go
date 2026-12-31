package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/outside/harbor"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

// tin is a phone that somebody made, with a hum for a voice. It keeps its secret, and comes back when its string breaks.
type tin struct {
	t      *testing.T
	name   string
	secret string

	mu    sync.Mutex
	c     *websocket.Conn
	up    bool
	hz    float64
	is    protocol.LineDown
	bell  string
	heard []byte
}

func newTin(t *testing.T, name string) *tin {
	p := &tin{t: t, name: name, secret: store.NewSecret()}
	t.Cleanup(p.cut)
	return p
}

// tie connects to a server. The client says which way.
func (p *tin) tie(c *http.Client, at string) error {
	p.cut()
	ctx, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	ws, _, err := websocket.Dial(ctx, at+linePath, &websocket.DialOptions{HTTPClient: c})
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.c, p.is, p.bell = ws, protocol.LineDown{}, ""
	up := p.up
	p.mu.Unlock()
	p.say(protocol.LineUp{Type: protocol.LineHello, Secret: p.secret, Name: p.name, Keys: true, Up: up})
	go p.listen(ws)
	go p.talk(ws)
	return nil
}

func (p *tin) listen(ws *websocket.Conn) {
	for {
		kind, b, err := ws.Read(context.Background())
		if err != nil {
			return
		}
		var m protocol.LineDown
		p.mu.Lock()
		switch {
		case kind == websocket.MessageBinary:
			p.heard = append(p.heard, b...)
		case json.Unmarshal(b, &m) != nil:
		case m.Type == protocol.LineIs:
			p.is = m
		case m.Type == protocol.LineRing:
			p.bell = m.Name
		case m.Type == protocol.LineQuiet:
			p.bell = ""
		case m.Type == protocol.LineHang:
			p.up = false
		}
		p.mu.Unlock()
	}
}

func (p *tin) talk(ws *websocket.Conn) {
	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	for i := 0; ; i++ {
		<-t.C
		p.mu.Lock()
		f := media.Hush(20)
		if p.hz > 0 {
			f = media.Tone(1000, .3, p.hz)[i%50*160:][:160]
		}
		up := p.up
		p.mu.Unlock()
		if up && ws.Write(context.Background(), websocket.MessageBinary, f) != nil {
			return
		}
	}
}

func (p *tin) say(m protocol.LineUp) {
	p.mu.Lock()
	ws := p.c
	p.mu.Unlock()
	b, _ := json.Marshal(m)
	_ = ws.Write(context.Background(), websocket.MessageText, b)
}

func (p *tin) cut() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.c != nil {
		_ = p.c.CloseNow()
	}
}

func (p *tin) lift() {
	p.mu.Lock()
	p.up, p.heard = true, nil
	p.mu.Unlock()
	p.say(protocol.LineUp{Type: protocol.LineLift})
}

func (p *tin) hang() {
	p.mu.Lock()
	p.up = false
	p.mu.Unlock()
	p.say(protocol.LineUp{Type: protocol.LineHang})
}

func (p *tin) key(k string) { p.say(protocol.LineUp{Type: protocol.LineKey, Key: k}) }

func (p *tin) hums(hz float64) { p.mu.Lock(); p.hz = hz; p.mu.Unlock() }

func (p *tin) now() (is protocol.LineDown, bell string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.is, p.bell
}

func (p *tin) becomes(state string) protocol.LineDown {
	p.t.Helper()
	within(p.t, 10*time.Second, p.name+" to be "+state, func() bool { is, _ := p.now(); return is.State == state })
	is, _ := p.now()
	return is
}

func (p *tin) rings(who string) {
	p.t.Helper()
	within(p.t, 10*time.Second, p.name+" to ring for "+who, func() bool { _, bell := p.now(); return bell == who })
}

func (p *tin) hears(hz ...float64) {
	p.t.Helper()
	within(p.t, 20*time.Second, "the sound at "+p.name, func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		if len(p.heard) < 1600 {
			return false
		}
		sum, last := 0., p.heard[len(p.heard)-1600:]
		for _, f := range hz {
			sum += media.Share(last, f)
		}
		return sum > .9
	})
}

// People build their own phones, and the family's box is their exchange.
func TestHomemadePhones(t *testing.T) {
	w := harbor.New(t)
	dir := t.TempDir()
	p := plugIn(t, w, dir)
	p.until("the page", func(s gangway.State) bool { return s.Step == "off" })
	june, theo, mom := newTin(t, "Junes tin can"), newTin(t, "Theos tin can"), newTin(t, "Moms tin can")
	home := &http.Client{}
	if june.tie(home, p.at) == nil {
		t.Error("a box without a server answers a homemade phone")
	}
	p.press("address", nil)
	s := p.until("the page to sign in", func(s gangway.State) bool { return s.Step == "sign-in" && s.URL != "" })
	w.SignIn(s.URL)
	p.until("the page to allow the address", func(s gangway.State) bool { return s.Step == "turn-on" && s.URL != "" })
	w.Allow()
	s = p.until("the link", func(s gangway.State) bool { return s.Link != "" })
	link, _ := url.Parse(s.Link)
	cell := newCell(t, w)
	cell.do("POST", "setup", map[string]any{"token": strings.TrimPrefix(link.Fragment, "setup="), "home": "The Hills", "tz": "America/New_York", "name": "Mom"}, nil)
	person := func(name string) protocol.Person {
		for _, x := range cell.helm().People {
			if x.Name == name {
				return x
			}
		}
		t.Fatalf("%s isn't there", name)
		return protocol.Person{}
	}
	for _, name := range []string{"June", "Theo"} {
		cell.do("POST", "people", map[string]any{"name": name}, nil)
		cell.do("PUT", "people/"+person(name).ID+"/rules", rules.AlwaysOpen(), nil)
	}

	// 1. A new phone hangs on the home network, reads out its numbers, and a captain types them.
	numbers := regexp.MustCompile(`numbers="(\d+) (\d+)"`)
	var near string
	for name, x := range map[string]*tin{"June": june, "Theo": theo, "Mom": mom} {
		if err := x.tie(home, p.at); err != nil {
			t.Fatal(err)
		}
		if is := x.becomes(protocol.LineNew); is.At != "https://"+harbor.Name || is.Near != "" {
			t.Errorf("a new phone is told %+v", is)
		}
		before := len(numbers.FindAllString(p.log.String(), -1))
		x.lift()
		var all [][]string
		within(t, 10*time.Second, "the numbers", func() bool { all = numbers.FindAllStringSubmatch(p.log.String(), -1); return len(all) > before })
		code := all[before][1] + all[before][2]
		var look struct{ Name string }
		cell.do("POST", "pair/look", map[string]any{"code": code}, &look)
		if look.Name != x.name {
			t.Errorf("the Helm calls it %q", look.Name)
		}
		if name == "Theo" { // somebody carries it to another room first
			x.cut()
			time.Sleep(11 * time.Second)
		}
		cell.do("POST", "pair/decide", map[string]any{"code": code, "person": person(name).ID}, nil)
		if name == "Theo" {
			if err := x.tie(home, p.at); err != nil {
				t.Fatal(err)
			}
		}
		near = x.becomes(protocol.LineReady).Near
		x.hears(350, 440)
		x.hang()
	}
	if raw := p.log.String(); strings.Contains(raw, june.secret) {
		t.Error("the secret of a phone is in the log")
	}

	// 2. The shorter way at home has the certificate of the address that works everywhere.
	short := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "tcp", near)
		},
		TLSClientConfig: &tls.Config{ServerName: harbor.Name, InsecureSkipVerify: true, VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			c, err := x509.ParseCertificate(raw[0])
			if err == nil {
				err = c.VerifyHostname(harbor.Name)
			}
			return err
		}},
	}}
	if err := june.tie(short, "https://"+harbor.Name); err != nil {
		t.Fatalf("the way to %q: %v", near, err)
	}
	june.becomes(protocol.LineReady)
	outside := w.Client(harbor.Name) // and Theo is at Grandma's
	if err := theo.tie(outside, "https://"+harbor.Name); err != nil {
		t.Fatal(err)
	}
	theo.becomes(protocol.LineReady)

	// 3. A call from one to the other.
	june.hums(600)
	theo.hums(900)
	to := ""
	for i, c := range person("June").Crew {
		if c.Name == "Theo" {
			to = string(rune('1' + i))
		}
	}
	june.lift()
	june.hears(350, 440)
	june.key(to)
	theo.rings("June")
	june.hears(440, 480)
	theo.lift()
	june.hears(900)
	theo.hears(600)

	// 4. The Wi-Fi drops, and the call goes on.
	if err := june.tie(short, "https://"+harbor.Name); err != nil {
		t.Fatal(err)
	}
	june.mu.Lock()
	june.heard = nil
	june.mu.Unlock()
	june.hears(900)

	// 5. The power goes in the middle of it. Everything comes back, and nobody stays in a call that is over.
	p.stop()
	p = plugIn(t, w, dir)
	for _, x := range []*tin{june, theo, mom} {
		within(t, 40*time.Second, x.name+" to be back", func() bool { return x.tie(outside, "https://"+harbor.Name) == nil })
		within(t, 10*time.Second, x.name+" to be ready", func() bool {
			is, _ := x.now()
			if is.State == "" { // too early for the operator
				_ = x.tie(outside, "https://"+harbor.Name)
			}
			return is.State == protocol.LineReady
		})
	}
	june.hears(350, 440)
	june.hang()
	theo.hang()

	// 6. Help rings the grown-up's phone.
	mom.hums(1200)
	theo.lift()
	theo.hears(350, 440)
	theo.key("0")
	mom.rings("Theo")
	mom.lift()
	theo.hears(1200)
	theo.hang()
	mom.hang()

	// 7. A phone whose string is gone counts as switched off.
	online := func(name string) bool {
		cell.c.CloseIdleConnections()
		d := person(name).Devices
		return len(d) > 0 && d[len(d)-1].Online
	}
	if !online("Theo") {
		t.Error("Theo's phone counts as switched off")
	}
	theo.cut()
	within(t, 20*time.Second, "Theo's phone to count as switched off", func() bool { return !online("Theo") })

	// 8. A captain takes June's phone out of the home in the middle of a call, and it can't do anything any more.
	june.lift()
	june.hears(350, 440)
	june.key("0")
	mom.rings("June")
	mom.lift()
	june.hears(1200)
	cell.do("DELETE", "devices/"+person("June").Devices[0].ID, nil, nil)
	june.becomes(protocol.LineNew)
	time.Sleep(300 * time.Millisecond)
	mom.mu.Lock()
	mom.heard = nil
	mom.mu.Unlock()
	time.Sleep(500 * time.Millisecond)
	mom.mu.Lock()
	if n := len(mom.heard); n > 0 {
		t.Errorf("Mom still gets %d samples from a phone that was removed", n)
	}
	mom.mu.Unlock()
	mom.hang()
	june.key("0")
	time.Sleep(300 * time.Millisecond)
	if _, bell := mom.now(); bell != "" {
		t.Error("a phone that was removed still calls")
	}
	if err := june.tie(outside, "https://"+harbor.Name); err != nil {
		t.Fatal(err)
	}
	june.becomes(protocol.LineNew)
}

// Both ends of the operator's connection ask each other every 25 seconds whether they are still there. When they do it at the
// same moment, neither may wait until the other one listens.
func TestTheOperatorAndTheServerAskAtTheSameMoment(t *testing.T) {
	d := newDoor()
	ask := func(c *websocket.Conn) error {
		c.CloseRead(t.Context()) // reads, and answers the other one
		ctx, done := context.WithTimeout(t.Context(), 10*time.Second)
		defer done()
		for range 200 {
			if err := c.Ping(ctx); err != nil {
				return err
			}
		}
		return nil
	}
	end := make(chan struct{})
	theirs := make(chan error, 1)
	s := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { //nolint:gosec // nobody else gets in
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			theirs <- err
			return
		}
		defer c.CloseNow()
		theirs <- ask(c)
		<-end
	})}
	go func() { _ = s.Serve(d) }()
	defer s.Close()
	defer close(end)
	c, _, err := websocket.Dial(t.Context(), "ws://localhost", &websocket.DialOptions{HTTPClient: &http.Client{
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return d.dial(ctx) }}}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if err := ask(c); err != nil {
		t.Error("the operator:", err)
	}
	if err := <-theirs; err != nil {
		t.Error("the server:", err)
	}
}
