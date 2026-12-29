//go:build linux

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/outside/harbor"
	"github.com/Fox-Hill-AI/ahoy/line/simline"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// nextAhoy is a small program that the box takes for an Ahoy, because it has the same name.
func nextAhoy(t *testing.T) []byte {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"go.mod": "module github.com/Fox-Hill-AI/ahoy\n\ngo 1.24\n", "cmd/ahoy/main.go": "package main\n\nfunc main() {}\n"} {
		at := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	c := exec.Command("go", "build", "-o", "new", "./cmd/ahoy")
	c.Dir, c.Env = dir, append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=")
	if say, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, say)
	}
	b, err := os.ReadFile(filepath.Join(dir, "new"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestUpdateFromTheHelm goes the whole way with a real box and a real keeper: a captain sends a program, the box waits for
// the end of a call, and the new one has to do what the old one did. This one doesn't. A phone that somebody made is there, too.
func TestUpdateFromTheHelm(t *testing.T) {
	program := nextAhoy(t)
	s := newSlip(t)
	s.runs("card")
	w := harbor.New(t)
	hall := simline.New("hall")
	var mom *cell
	box := func() *plugged {
		if mom != nil {
			mom.c.CloseIdleConnections() // they lead to the box from before
		}
		return plugInWith(t, w, func(g *given) { g.dir, g.keeper, g.tests = s.home, s.k.Dir, true }, hall)
	}
	p := box()
	p.until("the box", func(s gangway.State) bool { return s.Here != "" })
	p.press("address", nil)
	w.SignIn(p.until("the page at Tailscale", func(s gangway.State) bool { return s.URL != "" }).URL)
	p.until("the page to allow the address", func(s gangway.State) bool { return s.Step == "turn-on" && s.URL != "" })
	w.Allow()
	_, token, _ := strings.Cut(p.until("the link for the first captain", func(s gangway.State) bool { return s.Link != "" }).Link, "#setup=")
	mom = newCell(t, w)
	mom.do("POST", "setup", map[string]any{"token": token, "name": "Mom", "home": "Harbor Street", "tz": "UTC"}, nil)
	june, home := newTin(t, "Junes tin can"), &http.Client{}
	if err := june.tie(home, p.at); err != nil {
		t.Fatal(err)
	}
	june.becomes(protocol.LineNew)
	june.lift()
	var numbers []string
	within(t, 10*time.Second, "the numbers of the homemade phone", func() bool {
		numbers = regexp.MustCompile(`numbers="(\d+) (\d+)"`).FindStringSubmatch(p.log.String())
		return numbers != nil
	})
	mom.do("POST", "pair/decide", map[string]any{"code": numbers[1] + numbers[2], "person": mom.helm().People[0].ID}, nil)
	june.becomes(protocol.LineReady)
	june.hang()
	send := func(b []byte) (say string) {
		r, _ := http.NewRequest("PUT", "https://"+harbor.Name+"/api/v1/update/file", strings.NewReader(string(b)))
		r.Header.Set("Content-Type", "application/octet-stream")
		a, err := mom.c.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer a.Body.Close()
		var x struct{ Say string }
		if err := json.NewDecoder(a.Body).Decode(&x); err != nil {
			t.Fatal(err)
		}
		return x.Say
	}
	shows := func(state string) *protocol.Update {
		t.Helper()
		var u *protocol.Update
		within(t, 20*time.Second, "the Helm to show "+state, func() bool { u = mom.helm().Server.Update; return u != nil && u.State == state })
		return u
	}
	if u := shows(""); !u.Files || !u.Off || u.Test || u.Back != "" {
		t.Errorf("%+v", u)
	}
	if say := send([]byte("a picture of a ship")); !strings.Contains(say, "no Ahoy program") {
		t.Errorf("it says %q", say)
	}

	hall.Lift()
	if say := send(program); say != "" {
		t.Fatal(say)
	}
	if u := shows("waiting"); u.New != "test" {
		t.Errorf("%+v", u)
	}
	if b, err := os.ReadFile(filepath.Join(s.home, "box.json")); err != nil || !strings.Contains(string(b), `"worked": "way-in homemade keys:hall keys:made-`) {
		t.Errorf("what works before the update: %s, %v", b, err)
	}
	select {
	case <-p.done:
		t.Fatal("it cut somebody off")
	case <-time.After(3 * time.Second):
	}
	june.lift()
	time.Sleep(time.Second)
	hall.Hang()
	select {
	case <-p.done:
		t.Fatal("it cut somebody off who wants to dial on a homemade phone")
	case <-time.After(6 * time.Second):
	}
	june.hang()
	select {
	case <-p.done:
	case <-time.After(15 * time.Second):
		t.Fatal("it doesn't start again")
	}

	// The new one. In truth it's the same box again, and people can't get in from outside for a while.
	s.runs(string(program))
	w.Open.Store(false)
	p = box()
	at := strings.TrimPrefix(p.at, "http://")
	within(t, 20*time.Second, "the box to say what is missing", func() bool {
		h := wellAt(t.Context(), at, 5*time.Second)
		return h.why != nil && strings.Contains(h.why.Error(), wayIn) && h.Lost
	})
	w.Open.Store(true)
	within(t, 60*time.Second, "the box to miss the homemade phone", func() bool {
		h := wellAt(t.Context(), at, 5*time.Second)
		return h.why != nil && strings.Contains(h.why.Error(), aMade)
	})
	if err := june.tie(home, p.at); err != nil {
		t.Fatal(err)
	}
	june.becomes(protocol.LineReady)
	within(t, 60*time.Second, "the box to be well", func() bool { return wellAt(t.Context(), at, 5*time.Second).why == nil })
	june.cut() // somebody switches it off, and that isn't the new version's fault
	time.Sleep(time.Second)
	if why := wellAt(t.Context(), at, 5*time.Second).why; why != nil {
		t.Error("without the homemade phone:", why)
	}
	outside := func() bool { _, err := w.Get(t.Context(), harbor.Name, "/"); return err == nil }
	within(t, 20*time.Second, "people to get in", outside)
	shows("trying")
	mom.do("PATCH", "home", map[string]any{"name": "New Street"}, nil)

	// After a few minutes somebody notices that it isn't well after all.
	s.must(s.k.Bad("a test", true))
	p.stop()
	s.runs("card")
	p = box()
	within(t, 20*time.Second, "people to get in again", outside)
	if u := shows(""); u.Back != "test" {
		within(t, 10*time.Second, "the Helm to say that it went back", func() bool { return mom.helm().Server.Update.Back == "test" })
	}
	if h := mom.helm(); h.Home.Name != "Harbor Street" {
		t.Errorf("the family is called %q: that isn't how it was before the update", h.Home.Name)
	}
	mom.do("DELETE", "update/back", nil, nil)
	if u := shows(""); u.Back != "" {
		t.Errorf("%+v", u)
	}

	// The next one never gets its trial, because nobody may send any more. That isn't its fault.
	if say := send(program); say != "" {
		t.Fatal(say)
	}
	select {
	case <-p.done:
	case <-time.After(15 * time.Second):
		t.Fatal("it doesn't start again")
	}
	s.k.Tests = false
	s.runs("card")
	p = box()
	within(t, 20*time.Second, "the box to see that nothing has changed", func() bool {
		b, err := os.ReadFile(filepath.Join(s.home, "box.json"))
		return err == nil && !strings.Contains(string(b), `"next"`)
	})
	within(t, 20*time.Second, "people to get in once more", outside)
	if u := shows(""); u.Back != "" {
		t.Errorf("%+v", u)
	}
}
