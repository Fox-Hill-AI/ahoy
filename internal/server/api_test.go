package server

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

// site is a running server that browsers and boxes in a test talk to.
type site struct {
	t   *testing.T
	s   *Server
	db  *store.DB
	url string
}

func newSite(t *testing.T, cfg Config) *site {
	t.Helper()
	db, err := store.Open(t.TempDir() + "/ahoy.db")
	if err != nil {
		t.Fatal(err)
	}
	cfg.DB = db
	cfg.Web = fstest.MapFS{"index.html": {Data: []byte("<!doctype html>app")}}
	s := New(cfg)
	h := httptest.NewServer(s.Handler())
	t.Cleanup(func() { s.close(); h.Close(); _ = db.Close() })
	return &site{t, s, db, h.URL}
}

type browser struct {
	*site
	c   *http.Client
	key string // for a box
}

func (v *site) browser() *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{site: v, c: &http.Client{Jar: jar}}
}

type answer map[string]any

func (b *browser) do(method, path string, body any, want int) answer {
	b.t.Helper()
	var r io.Reader
	kind := "application/json"
	switch v := body.(type) {
	case nil:
	case []byte:
		r, kind = bytes.NewReader(v), "audio/wav"
	default:
		j, err := json.Marshal(v)
		if err != nil {
			b.t.Fatal(err)
		}
		r = bytes.NewReader(j)
	}
	q, _ := http.NewRequest(method, b.url+path, r)
	if r != nil {
		q.Header.Set("Content-Type", kind)
	}
	if b.key != "" {
		q.Header.Set("Authorization", "Bearer "+b.key)
	}
	res, err := b.c.Do(q)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		b.t.Fatalf("%s %s: %d %s, want %d", method, path, res.StatusCode, raw, want)
	}
	var a answer
	_ = json.Unmarshal(raw, &a)
	return a
}

// helm is what the Helm of this browser shows now.
func (b *browser) helm() *protocol.Helm {
	b.t.Helper()
	w := b.open(true)
	defer w.close()
	return w.until(protocol.HelmIs).Helm
}

type wire struct {
	b *browser
	c *websocket.Conn
}

func (b *browser) open(helm bool) *wire {
	b.t.Helper()
	h := http.Header{}
	if b.key != "" {
		h.Set("Authorization", "Bearer "+b.key)
	}
	c, _, err := websocket.Dial(b.t.Context(), strings.Replace(b.url, "http", "ws", 1)+"/api/v1/phone", &websocket.DialOptions{HTTPClient: b.c, HTTPHeader: h})
	if err != nil {
		b.t.Fatal(err)
	}
	c.SetReadLimit(1 << 20)
	w := &wire{b, c}
	w.up(protocol.Up{Type: protocol.Hello, Tab: store.NewID(), App: "test"})
	if helm {
		w.up(protocol.Up{Type: protocol.Watch})
	}
	return w
}

func (w *wire) close() { _ = w.c.CloseNow() }

func (w *wire) up(m protocol.Up) {
	w.b.t.Helper()
	j, _ := json.Marshal(m)
	if err := w.c.Write(w.b.t.Context(), websocket.MessageText, j); err != nil {
		w.b.t.Fatal(err)
	}
}

func (w *wire) until(kind string) protocol.Down {
	w.b.t.Helper()
	return w.when(func(m protocol.Down) bool { return m.Type == kind })
}

func (w *wire) when(ok func(protocol.Down) bool) protocol.Down {
	w.b.t.Helper()
	for {
		_, j, err := w.c.Read(w.b.t.Context())
		if err != nil {
			w.b.t.Fatal(err)
		}
		var m protocol.Down
		if err := json.Unmarshal(j, &m); err != nil {
			w.b.t.Fatal(err)
		}
		if ok(m) {
			return m
		}
	}
}

func (v *site) setup(home, name string) *browser {
	v.t.Helper()
	token, err := SetupToken(v.db)
	if err != nil {
		v.t.Fatal(err)
	}
	b := v.browser()
	b.do("POST", "/api/v1/setup", answer{"token": token, "home": home, "tz": "America/New_York", "name": name}, 200)
	return b
}

// pair signs a new phone in with a code, the way a family does.
func (b *browser) pair(person, kind string) *browser {
	b.t.Helper()
	n := b.browser()
	p := n.do("POST", "/api/v1/pair", answer{"kind": kind, "name": "Kitchen"}, 200)
	if l := b.do("POST", "/api/v1/pair/look", answer{"code": p["code"]}, 200); l["name"] != "Kitchen" {
		b.t.Errorf("the captain sees %v", l)
	}
	b.do("POST", "/api/v1/pair/decide", answer{"code": p["code"], "person": person}, 200)
	got := n.do("POST", fmt.Sprintf("/api/v1/pair/%s/wait", p["id"]), answer{"secret": p["secret"]}, 200)
	if got["state"] != "paired" {
		b.t.Fatalf("got %v", got)
	}
	n.key, _ = got["key"].(string)
	if (n.key != "") != (kind == "bridge") {
		b.t.Errorf("a %s got key %q: only a box may see its key", kind, n.key)
	}
	return n
}

