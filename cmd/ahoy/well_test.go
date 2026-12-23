package main

import (
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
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
		if c.b.Well() != c.well {
			t.Errorf("%s: %t", c.what, !c.well)
		}
	}
	all := &box{given: given{log: slog.New(slog.DiscardHandler)}, db: db, us: home, bridge: &bridge.Bridge{}}
	if !all.Well() {
		t.Error("it is well")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if all.Well() || (wrecked{}).Well() {
		t.Error("the family's data can't be read")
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
