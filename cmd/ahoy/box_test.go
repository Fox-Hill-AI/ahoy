package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/outside"
	"github.com/Fox-Hill-AI/ahoy/internal/outside/harbor"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/internal/voices"
	"github.com/Fox-Hill-AI/ahoy/line"
	"github.com/Fox-Hill-AI/ahoy/line/simline"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

type diary struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (d *diary) Write(b []byte) (int, error) { d.mu.Lock(); defer d.mu.Unlock(); return d.b.Write(b) }
func (d *diary) String() string              { d.mu.Lock(); defer d.mu.Unlock(); return d.b.String() }

// plugged is a box that somebody has just plugged in, with a browser on the home network in front of it.
type plugged struct {
	t    *testing.T
	at   string
	web  *http.Client
	stop func()
}

func plugIn(t *testing.T, w *harbor.Harbor, dir string, phones ...*simline.Phone) *plugged {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	at := ln.Addr().String()
	ln.Close()
	log := &diary{}
	g := given{dir: dir, listen: at, emergency: "911", loopback: true, more: []line.Provider{simline.Phones(phones)},
		tune: func(c *outside.Config) { c.Pretend = w.Pretend() }, log: slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := lives(ctx, g); err != nil {
			t.Errorf("the box stopped: %v", err)
		}
	}()
	jar, _ := cookiejar.New(nil)
	p := &plugged{t: t, at: "http://" + at, web: &http.Client{Jar: jar, Timeout: 10 * time.Second}}
	p.stop = sync.OnceFunc(func() { cancel(); <-done })
	t.Cleanup(func() {
		p.stop()
		if t.Failed() {
			t.Log(log)
		}
	})
	return p
}

func (p *plugged) state() (s gangway.State) {
	r, err := p.web.Get(p.at + "/state")
	if err != nil {
		return s // still starting
	}
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
		p.t.Fatal(err)
	}
	return s
}

func (p *plugged) until(what string, ok func(gangway.State) bool) (s gangway.State) {
	p.t.Helper()
	within(p.t, 40*time.Second, what, func() bool { s = p.state(); return ok(s) })
	return s
}

// press is a button on the page. It gives back what the page says under it.
func (p *plugged) press(what string, in map[string]string) string {
	p.t.Helper()
	b, _ := json.Marshal(in)
	r, err := p.web.Post(p.at+"/"+what, "application/json", bytes.NewReader(b))
	if err != nil {
		p.t.Fatal(err)
	}
	defer r.Body.Close()
	var out struct{ Say string }
	if err := json.NewDecoder(r.Body).Decode(&out); err != nil {
		p.t.Fatalf("%s: %s, %v", what, r.Status, err)
	}
	return out.Say
}

// restore gives the box a copy of another one. It gives back what the page says under the button.
func (p *plugged) restore(password string, copied []byte) string {
	p.t.Helper()
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	_ = form.WriteField("password", password)
	f, _ := form.CreateFormFile("copy", "ahoy-copy.ahoy")
	_, _ = f.Write(copied)
	_ = form.Close()
	r, err := p.web.Post(p.at+"/restore", form.FormDataContentType(), &b)
	if err != nil {
		p.t.Fatal(err)
	}
	defer r.Body.Close()
	var out struct{ Say string }
	if err := json.NewDecoder(r.Body).Decode(&out); err != nil {
		p.t.Fatalf("restore: %s, %v", r.Status, err)
	}
	return out.Say
}

func within(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("waited %s for %s", d, what)
		}
	}
}

func hears(t *testing.T, p *simline.Phone, name string) {
	t.Helper()
	b := voices.Line(name)
	within(t, 30*time.Second, "the words "+name, func() bool { return bytes.Contains(p.Heard(2*time.Minute), b[:min(len(b), 6000)]) })
}

func hearsDialTone(t *testing.T, p *simline.Phone) {
	t.Helper()
	within(t, 30*time.Second, "the dial tone", func() bool {
		b := p.Heard(200 * time.Millisecond)
		return len(b) == 1600 && media.Share(b, 350)+media.Share(b, 440) > .9
	})
}

func bell(p *simline.Phone) bool { _, on := p.Bell(); return on }

// cell is a cell phone somewhere else, with Ahoy open in its browser.
type cell struct {
	t *testing.T
	c *http.Client
}

// helm is what the Helm on this phone shows now.
func (c *cell) helm() (h protocol.Helm) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(c.t.Context(), 10*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "wss://"+harbor.Name+"/api/v1/phone", &websocket.DialOptions{HTTPClient: &http.Client{Transport: c.c.Transport, Jar: c.c.Jar}})
	if err != nil {
		c.t.Fatal(err)
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)
	for _, m := range []protocol.Up{{Type: protocol.Hello, Tab: store.NewID(), App: "test"}, {Type: protocol.Watch}} {
		if err := wsjson.Write(ctx, ws, m); err != nil {
			c.t.Fatal(err)
		}
	}
	for {
		var m protocol.Down
		if err := wsjson.Read(ctx, ws, &m); err != nil {
			c.t.Fatal(err)
		}
		if m.Helm != nil {
			return *m.Helm
		}
	}
}