func (b *browser) child(name string) string {
	b.t.Helper()
	return b.do("POST", "/api/v1/people", answer{"name": name}, 200)["id"].(string)
}

func (b *browser) invite(kind, person, name string) string {
	b.t.Helper()
	_, token, _ := strings.Cut(b.do("POST", "/api/v1/invites", answer{"kind": kind, "person": person, "name": name}, 200)["path"].(string), "#join=")
	return token
}

// meet gives the last yes to a friend whose family has opened the link.
func (b *browser) meet(person, name string) {
	b.t.Helper()
	for _, p := range b.helm().People {
		for _, a := range p.Asks {
			if p.ID == person && a.Kind == protocol.AskMet && a.Name == name {
				b.do("POST", "/api/v1/asks/"+a.ID+"/yes", answer{}, 200)
				return
			}
		}
	}
	b.t.Fatalf("nobody asks for the last yes to %s", name)
}

func person(t *testing.T, h *protocol.Helm, name string) protocol.Person {
	t.Helper()
	for _, p := range h.People {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no %s in the Helm", name)
	return protocol.Person{}
}

func mate(t *testing.T, p protocol.Person, name string) protocol.Contact {
	t.Helper()
	for _, c := range p.Crew {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no %s in the crew of %s", name, p.Name)
	return protocol.Contact{}
}

func TestSetupWorksOnce(t *testing.T) {
	v := newSite(t, Config{})
	b := v.browser()
	if i := b.do("GET", "/api/v1/info", nil, 200); i["needsSetup"] != true || i["signedIn"] != false {
		t.Errorf("info %v", i)
	}
	old, _ := SetupToken(v.db)
	token, _ := SetupToken(v.db)
	b.do("POST", "/api/v1/setup", answer{"token": old, "home": "H", "name": "N"}, 403)
	b.do("POST", "/api/v1/setup", answer{"token": "", "home": "H", "name": "N"}, 403)
	b.do("POST", "/api/v1/setup", answer{"token": token, "home": "Harbor Street", "name": "Dad", "tz": "Mars/Base"}, 200)
	v.browser().do("POST", "/api/v1/setup", answer{"token": token, "home": "Mine", "name": "Eve"}, 403)
	if i := b.do("GET", "/api/v1/info", nil, 200); i["needsSetup"] != false || i["signedIn"] != true {
		t.Errorf("info %v", i)
	}
	if token, _ := SetupToken(v.db); token != "" {
		t.Error("a server with a home still gives out setup links")
	}
	h := b.helm()
	if h.Home.Name != "Harbor Street" || h.Home.TZ != "UTC" || !person(t, h, "Dad").Captain {
		t.Errorf("got %+v", h.Home)
	}
}

func TestCookie(t *testing.T) {
	v := newSite(t, Config{BehindProxy: true})
	token, _ := SetupToken(v.db)
	body, _ := json.Marshal(answer{"token": token, "home": "H", "name": "N"})
	q, _ := http.NewRequest("POST", v.url+"/api/v1/setup", bytes.NewReader(body))
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("X-Forwarded-Proto", "https")
	res, err := http.DefaultClient.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	c := res.Cookies()[0]
	if c.Name != "__Host-ahoy" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
		t.Errorf("cookie %v", c)
	}
	if res.Header.Get("Content-Security-Policy") == "" {
		t.Error("no content security policy")
	}
}

func TestAnotherWebsiteCannotUseTheCookie(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	q, _ := http.NewRequest("POST", v.url+"/api/v1/bell", strings.NewReader(`{}`))
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("Origin", "https://evil.example")
	q.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := dad.c.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Errorf("got %d", res.StatusCode)
	}
	_, _, err = websocket.Dial(t.Context(), strings.Replace(v.url, "http", "ws", 1)+"/api/v1/phone", &websocket.DialOptions{HTTPClient: dad.c, HTTPHeader: http.Header{"Origin": {"https://evil.example"}}})
	if err == nil {
		t.Error("another website opened a phone connection")
	}
}

