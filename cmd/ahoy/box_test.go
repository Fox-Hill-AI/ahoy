package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/Fox-Hill-AI/ahoy/internal/chest"
	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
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
	log  *diary
	stop func()
	done chan struct{} // closed when it has ended
}

func plugIn(t *testing.T, w *harbor.Harbor, dir string, phones ...*simline.Phone) *plugged {
	t.Helper()
	return plugInAt(t, w, nil, dir, phones...)
}

func plugInAt(t *testing.T, w *harbor.Harbor, networks mooring.Harbor, dir string, phones ...*simline.Phone) *plugged {
	t.Helper()
	return plugInWith(t, w, func(g *given) { g.dir, g.harbor = dir, networks }, phones...)
}

func plugInWith(t *testing.T, w *harbor.Harbor, change func(*given), phones ...*simline.Phone) *plugged {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	at := ln.Addr().String()
	ln.Close()
	log := &diary{}
	g := given{listen: at, emergency: "911", loopback: true, quay: "0", more: []line.Provider{simline.Phones(phones)},
		tune: func(c *outside.Config) { c.Pretend = w.Pretend() }, log: slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	change(&g)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := lives(ctx, g); err != nil {
			t.Errorf("the box stopped: %v", err)
		}
	}()
	jar, _ := cookiejar.New(nil)
	p := &plugged{t: t, at: "http://" + at, web: &http.Client{Jar: jar, Timeout: 10 * time.Second}, log: log, done: done}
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

	// 6. Mom's only phone falls into the sea. She doesn't know the four digits any more either.
	mom.do("PUT", "helm/code", map[string]any{"code": "2580"}, nil)
	if say := p.press("lost", nil); say != "" {
		t.Error(say)
	}
	s = p.until("the page to show who she is", func(s gangway.State) bool { return s.Lost == "sign-in" && s.URL != "" })
	other := *p
	other.web = &http.Client{}
	if s := other.state(); s.Lost != "" || s.URL != "" || !s.Taken {
		t.Errorf("another browser at home sees %q %q, taken %t", s.Lost, s.URL, s.Taken)
	}
	if say := other.press("lost", nil); say == "" {
		t.Error("somebody else can take over while she signs in")
	}
	w.SignIn(s.URL)
	s = p.until("the link for her new phone", func(s gangway.State) bool { return s.Lost == "done" })
	if s := other.state(); s.Link != "" || s.Taken {
		t.Errorf("another browser at home sees the link %q, taken %t", s.Link, s.Taken)
	}
	w.Allow()
	link, err := url.Parse(s.Link)
	if err != nil || link.Host != harbor.Name || !strings.HasPrefix(link.Fragment, "join=") {
		t.Fatalf("the link is %s", s.Link)
	}
	again := newCell(t, w)
	again.do("POST", "invite/use", map[string]any{"token": strings.TrimPrefix(link.Fragment, "join=")}, nil)
	if h := again.helm(); len(h.People) != 3 || h.Home.Code { // it doesn't open while there are digits
		t.Errorf("the new phone's Helm has %d people, digits %t", len(h.People), h.Home.Code)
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
	if h := mom.helm(); len(h.People) != 3 || h.Server.Restored == nil {
		t.Errorf("Mom's old phone sees %d people, restored %v", len(h.People), h.Server.Restored)
	}
	p.until("the page to see that the phones are awake", func(s gangway.State) bool { return !s.Wake })
	within(t, 20*time.Second, "the hall phone to stop its greeting", func() bool { return !bell(hall) })
	hall.Lift()
	hearsDialTone(t, hall)
	hall.Hang()
}

// copyOf makes a copy of a box that never was, with a family called Rivers.
func copyOf(t *testing.T, password string, files map[string]string) []byte {
	t.Helper()
	dir := t.TempDir()
	db, err := open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = db.Do(func(tx *store.Tx) error {
		return errors.Join(tx.AddHome(store.Home{ID: "rivers", Name: "Rivers", TZ: "UTC"}), tx.Set(store.OwnerKey, []byte("rivers")))
	})
	for name, text := range files {
		err = errors.Join(err, os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600))
	}
	name, e := chest.Pack(t.Context(), db, dir, "test", password, 0)
	b, e2 := os.ReadFile(name)
	if err = errors.Join(err, e, e2); err != nil {
		t.Fatal(err)
	}
	return b
}