func newCell(t *testing.T, w *harbor.Harbor) *cell {
	c := w.Client(harbor.Name)
	c.Jar, _ = cookiejar.New(nil)
	return &cell{t, c}
}

// take downloads a file.
func (c *cell) take(path string) []byte {
	c.t.Helper()
	w, err := c.c.Get("https://" + harbor.Name + "/api/v1/" + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer w.Body.Close()
	b, err := io.ReadAll(w.Body)
	if err != nil || w.StatusCode != http.StatusOK {
		c.t.Fatalf("%s: %s %v", path, w.Status, err)
	}
	return b
}

func (c *cell) do(method, path string, in, out any) {
	c.t.Helper()
	b, _ := json.Marshal(in)
	r, _ := http.NewRequest(method, "https://"+harbor.Name+"/api/v1/"+path, bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	w, err := c.c.Do(r)
	if err != nil {
		c.t.Fatal(err)
	}
	defer w.Body.Close()
	if b, err = io.ReadAll(w.Body); err != nil || w.StatusCode != http.StatusOK {
		c.t.Fatalf("%s %s: %s %s %v", method, path, w.Status, b, err)
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			c.t.Fatal(err)
		}
	}
}

// From the box in its carton to the first call, the way a family does it.
func TestAFamilySetsUpItsBox(t *testing.T) {
	w := harbor.New(t)
	w.Open.Store(false)
	dir := t.TempDir()
	hall, attic := simline.New("hall"), simline.New("attic")
	p := plugIn(t, w, dir, hall, attic)

	// 1. The phone rings by itself, and says that it works.
	within(t, 10*time.Second, "the phone to ring", func() bool { return bell(hall) })
	p.until("the page to say so", func(s gangway.State) bool { return len(s.Phones) == 2 && s.Phones[1].State == "ringing" })
	hall.Lift()
	hears(t, hall, "hello")
	p.until("the page to notice the handset", func(s gangway.State) bool { return s.Phones[1].State == "up" })
	hall.Hang()
	p.until("the page to remember it", func(s gangway.State) bool { return s.Phones[1].State == "used" })
	attic.Lift()
	attic.Hang()
	if say := p.press("ring", nil); say != "" {
		t.Error(say)
	}
	within(t, 5*time.Second, "the phone to ring again", func() bool { return bell(hall) })
	hall.Lift()
	hall.Hang()

	// 2. The address.
	if s := p.state(); s.Where != "" || s.Step != "off" || s.Link != "" || s.Home {
		t.Errorf("before anybody chose: %+v", s)
	}
	if say := p.press("lost", nil); say == "" {
		t.Error("a new box lets somebody say they lost their phones")
	}
	if say := p.press("address", nil); say != "" {
		t.Error(say)
	}
	s := p.until("the page to sign in", func(s gangway.State) bool { return s.Step == "sign-in" && s.URL != "" })
	w.SignIn(s.URL)
	s = p.until("the page to allow the address", func(s gangway.State) bool { return s.Step == "turn-on" && s.URL != "" })
	if s.URL != harbor.FunnelPage {
		t.Errorf("sends people to %s", s.URL)
	}
	w.Allow()
	s = p.until("the name", func(s gangway.State) bool { return s.Step == "naming" && s.Name == harbor.Name })
	if s.Link != "" {
		t.Error("shows the link before anybody can open it")
	}
	w.Open.Store(true)

	// 3. The captain.
	s = p.until("the link", func(s gangway.State) bool { return s.Link != "" })
	token, ok := strings.CutPrefix(s.Link, "https://"+harbor.Name+"/#setup=")
	if !ok {
		t.Fatalf("the link is %s", s.Link)
	}
	mom := newCell(t, w)
	mom.do("POST", "setup", map[string]any{"token": token, "home": "The Hills", "tz": "America/New_York", "name": "Mom"}, nil)
	s = p.until("the page of a box that is set up", func(s gangway.State) bool { return s.Home })
	if s.Link != "" || s.URL != "" {
		t.Errorf("a box with a captain still shows %q %q", s.Link, s.URL)
	}

	// 4. The kids, and their old phones, which wait in the Helm already.
	find := func(name string) protocol.Person {
		for _, x := range mom.helm().People {
			if x.Name == name {
				return x
			}
		}
		t.Fatalf("%s isn't there", name)
		return protocol.Person{}
	}
	for _, name := range []string{"June", "Theo"} {
		mom.do("POST", "people", map[string]any{"name": name}, nil)
		mom.do("PUT", "people/"+find(name).ID+"/rules", rules.AlwaysOpen(), nil)
	}
	var helm protocol.Helm
	within(t, 20*time.Second, "both phones to wait in the Helm", func() bool { helm = mom.helm(); return len(helm.Waiting) == 2 })
	for _, x := range helm.Waiting {
		who := "June"
		if strings.HasSuffix(x.Name, "attic") || strings.HasSuffix(helm.Waiting[0].Name+helm.Waiting[1].Name, "hall") && !strings.HasSuffix(x.Name, "hall") {
			who = "Theo"
		}
		mom.do("POST", "pair/decide", map[string]any{"code": x.Code, "person": find(who).ID}, nil)
	}
	p.until("both phones to belong to somebody", func(s gangway.State) bool { return s.Phones[0].Ours && s.Phones[1].Ours })

	// 5. The first call.
	crew := find("June").Crew
	june, theo := hall, attic
	if d := find("June").Devices; len(d) != 1 {
		t.Fatalf("June has %d phones", len(d))
	}
	june.Lift()
	hearsDialTone(t, june)
	key := ""
	for i, c := range crew {
		if c.Name != "Mom" {
			key = fmt.Sprint(i + 1)
		}
	}
	june.Dial(key)
	within(t, 10*time.Second, "the other phone to ring", func() bool { return bell(theo) })
	theo.Say(media.Tone(1000, .3, 600))
	theo.Lift()
	within(t, 15*time.Second, "the other voice", func() bool {
		b := june.Heard(200 * time.Millisecond)
		return len(b) == 1600 && media.Share(b, 600) > .9
	})
	june.Hang()
	theo.Hang()

	// 6. Mom's only phone falls into the sea.
	if say := p.press("lost", nil); say != "" {
		t.Error(say)
	}
	s = p.until("the page to show who she is", func(s gangway.State) bool { return s.Lost == "sign-in" && s.URL != "" })
	other := *p
	other.web = &http.Client{}
	if s := other.state(); s.Lost != "" || s.URL != "" {
		t.Errorf("another browser at home sees %q %q", s.Lost, s.URL)
	}
	if say := other.press("lost", nil); say == "" {
		t.Error("somebody else can take over while she signs in")
	}
	w.SignIn(s.URL)
	s = p.until("the link for her new phone", func(s gangway.State) bool { return s.Lost == "done" })
	if s := other.state(); s.Link != "" {
		t.Errorf("another browser at home sees the link %q", s.Link)
	}
	w.Allow()
	link, err := url.Parse(s.Link)
	if err != nil || link.Host != harbor.Name || !strings.HasPrefix(link.Fragment, "join=") {
		t.Fatalf("the link is %s", s.Link)
	}
	again := newCell(t, w)
	again.do("POST", "invite/use", map[string]any{"token": strings.TrimPrefix(link.Fragment, "join=")}, nil)
	if n := len(again.helm().People); n != 3 {
		t.Errorf("the new phone's Helm has %d people", n)
	}

	// 7. The power goes, and comes back. Nobody has to do anything.
	p.stop()
	p = plugIn(t, w, dir, hall, attic)
	s = p.until("the box to come back", func(s gangway.State) bool {
		return s.Step == "ready" && len(s.Phones) == 2 && s.Phones[0].State == "quiet"
	})
	if !s.Home || s.Link != "" || bell(hall) {
		t.Errorf("after a power cut: %+v, bell %t", s, bell(hall))
	}
	hall.Lift()
	hearsDialTone(t, hall)
	hall.Hang()
	raw, err := os.ReadFile(filepath.Join(dir, "box.json"))
	if err != nil || !strings.Contains(string(raw), harbor.Name) {
		t.Errorf("remembers %s, %v", raw, err)
	}

	// 8. Mom saves a copy. Then the box breaks, and a new one takes over: same address, same family, same phones.
	const password = "nine purple boats"
	var made struct{ Path string }
	mom.c.CloseIdleConnections() // they broke with the power
	mom.do("POST", "copy", map[string]any{"password": password}, &made)
	copied := mom.take(made.Path)
	p.until("the page to know about the copy", func(s gangway.State) bool { return s.Copied != nil })
	if say := p.restore(password, copied); say == "" {
		t.Error("a box with a family takes in another one")
	}
	p.stop()
	p = plugIn(t, w, t.TempDir(), hall, attic)
	p.until("a new box", func(s gangway.State) bool { return !s.Home && s.Where == "" && len(s.Phones) == 2 })
	if say := p.restore("nine purple goats", copied); !strings.Contains(say, "password") {
		t.Errorf("with another password it says %q", say)
	}
	if say := p.restore(password, copied[:len(copied)/2]); !strings.Contains(say, "whole copy") {
		t.Errorf("with half a copy it says %q", say)
	}
	if s := p.state(); s.Home || s.Where != "" {
		t.Errorf("a copy that doesn't work changes the box: %+v", s)
	}
	if say := p.restore(password, copied); say != "" {
		t.Error(say)
	}
	s = p.until("the family to be back", func(s gangway.State) bool {
		return s.Home && s.Step == "ready" && s.Name == harbor.Name && len(s.Phones) == 2 && s.Phones[0].Ours && s.Phones[1].Ours
	})
	if s.Link != "" || s.URL != "" {
		t.Errorf("after the copy the page shows %q %q", s.Link, s.URL)
	}
	mom.c.CloseIdleConnections()
	if n := len(mom.helm().People); n != 3 {
		t.Errorf("Mom's old phone sees %d people", n)
	}
	within(t, 20*time.Second, "the hall phone to stop its greeting", func() bool { return !bell(hall) })
	hall.Lift()
	hearsDialTone(t, hall)
	hall.Hang()
}