func TestPairing(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	id := dad.child("Juniper")
	tablet := dad.pair(id, "app")
	box := dad.pair(id, "bridge")
	for _, b := range []*browser{tablet, box} {
		w := b.open(false)
		m := w.until(protocol.PhoneIs)
		if m.Phone.You.Name != "Juniper" || len(m.Phone.Crew) != 1 || m.Phone.Crew[0].Name != "Dad" {
			t.Errorf("got %+v", m.Phone)
		}
		w.up(protocol.Up{Type: protocol.Watch}) // a child's phone asks for the Helm
		w.up(protocol.Up{Type: protocol.Ping})
		if m := w.when(func(m protocol.Down) bool { return m.Type == protocol.HelmIs || m.Type == protocol.Pong }); m.Type == protocol.HelmIs {
			t.Error("a child sees the Helm")
		}
		w.close()
	}

	// A wrong secret never gets the key, and a no is a no.
	n := v.browser()
	p := n.do("POST", "/api/v1/pair", answer{}, 200)
	wait := fmt.Sprintf("/api/v1/pair/%s/wait", p["id"])
	n.do("POST", wait, answer{"secret": "guess"}, 410)
	dad.do("POST", "/api/v1/pair/decide", answer{"code": p["code"], "no": true}, 200)
	n.do("POST", wait, answer{"secret": p["secret"]}, 403)
	n.do("POST", wait, answer{"secret": p["secret"]}, 410)

	// A phone that was removed hears so and is out.
	h := dad.helm()
	devices := person(t, h, "Juniper").Devices
	if len(devices) != 2 || devices[0].Name != "Kitchen" {
		t.Fatalf("devices %+v", devices)
	}
	w := tablet.open(false)
	w.until(protocol.PhoneIs)
	tablet.do("DELETE", "/api/v1/devices/"+devices[0].ID, nil, 403)
	for _, d := range devices {
		dad.do("DELETE", "/api/v1/devices/"+d.ID, nil, 200)
	}
	w.until(protocol.Unpaired)
	tablet.do("POST", "/api/v1/me/renew", answer{}, 401)
	box.do("POST", "/api/v1/me/renew", answer{}, 401)
}

func TestGuessingIsSlow(t *testing.T) {
	v := newSite(t, Config{})
	b := v.browser()
	limited := false
	for range 80 {
		q, _ := http.NewRequest("POST", v.url+"/api/v1/invite/look", strings.NewReader(`{"token":"guess"}`))
		q.Header.Set("Content-Type", "application/json")
		res, err := b.c.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Error("nobody slowed the guessing down")
	}
}

func TestAFriendsFamilyJoins(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	juniper := dad.child("Juniper")
	token := dad.invite("friend", juniper, "Milo")
	mum := v.browser()
	if l := mum.do("POST", "/api/v1/invite/look", answer{"token": token}, 200); l["home"] != "Harbor Street" || l["name"] != "Milo" {
		t.Errorf("mum sees %v", l)
	}
	mum.do("POST", "/api/v1/invite/use", answer{"token": token, "name": "Mum", "home": "Bakery"}, 400) // no child
	mum.do("POST", "/api/v1/invite/use", answer{"token": token, "name": "Mum", "home": "Bakery", "child": "Milo"}, 200)
	v.browser().do("POST", "/api/v1/invite/use", answer{"token": token, "name": "Eve", "home": "Bad", "child": "Imp"}, 410)
	dad.meet(juniper, "Milo")

	a, b := dad.helm(), mum.helm()
	if len(a.People) != 2 || len(b.People) != 2 {
		t.Errorf("homes must stay apart: %d and %d people", len(a.People), len(b.People))
	}
	milo := mate(t, person(t, a, "Juniper"), "Milo")
	if milo.Home != "Bakery" || milo.Max != 30 || milo.Waiting || milo.Grown {
		t.Errorf("got %+v", milo)
	}
	inMilos := mate(t, person(t, b, "Milo"), "Juniper")

	// Nothing of one home can be read or changed from the other.
	other := person(t, a, "Juniper")
	full, _ := json.Marshal(rules.AlwaysOpen())
	for _, try := range []struct{ method, path, body string }{
		{"PATCH", "/api/v1/people/" + other.ID, `{"name":"Hacked"}`},
		{"DELETE", "/api/v1/people/" + other.ID, `{}`},
		{"PUT", "/api/v1/people/" + other.ID + "/rules", string(full)},
		{"POST", "/api/v1/people/" + other.ID + "/hush", `{"minutes":5}`},
		{"PUT", "/api/v1/people/" + other.ID + "/crew/order", `[]`},
		{"PATCH", "/api/v1/crew/" + milo.ID, `{"always":true}`},
		{"DELETE", "/api/v1/crew/" + milo.ID, `{}`},
		{"PATCH", "/api/v1/devices/" + person(t, a, "Dad").Devices[0].ID, `{"name":"x"}`},
		{"DELETE", "/api/v1/devices/" + person(t, a, "Dad").Devices[0].ID, `{}`},
	} {
		mum.do(try.method, try.path, json.RawMessage(try.body), 404)
	}
	mum.do("POST", "/api/v1/people/"+other.ID+"/crew", answer{"person": person(t, b, "Mum").ID}, 404)
	mum.do("POST", "/api/v1/people/"+person(t, b, "Milo").ID+"/crew", answer{"person": other.ID}, 400)
	mum.do("POST", "/api/v1/invites", answer{"kind": "device", "person": other.ID}, 400)
	mum.do("POST", "/api/v1/invites", answer{"kind": "friend", "person": other.ID, "name": "x"}, 400)

	// Mum takes her yes back: Juniper's side shows it, and she cannot call.
	mum.do("DELETE", "/api/v1/crew/"+inMilos.ID, nil, 200)
	if c := mate(t, person(t, dad.helm(), "Juniper"), "Milo"); !c.Waiting || c.Can {
		t.Errorf("got %+v", c)
	}

	// Another child of Mum's becomes friends too, with the home she has.
	poppy := mum.child("Poppy")
	again := dad.invite("friend", juniper, "Poppy")
	if l := mum.do("POST", "/api/v1/invite/look", answer{"token": again}, 200); len(l["children"].([]any)) != 2 {
		t.Errorf("mum can choose from %v", l["children"])
	}
	v.browser().do("POST", "/api/v1/invite/use", answer{"token": again, "person": poppy}, 400) // not signed in
	mum.do("POST", "/api/v1/invite/use", answer{"token": again, "person": poppy}, 200)
	dad.meet(juniper, "Poppy")
	mate(t, person(t, dad.helm(), "Juniper"), "Poppy")
	mate(t, person(t, mum.helm(), "Poppy"), "Juniper")
}

