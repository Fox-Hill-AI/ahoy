package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
	"github.com/Fox-Hill-AI/ahoy/internal/hat"
	"github.com/Fox-Hill-AI/ahoy/internal/sipline"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// TestWell: whoever looks after the box learns when a part of it doesn't run, although the page is there.
func TestWell(t *testing.T) {
	home := netip.MustParsePrefix("192.168.1.20/24")
	db, err := open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		what string
		b    *box
		well bool
	}{
		{"no network yet", &box{began: time.Now()}, false},
		{"no network", &box{began: time.Now().Add(-noCable)}, true},
		{"no telephones", &box{us: home}, false},
		{"nobody has set it up", &box{us: home, bridge: &bridge.Bridge{}}, true},
		{"it waits for its address", &box{us: home, bridge: &bridge.Bridge{}, kept: kept{Where: here}}, true},
		{"no server", &box{us: home, bridge: &bridge.Bridge{}, kept: kept{Where: here, Name: "ahoy.example"}}, false},
		{"all is there", &box{us: home, bridge: &bridge.Bridge{}, now: &company{}, kept: kept{Where: here, Name: "ahoy.example"}}, true},
		{"on somebody else's Ahoy", &box{us: home, bridge: &bridge.Bridge{}, kept: kept{Where: there, Server: "https://ahoy.example"}}, true},
	} {
		c.b.db = db
		if err := c.b.Well(); (err == nil) != c.well {
			t.Errorf("%s: %v", c.what, err)
		}
	}
	all := &box{given: given{log: slog.New(slog.DiscardHandler)}, db: db, us: home, bridge: &bridge.Bridge{}}
	if err := all.Well(); err != nil {
		t.Error("it is well:", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if all.Well() == nil || (wrecked{}).Well() == nil {
		t.Error("the family's data can't be read")
	}
}

// TestWellWithABoard: a sound board on top is a telephone without an adapter. And one that doesn't work is no reason to
// take a new version back: the page still says what is wrong.
func TestWellWithABoard(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	at := ln.Addr().String()
	ln.Close()
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- lives(ctx, given{dir: t.TempDir(), listen: at, loopback: true, self: &hat.Config{Sound: "no-such-card"}, log: slog.New(slog.DiscardHandler)})
	}()
	well := func() bool {
		r, err := http.Get("http://" + at + "/healthz") //nolint:noctx // our own box
		if err != nil {
			return false // still starting
		}
		r.Body.Close()
		return r.StatusCode == http.StatusOK
	}
	within(t, 20*time.Second, "the box to be well", well)
	for range 20 {
		time.Sleep(100 * time.Millisecond)
		if !well() {
			t.Fatal("it isn't well any more")
		}
	}
	stop()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

type noServer struct{}

func (noServer) LineChanged() {}
func (noServer) FromLine(_, _, _ string, _ func(protocol.Down)) (func(protocol.Up), error) {
	return nil, errors.New("nobody is here")
}

// TestALineThatWorkedBefore: a new version has to bring the family's phone line back, because 911 may need it.
func TestALineThatWorkedBefore(t *testing.T) {
	c := &company{lines: sipline.New(sipline.Config{Server: noServer{}})}
	defer c.lines.Close()
	b := &box{kept: kept{Worked: "line:mine"}}
	if w := b.missing(); w != "line:mine" {
		t.Errorf("without a server %q is missing", w)
	}
	b.now = c
	c.lines.Lines([]store.Line{{ID: "mine", Name: "Provider", Server: "127.0.0.1:9", Transport: "udp", User: "100", Register: true}})
	if w := b.missing(); w != "line:mine" {
		t.Errorf("with a line that doesn't work %q is missing", w)
	}
	c.lines.Lines(nil) // a captain takes it away
	if w := b.missing(); w != "" {
		t.Errorf("without the line %q is missing", w)
	}
}

// TestHomemadePhonesWorkedBefore: a new version without an operator for them goes back. That nobody has switched one on is fine.
func TestHomemadePhonesWorkedBefore(t *testing.T) {
	c := &company{made: &made{}}
	b := &box{kept: kept{Worked: aMade}, now: c}
	if w := b.missing(); w != aMade {
		t.Errorf("without an operator %q is missing", w)
	}
	c.made.runs.Store(&bridge.Bridge{})
	if w := b.missing(); w != "" {
		t.Errorf("without a phone %q is missing", w)
	}
}

// TestNoCopyDuringATrial: a family that comes from a copy now would be gone when the new version fails.
func TestNoCopyDuringATrial(t *testing.T) {
	dir := t.TempDir()
	db, err := open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	b := &box{given: given{dir: dir, keeper: t.TempDir(), log: slog.New(slog.DiscardHandler)}, db: db}
	notes := `{"count":1,"trial":true}`
	if err := os.WriteFile(filepath.Join(b.keeper, "state.json"), fmt.Appendf(nil, "%s\n%x\n", notes, sha256.Sum256([]byte(notes))), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := b.Restore(t.Context(), "nine purple boats", strings.NewReader("")); err == nil || !strings.Contains(err.Error(), "new version") {
		t.Error(err)
	}
	b.keeper = ""
	if err := b.Restore(t.Context(), "nine purple boats", strings.NewReader("")); err == nil || strings.Contains(err.Error(), "new version") {
		t.Error(err)
	}
}
