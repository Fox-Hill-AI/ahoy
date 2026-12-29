package server

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/Fox-Hill-AI/ahoy/internal/update"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// pretender notes what it is asked for.
type pretender struct {
	mu   sync.Mutex
	did  []string
	err  error
	now  protocol.Update
	sent string
}

func (p *pretender) do(what string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.did = append(p.did, what)
	return p.err
}

func (p *pretender) Now() protocol.Update { p.mu.Lock(); defer p.mu.Unlock(); return p.now }
func (p *pretender) Look(hurry bool) {
	if hurry {
		_ = p.do("look")
	}
}
func (p *pretender) Install(v string) error { return p.do("install " + v) }
func (p *pretender) Back() error            { return p.do("back") }
func (p *pretender) Seen() error            { return p.do("seen") }
func (p *pretender) Take(in io.Reader, size int64) error {
	b, err := io.ReadAll(in)
	p.sent = string(b)
	return errors.Join(err, p.do("take"))
}

func (p *pretender) last() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.did) == 0 {
		return ""
	}
	return p.did[len(p.did)-1]
}

func TestUpdates(t *testing.T) {
	p := &pretender{now: protocol.Update{New: "0.5.0", Files: true}}
	v := newSite(t, Config{Box: "box", Update: p})
	dad := v.setup("Harbor Street", "Dad")
	kid := dad.pair(dad.child("Mia"), "app")
	eve := v.browser() // a captain, but of another family
	eve.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("friend", dad.child("Finn"), "Leo"), "name": "Eve", "home": "Next door", "child": "Leo"}, 200)
	if u := dad.helm().Server.Update; u == nil || u.New != "0.5.0" || !u.Files {
		t.Fatal("the captain doesn't see it", u)
	}
	send := func(who *browser, want int) {
		t.Helper()
		r, _ := http.NewRequest("PUT", v.url+"/api/v1/update/file", strings.NewReader("a program"))
		r.Header.Set("Content-Type", "application/octet-stream")
		w, err := who.c.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		w.Body.Close()
		if w.StatusCode != want {
			t.Fatal("sending a file:", w.Status)
		}
	}
	for _, x := range []struct {
		who  *browser
		code int
	}{{kid, 403}, {eve, 403}, {v.browser(), 401}} {
		x.who.do("POST", "/api/v1/update/look", answer{}, x.code)
		x.who.do("POST", "/api/v1/update", answer{"version": "0.5.0"}, x.code)
		x.who.do("DELETE", "/api/v1/update/trial", nil, x.code)
		x.who.do("DELETE", "/api/v1/update/back", nil, x.code)
		send(x.who, x.code)
	}
	if u := eve.helm().Server.Update; u != nil || p.last() != "" {
		t.Fatal("another family has a say in it:", u, p.did)
	}

	for _, x := range []struct{ how, path, did string }{
		{"POST", "update/look", "look"}, {"POST", "update", "install 0.5.0"}, {"DELETE", "update/trial", "back"}, {"DELETE", "update/back", "seen"},
	} {
		var in answer
		if x.how == "POST" {
			in = answer{"version": "0.5.0"}
		}
		dad.do(x.how, "/api/v1/"+x.path, in, 200)
		if p.last() != x.did {
			t.Errorf("%s %s did %q", x.how, x.path, p.last())
		}
	}
	send(dad, 200)
	if p.sent != "a program" || p.last() != "take" {
		t.Errorf("%q came, did %q", p.sent, p.last())
	}
	p.err = update.ErrNoAhoy
	send(dad, 400)
	p.err = errors.New("disk 7 is on fire")
	send(dad, 500)

	// Everybody at the Helm can read later who did it.
	for _, want := range []string{"started the update to Ahoy 0.5.0", "sent a test build of Ahoy to the box", "went back to the version of Ahoy from before"} {
		said(t, v.changes("Dad"), "Dad", want)
	}
}

// TestNoUpdates: where nobody can start another version, there is nothing to see and nothing to do.
func TestNoUpdates(t *testing.T) {
	v := newSite(t, Config{})
	dad := v.setup("Harbor Street", "Dad")
	if u := dad.helm().Server.Update; u != nil {
		t.Error(u)
	}
	dad.do("POST", "/api/v1/update", answer{"version": "0.5.0"}, 404)
}

func TestBuildOf(t *testing.T) {
	one := fstest.MapFS{"a.js": {Data: []byte("1")}, "b.js": {Data: []byte("2")}}
	two := fstest.MapFS{"a.js": {Data: []byte("12")}, "b.js": {Data: []byte("")}}
	if a, b := buildOf(one), buildOf(two); a == b || len(a) != 12 || a != buildOf(one) {
		t.Error(a, b)
	}
}