func TestGuestsAndCaptains(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	juniper, otto := dad.child("Juniper"), dad.child("Otto")
	gran := v.browser()
	gran.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("guest", juniper, "Gran")}, 200)
	h := dad.helm()
	if g := mate(t, person(t, h, "Juniper"), "Gran"); g.Always || !g.Grown {
		t.Errorf("got %+v", g)
	}
	for _, c := range person(t, h, "Otto").Crew {
		if c.Name == "Gran" {
			t.Error("Gran was invited for Juniper only")
		}
	}
	gran.do("POST", "/api/v1/people", answer{"name": "x"}, 403)
	gran.do("POST", "/api/v1/people/"+otto+"/hush", answer{"minutes": 5}, 403)
	gran.do("POST", "/api/v1/pair/look", answer{"code": "123456"}, 403)

	co := v.browser()
	co.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("captain", "", "Papa"), "name": "Papa"}, 200)
	h = co.helm()
	mate(t, person(t, h, "Otto"), "Papa")
	papa := person(t, h, "Papa")
	co.do("PATCH", "/api/v1/people/"+papa.ID, answer{"captain": false}, 200)
	co.helm() // still a captain: nobody locks themselves out
	dad.do("PATCH", "/api/v1/people/"+papa.ID, answer{"captain": false}, 200)
	co.do("POST", "/api/v1/people", answer{"name": "x"}, 403)
	co.do("DELETE", "/api/v1/people/"+papa.ID, nil, 403)
	dad.do("DELETE", "/api/v1/people/"+person(t, h, "Dad").ID, nil, 409)

	// A captain who lost every phone gets in with a link from the server itself.
	token, p, err := CaptainLink(v.db, "dad")
	if err != nil || p.Name != "Dad" {
		t.Fatal(p, err)
	}
	back := v.browser()
	back.do("POST", "/api/v1/invite/use", answer{"token": token}, 200)
	if n := len(person(t, back.helm(), "Dad").Devices); n != 2 {
		t.Errorf("%d phones", n)
	}
	if _, _, err := CaptainLink(v.db, "Otto"); err == nil {
		t.Error("a child got a captain's link")
	}
}

// wav makes a plain recording of some seconds.
func wav(seconds int) []byte {
	n := seconds * 16000
	b := append([]byte("RIFF\x00\x00\x00\x00WAVEfmt "), make([]byte, 28+n)...)
	le := binary.LittleEndian
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1)
	le.PutUint16(b[22:], 1)
	le.PutUint32(b[24:], 8000)
	le.PutUint32(b[28:], 16000)
	copy(b[36:], "data")
	le.PutUint32(b[40:], uint32(n))
	return b
}

func TestMessages(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	id := dad.child("Juniper")
	open, _ := json.Marshal(rules.AlwaysOpen())
	dad.do("PUT", "/api/v1/people/"+id+"/rules", json.RawMessage(open), 200)
	tablet := dad.pair(id, "app")
	gran := v.browser()
	gran.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("guest", id, "Gran")}, 200)

	gran.do("POST", "/api/v1/messages", wav(3), 403) // out of the blue
	g := gran.open(false)
	defer g.close()
	crew := g.until(protocol.PhoneIs).Phone.Crew
	g.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Contact: crew[0].ID}})
	if s := g.until(protocol.Stop); s.Why != protocol.WhyOffline || s.Message != messageLong {
		t.Fatalf("got %+v", s)
	}
	gran.do("POST", "/api/v1/messages", []byte("RIFF, honest"), 400)
	gran.do("POST", "/api/v1/messages", wav(messageLong+30), 400)
	v.s.free = func() (int64, bool) { return littleRoom - 1, true }
	gran.do("POST", "/api/v1/messages", wav(3), 507)
	if !dad.helm().Server.Full {
		t.Error("the Helm doesn't say that the disk is full")
	}
	v.s.free = v.db.Room
	m := gran.do("POST", "/api/v1/messages", wav(3), 200)["id"].(string)
	gran.do("POST", "/api/v1/messages", wav(3), 403) // one ticket, one message
	gran.do("GET", "/api/v1/messages/"+m+"/sound", nil, 404)

	h := person(t, dad.helm(), "Juniper")
	if len(h.Messages) != 1 || h.Messages[0].From.Name != "Gran" || h.Messages[0].Seconds != 3 {
		t.Fatalf("got %+v", h.Messages)
	}
	dad.do("GET", "/api/v1/messages/"+m+"/sound", nil, 200)
	dad.do("POST", "/api/v1/messages/"+m+"/heard", nil, 200)
	if person(t, dad.helm(), "Juniper").Messages[0].Heard {
		t.Error("dad's listening used the message up")
	}
	tablet.do("GET", "/api/v1/messages/"+m+"/sound", nil, 200)
	tablet.do("POST", "/api/v1/messages/"+m+"/heard", nil, 200)
	if !person(t, dad.helm(), "Juniper").Messages[0].Heard {
		t.Error("not marked as heard")
	}
	tablet.do("DELETE", "/api/v1/messages/"+m, nil, 200)
	dad.do("GET", "/api/v1/messages/"+m+"/sound", nil, 404)
}