// A copy takes a while on its way to the box, and somebody else at home doesn't wait for it.
func TestAFamilyMovesInWhileACopyArrives(t *testing.T) {
	const password = "nine purple boats"
	w := harbor.New(t)
	p := plugIn(t, w, t.TempDir())
	p.until("the box", func(s gangway.State) bool { return s.Here != "" })
	p.press("address", nil)
	s := p.until("the page at Tailscale", func(s gangway.State) bool { return s.URL != "" })
	w.SignIn(s.URL)
	p.until("the page to allow the address", func(s gangway.State) bool { return s.Step == "turn-on" && s.URL != "" })
	w.Allow()
	s = p.until("the link for the first captain", func(s gangway.State) bool { return s.Link != "" })

	const mine = `{"where":"here","name":"` + harbor.Name + `"}`
	for name, files := range map[string]map[string]string{
		"nothing":                 {},
		"half a memory":           {"box.json": `{"where":"he`},
		"no address":              {"box.json": `{}`},
		"half a list of adapters": {"box.json": mine, "adapters.json": `[{"mac":`},
		"half a key":              {"box.json": mine, "bridge.json": `{"a`},
	} {
		if say := p.restore(password, copyOf(t, password, files)); !strings.Contains(say, "whole copy") {
			t.Errorf("with %s it says %q", name, say)
		}
	}

	copied := copyOf(t, password, map[string]string{"box.json": mine})
	came := func() int { return strings.Count(p.log.String(), "a copy of another box is on its way") }
	before := came()
	in, out := io.Pipe()
	form := multipart.NewWriter(out)
	said := make(chan string, 1)
	go func() {
		r, err := p.web.Post(p.at+"/restore", form.FormDataContentType(), in)
		if err != nil {
			said <- err.Error()
			return
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		said <- string(b)
	}()
	_ = form.WriteField("password", password)
	f, _ := form.CreateFormFile("copy", "ahoy-copy.ahoy")
	_, _ = f.Write(copied[:len(copied)/2])
	within(t, 5*time.Second, "the first half of the copy arrives", func() bool { return came() > before })
	if say := p.restore(password, copied); !strings.Contains(say, "already") {
		t.Errorf("a second copy at the same time: %q", say)
	}
	link, _ := url.Parse(s.Link)
	mom := newCell(t, w)
	mom.do("POST", "setup", map[string]any{"token": strings.TrimPrefix(link.Fragment, "setup="), "name": "Mom", "home": "Harbor Street", "tz": "UTC"}, nil)
	_, _ = f.Write(copied[len(copied)/2:])
	_ = form.Close()
	_ = out.Close()
	if say := <-said; !strings.Contains(say, "set up a family") {
		t.Errorf("it says %q", say)
	}
	time.Sleep(time.Second) // when a copy is taken, the box starts again after half of that
	if s := p.state(); !s.Home {
		t.Errorf("the box is %+v", s)
	}
	if h := mom.helm(); h.Home.Name != "Harbor Street" {
		t.Errorf("Mom's family is called %q", h.Home.Name)
	}
}

// Nobody can use a parent who only wants to sign the box in again, or the other way round.
func TestOneSignInAtATime(t *testing.T) {
	b := &box{way: outside.New(outside.Config{Log: slog.New(slog.DiscardHandler)})}
	lost := func() string { err := b.Lost(httptest.NewRecorder(), nil); return fmt.Sprint(err) }
	if say := lost(); !strings.Contains(say, "on the internet") {
		t.Errorf("without a connection it says %q", say)
	}
	b.asked = asked{at: time.Now().Add(-askedFor / 2)}
	if say := lost(); !strings.Contains(say, "for the box right now") {
		t.Errorf("while a grown-up signs in for the box it says %q", say)
	}
	b.asked = asked{at: time.Now().Add(-askedFor)}
	if say := lost(); !strings.Contains(say, "on the internet") {
		t.Errorf("when they have given up it says %q", say)
	}
	b.lost = lostTicket(time.Minute)
	if say := fmt.Sprint(b.Renew()); !strings.Contains(say, "lost all their phones") {
		t.Errorf("while a captain shows who they are it says %q", say)
	}
	b.lost = lostTicket(-time.Minute)
	if say := fmt.Sprint(b.Renew()); !strings.Contains(say, "There is time") {
		t.Errorf("after that it says %q", say)
	}
}

func lostTicket(left time.Duration) lost { return lost{ticket: "x", until: time.Now().Add(left)} }

// A box that connects the home phone to somebody else's Ahoy stays with it for as long as the phone is somebody's there.
func TestABoxWithSomebodyElse(t *testing.T) {
	db, err := open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	b := &box{given: given{dir: t.TempDir(), log: slog.New(slog.DiscardHandler)}, db: db, kept: kept{Where: there, Server: "https://ahoy.example"}}
	hold := func(server string) {
		if err := os.WriteFile(filepath.Join(b.dir, "bridge.json"), []byte(`{"hall-1":{"server":"`+server+`","key":"k"}}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	hold("https://ahoy.example")
	for what, err := range map[string]error{"address": b.Address(), "there": b.There(t.Context(), ""), "restore": b.Restore(t.Context(), "x", strings.NewReader(""))} {
		if err == nil || !strings.Contains(err.Error(), "belongs to somebody") {
			t.Errorf("%s: %v", what, err)
		}
	}
	hold("https://another.example")
	if err := b.There(t.Context(), ""); err != nil || b.memory().Where != "" {
		t.Errorf("with a phone that nobody has it says %v, and is %q", err, b.memory().Where)
	}
}

// A memory card can wear out. Then the page says so, and nothing is thrown away.
func TestAWornCard(t *testing.T) {
	w := harbor.New(t)
	for _, name := range []string{"ahoy.db", "box.json", "adapters.json"} {
		dir := t.TempDir()
		at := filepath.Join(dir, name)
		if err := os.WriteFile(at, bytes.Repeat([]byte("junk"), 5000), 0o600); err != nil {
			t.Fatal(err)
		}
		p := plugIn(t, w, dir)
		p.until("the page to say so with a broken "+name, func(s gangway.State) bool { return s.Wrecked })
		if say := p.press("address", nil); !strings.Contains(say, "read its card") {
			t.Errorf("%s: it says %q", name, say)
		}
		p.stop()
		if b, _ := os.ReadFile(at); !bytes.HasPrefix(b, []byte("junkjunk")) {
			t.Errorf("%s is something else now", name)
		}
	}
}