func TestACallOverTheWire(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	id := dad.child("Juniper")
	tablet := dad.pair(id, "app")
	d, j := dad.open(true), tablet.open(false)
	defer d.close()
	defer j.close()
	crew := j.until(protocol.PhoneIs).Phone.Crew
	d.until(protocol.HelmIs)
	j.up(protocol.Up{Type: protocol.Dial, Ref: "1", To: &protocol.Target{Contact: crew[0].ID}}) // dad is always allowed
	r := d.until(protocol.Ring)
	d.up(protocol.Up{Type: protocol.Answer, Call: r.Call})
	d.until(protocol.Join)
	j.until(protocol.Join)
	d.up(protocol.Up{Type: protocol.Media, Call: r.Call, State: "connected"})
	j.up(protocol.Up{Type: protocol.Media, Call: r.Call, State: "connected"})
	live := d.when(func(m protocol.Down) bool { return m.Type == protocol.HelmIs && len(m.Helm.Live) == 2 })
	if c := live.Helm.Live[0]; c.State != "live" {
		t.Errorf("got %+v", c)
	}
	dad.do("POST", "/api/v1/calls/"+r.Call+"/end", answer{}, 200)
	if s := j.until(protocol.Stop); s.Why != protocol.WhyCaptain {
		t.Errorf("got %+v", s)
	}
	end := d.when(func(m protocol.Down) bool {
		return m.Type == protocol.HelmIs && len(m.Helm.Live) == 0 && len(m.Helm.Log) > 0
	})
	if l := end.Helm.Log[0]; l.Why != protocol.WhyCaptain || l.Seconds == 0 {
		t.Errorf("log %+v", l)
	}

	// Removing a person ends what they were doing.
	j.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Contact: crew[0].ID}})
	d.until(protocol.Ring)
	dad.do("DELETE", "/api/v1/people/"+id, nil, 200)
	d.until(protocol.Stop)
	if u := j.until(protocol.Unpaired); u.Say == "" {
		t.Error("no words for a phone that was removed")
	}
}

func TestLineSettings(t *testing.T) {
	trunk := &fakeTrunk{down: map[string]bool{}}
	v := newSite(t, Config{Trunk: trunk})
	dad := v.setup("Harbor Street", "Dad")
	id := dad.child("Juniper")
	line := answer{"name": "Phone company", "server": "sip.example.com", "user": "100", "password": "hunter2hunter2", "rings": []string{id, "nobody"}}
	dad.do("POST", "/api/v1/people/"+id+"/crew", answer{"name": "Aunt Rose", "number": "505 555 0142"}, 400) // no line yet
	for k, bad := range map[string]any{"server": "sip.example.com/x\r\nVia: y", "user": "1 00", "transport": "pigeon", "name": ""} {
		l := answer{"name": "n", "server": "h", "user": "u"}
		l[k] = bad
		dad.do("POST", "/api/v1/lines", l, 400)
	}
	line["emergency"] = true
	dad.do("POST", "/api/v1/lines", line, 400) // 911 needs an address first
	delete(line, "emergency")
	l := dad.do("POST", "/api/v1/lines", line, 200)["id"].(string)
	dad.do("POST", "/api/v1/lines", line, 409) // the button was pressed twice
	got := dad.helm().Lines[0]
	if j := toJSON(dad.helm()); strings.Contains(j, "hunter2") {
		t.Error("the password comes back out")
	}
	if got.Emergency || len(got.Rings) != 1 || got.State != "ready" {
		t.Errorf("a new line: %+v", got)
	}
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"address": "12 Harbor Street, Springfield", "emergency": true}, 200)
	if got := dad.helm().Lines[0]; !got.Emergency || got.Confirmed == nil {
		t.Errorf("911 should be on now: %+v", got)
	}
	for _, x := range [][2]string{{"020 7946 0018", "442079460018"}, {"+44 20 7946 0018", "442079460018"}, {"+1 646 555 0123", "16465550123"}} {
		dad.do("PATCH", "/api/v1/lines/"+l, answer{"number": x[0], "country": "44"}, 200)
		if n := dad.helm().Lines[0].Number; n != x[1] {
			t.Errorf("%q in London is %q", x[0], n)
		}
	}
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"number": "20 7946 0018", "country": "44"}, 400) // with the country or without?
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"number": "", "country": "1"}, 200)
	for _, n := range []string{"555 01", "555-0123", "646 555 012", "1 646 555 012", "146 555 0123", "+1 646 555 012"} { // nobody could call these
		dad.do("PATCH", "/api/v1/lines/"+l, answer{"number": n}, 400)
	}
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"number": "+44 20 7946 0018"}, 200)
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"name": "London"}, 200)
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"number": "(646) 555-0123"}, 200)
	if n := dad.helm().Lines[0].Number; n != "16465550123" {
		t.Errorf("the number is %q", n)
	}
	for _, x := range [][2]string{{"1 (555) 555-0911", "15555550911"}, {"933", ""}, {"555 555 0911", "15555550911"}, {"", ""}, {"4443", "4443"}} {
		dad.do("PATCH", "/api/v1/lines/"+l, answer{"testNumber": x[0]}, 200)
		if got := dad.helm().Lines[0].TestNumber; got != x[1] {
			t.Errorf("the test line %q is %q", x[0], got)
		}
	}
	// Nothing that could bring help, nothing that goes another way than 911 does, and nothing that isn't a number.
	for _, n := range []string{"911", "1911", "+1 911", "9911", "11911", "112", "9933", "12", "1 555 555 0911 0911 0911"} {
		dad.do("PATCH", "/api/v1/lines/"+l, answer{"testNumber": n}, 400)
	}
	// The number that others see, the way people write it.
	for _, x := range [][2]string{{"(646) 555-0123", "6465550123"}, {"+1 646.555.0123", "+16465550123"}, {"100", "100"}, {"front-desk", "front-desk"}, {"", ""}} {
		dad.do("PATCH", "/api/v1/lines/"+l, answer{"callerId": x[0]}, 200)
		if got := dad.helm().Lines[0].CallerID; got != x[1] {
			t.Errorf("shows %q for %q", got, x[0])
		}
	}
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"callerId": "home phone"}, 400)
	// A test call and a captain's word are worth nothing once the address or the account is another one, or when the
	// address was wrong. 911 stays on for a family that moves, but not over an account that may know no address.
	for _, x := range []struct {
		change   answer
		same, on bool
	}{
		{answer{"address": "13 Harbor Street, Springfield"}, false, true},
		{answer{"wrong": true}, false, true},
		{answer{"name": "Home number"}, true, true},
		{answer{"testNumber": "4443"}, true, true},
		{answer{"callerId": "646 555 0123"}, false, true},
		{answer{"number": "(646) 555-0124"}, false, true},
		{answer{"number": "646 555 0124", "callerId": "6465550123"}, true, true},
		{answer{"number": ""}, false, true},
		{answer{"number": "646 555 0123"}, true, true},
		{answer{"address": "14 Harbor Street, Springfield", "emergency": true}, false, true},
		{answer{"user": "200"}, false, false},
	} {
		dad.do("PATCH", "/api/v1/lines/"+l, answer{"emergency": true}, 200)
		v.s.mu.Lock()
		err := v.s.save("test", func(tx *store.Tx) error { return tx.LineTested(l, time.Now()) })
		v.s.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		dad.do("PATCH", "/api/v1/lines/"+l, x.change, 200)
		if got := dad.helm().Lines[0]; (got.Tested != nil) != x.same || got.Emergency != x.on || (got.Confirmed != nil) != (x.same || x.change["emergency"] != nil) {
			t.Errorf("after %v: %+v", x.change, got)
		}
	}
	// The test line belongs to a calling service, too.
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"server": "sip.example.net"}, 200)
	if n := dad.helm().Lines[0].TestNumber; n != "" {
		t.Errorf("the test line of the other calling service is still there: %q", n)
	}
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"emergency": true}, 200)
	v.s.mu.Lock()
	err := v.s.save("test", func(tx *store.Tx) error { return tx.LineTested(l, time.Now()) })
	v.s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"emergency": false}, 200)
	if got := dad.helm().Lines[0]; got.Tested != nil {
		t.Errorf("an old test call can switch 911 on again: %+v", got)
	}
	var said []string
	if err := v.db.Do(func(tx *store.Tx) error {
		owner, _, _ := tx.Setting(store.OwnerKey)
		list, err := tx.Changes(string(owner), 50)
		for _, c := range list {
			said = append(said, c.Say)
		}
		return err
	}); err != nil || !slices.Contains(said, "switched on 911 for the phone line Phone company") || !slices.Contains(said, "switched off 911 for the phone line Home number") {
		t.Errorf("the captains don't read about 911: %q %v", said, err)
	}
	dad.do("POST", "/api/v1/people/"+id+"/crew", answer{"name": "Aunt Rose", "number": "505 555 0142"}, 200)
	dad.do("POST", "/api/v1/people/"+id+"/crew", answer{"name": "Rose", "number": "+1 (505) 555-0142"}, 409)
	dad.do("POST", "/api/v1/people/"+id+"/crew", answer{"name": "Help", "number": "911"}, 400)
	// Who rings: a kid who comes later joins, and two switches don't undo each other.
	mia := dad.child("Mia")
	if got := dad.helm().Lines[0].Rings; !slices.Equal(got, []string{id, mia}) {
		t.Errorf("rings %v", got)
	}
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"ring": map[string]bool{id: false}}, 200)
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"ring": map[string]bool{"nobody": true, mia: true}}, 200)
	if got := dad.helm().Lines[0].Rings; !slices.Equal(got, []string{mia}) {
		t.Errorf("rings %v", got)
	}
	// "Try again" with the same password signs in again, but only if the line doesn't work.
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"user": "200"}, 200)
	trunk.down[l] = true
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"name": "Phone"}, 200)
	dad.do("PATCH", "/api/v1/lines/"+l, answer{"user": "200"}, 200)
	if !slices.Equal(trunk.again, []string{l}) {
		t.Errorf("connected anew: %v", trunk.again)
	}
	dad.do("DELETE", "/api/v1/lines/"+l, nil, 200)
	if n := len(dad.helm().Lines); n != 0 {
		t.Errorf("%d lines left", n)
	}
}

func TestVisitorAddress(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 9.9.9.9")
	if ip := New(Config{}).ip(r); ip != "10.0.0.1" {
		t.Errorf("a header was believed without a proxy: %s", ip)
	}
	if ip := New(Config{BehindProxy: true}).ip(r); ip != "9.9.9.9" {
		t.Errorf("got %s", ip)
	}
	r.Header.Del("X-Forwarded-For")
	r.RemoteAddr = "[2001:db8:1:2:3:4:5:6]:99"
	if ip := New(Config{}).ip(r); ip != "2001:db8:1:2::" {
		t.Errorf("got %s", ip)
	}
}

func TestLimiterRefills(t *testing.T) {
	var l limiter
	for l.spend("x", 10) {
	}
	l.left["x"].at = time.Now().Add(-11 * time.Second)
	if !l.spend("x", 10) {
		t.Error("the allowance does not come back")
	}
}

func TestOwnFlag(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	id := dad.do("POST", "/api/v1/people", answer{"name": "Juniper"}, 200)["id"].(string)
	h := dad.helm()
	j, d := person(t, h, "Juniper"), person(t, h, "Dad")
	if j.Flag.P == "" || j.Flag.P == d.Flag.P {
		t.Fatalf("Juniper starts with %+v, Dad has %+v", j.Flag, d.Flag)
	}
	tablet := dad.pair(id, "app")
	w := tablet.open(false)
	defer w.close()
	if w.until(protocol.PhoneIs).Phone.You.Chose {
		t.Error("nobody has picked a flag yet")
	}
	mine := protocol.Flag{P: "ghost", A: "lagoon", B: "sail"}
	tablet.do("PUT", "/api/v1/me/flag", d.Flag, 409) // Dad flies that one
	tablet.do("PUT", "/api/v1/me/flag", protocol.Flag{P: "ghost", A: "sail", B: "sail"}, 400)
	tablet.do("PUT", "/api/v1/me/flag", protocol.Flag{P: "<b>", A: "sail", B: "rum"}, 400)
	tablet.do("PUT", "/api/v1/me/flag", mine, 200)
	if you := w.until(protocol.PhoneIs).Phone.You; !you.Chose || you.Flag != mine {
		t.Errorf("got %+v", you)
	}
	dad.do("PATCH", "/api/v1/people/"+id, answer{"look": answer{"lock": "yes"}}, 200)
	tablet.do("PUT", "/api/v1/me/flag", mine, 403)
}

func TestAskingTheCaptains(t *testing.T) {
	v := newSite(t, Config{})
	dad, other := v.setup("Harbor Street", "Dad"), v.browser()
	id := dad.child("Juniper")
	tablet := dad.pair(id, "app")
	other.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("friend", id, "Milo"), "name": "Kim", "home": "Mill Lane", "child": "Milo"}, 200)
	dad.meet(id, "Milo")
	d, j := dad.open(false), tablet.open(false)
	defer d.close()
	defer j.close()

	tablet.do("POST", "/api/v1/me/asks", answer{"kind": "pony"}, 400)
	tablet.do("POST", "/api/v1/me/asks", answer{"kind": "friend"}, 400)
	dad.do("POST", "/api/v1/me/asks", answer{"kind": "time"}, 400)
	tablet.do("POST", "/api/v1/me/asks", answer{"kind": "friend", "name": "Zoe"}, 200)
	tablet.do("POST", "/api/v1/me/asks", answer{"kind": "friend", "name": "zoe"}, 409)
	tablet.do("POST", "/api/v1/me/asks", answer{"kind": "time"}, 200)
	if m := d.until(protocol.Bell); m.Why != "ask" || m.Say != "Juniper would like to call Zoe." {
		t.Errorf("got %+v", m)
	}
	asks := person(t, dad.helm(), "Juniper").Asks
	if len(asks) != 2 || asks[0].Name != "Zoe" || asks[1].Kind != "time" {
		t.Fatalf("got %+v", asks)
	}
	// Nobody but the captains of this home can answer.
	other.do("DELETE", "/api/v1/asks/"+asks[0].ID, nil, 404)
	other.do("POST", "/api/v1/people/"+id+"/open", answer{"minutes": 15}, 404)
	tablet.do("POST", "/api/v1/people/"+id+"/open", answer{"minutes": 15}, 403)
	tablet.do("DELETE", "/api/v1/asks/"+asks[0].ID, nil, 403)
	other.do("DELETE", "/api/v1/me/asks/"+asks[0].ID, nil, 404)

	dad.do("POST", "/api/v1/people/"+id+"/open", answer{"minutes": 15}, 200)
	if m := j.until(protocol.Bell); m.Why != "yes" || !strings.HasPrefix(m.Say, "Dad says yes: your whole crew can call until ") {
		t.Errorf("got %+v", m)
	}
	if h := person(t, dad.helm(), "Juniper"); len(h.Asks) != 1 || h.Now.Open == nil {
		t.Errorf("got %+v %+v", h.Now, h.Asks)
	}

	dad.do("POST", "/api/v1/invites", answer{"kind": "friend", "person": id, "name": "Zoe", "ask": asks[0].ID}, 200)
	if m := j.until(protocol.Bell); m.Why != "yes" || !strings.HasPrefix(m.Say, "Dad said yes to Zoe.") {
		t.Errorf("got %+v", m)
	}
	no := tablet.do("POST", "/api/v1/me/asks", answer{"kind": "friend", "name": "Max"}, 200)["id"].(string)
	dad.do("DELETE", "/api/v1/asks/"+no, nil, 200)
	if m := j.until(protocol.Bell); m.Why != "no" || m.Say != "Dad said not now to Max." {
		t.Errorf("got %+v", m)
	}
	if left := person(t, dad.helm(), "Juniper").Asks; len(left) != 0 {
		t.Errorf("still open: %+v", left)
	}
}

func TestRecentCalls(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	id := dad.child("Juniper")
	open, _ := json.Marshal(rules.AlwaysOpen())
	dad.do("PUT", "/api/v1/people/"+id+"/rules", json.RawMessage(open), 200)
	tablet := dad.pair(id, "app")
	j := tablet.open(false)
	defer j.close()
	crew := j.until(protocol.PhoneIs).Phone.Crew
	j.up(protocol.Up{Type: protocol.Dial, Ref: "1", To: &protocol.Target{Contact: crew[0].ID}})
	j.until(protocol.Stop) // his phone is off
	// Receive the refresh before waiting for a refusal. It can arrive before
	// the second dial reaches the server, in which case until would discard it.
	now := j.when(func(m protocol.Down) bool { return m.Type == protocol.PhoneIs && len(m.Phone.Calls) > 0 }).Phone
	j.up(protocol.Up{Type: protocol.Dial, Ref: "2", To: &protocol.Target{Digits: "5551234"}})
	j.until(protocol.Refused) // nobody they know
	if len(now.Calls) != 1 || !now.Calls[0].Out || now.Calls[0].Peer.Contact != crew[0].ID || now.Calls[0].Why != protocol.WhyOffline {
		t.Errorf("Juniper sees %+v", now.Calls)
	}
	if len(now.Today) != 1 || now.Today[0].Who != rules.Everyone {
		t.Errorf("today is %+v", now.Today)
	}
	d := dad.open(false)
	defer d.close()
	if c := d.until(protocol.PhoneIs).Phone.Calls; len(c) != 1 || c[0].Out || c[0].Peer.Name != "Juniper" {
		t.Errorf("Dad sees %+v", c)
	}
}

func TestWave(t *testing.T) {
	b := wav(2) // silence, 16 kHz
	n := (len(b) - 44) / 2
	for i := n / 2; i < n; i++ {
		b[44+2*i], b[45+2*i] = 0, byte(16*(i%2)) // the second half is loud
	}
	if w := wave(b); w != strings.Repeat("0", waveLong/2)+strings.Repeat("9", waveLong/2) {
		t.Errorf("16-bit sound looks like %s", w)
	}
	b[20], b[21] = 7, 0
	x := b[44:]
	for i := range x {
		x[i] = 0xff // silence in mu-law
		if i < len(x)/2 {
			x[i] = 0x80 | byte(i%2)<<7 // as loud as it gets
		}
	}
	if w := wave(b); w != strings.Repeat("9", waveLong/2)+strings.Repeat("0", waveLong/2) {
		t.Errorf("mu-law sound looks like %s", w)
	}
}
