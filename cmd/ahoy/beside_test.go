package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/ata"
	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/outside"
	"github.com/Fox-Hill-AI/ahoy/internal/outside/harbor"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/line"
)

// TestAFamilyOfTheServer: somebody had "ahoy serve" with an address of its own and turned on "ahoy box" for the same
// folder. The phones of that family can't reach the box, so it says how to go back, and leaves everything as it is.
func TestAFamilyOfTheServer(t *testing.T) {
	dir := t.TempDir()
	db, err := open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	err = db.Do(func(tx *store.Tx) error {
		return errors.Join(tx.AddHome(store.Home{ID: "rivers", Name: "Rivers", TZ: "UTC"}), tx.Set(store.OwnerKey, []byte("rivers")))
	})
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
	p := plugIn(t, harbor.New(t), dir)
	p.until("the page to say so", func(s gangway.State) bool { return s.Elsewhere && s.Home })
	if say := p.press("address", nil); say != "" {
		t.Errorf("the address: %q", say)
	}
	if s := p.state(); !s.Elsewhere || s.Where != "" || s.Step != string(outside.Off) {
		t.Errorf("then the box is %+v", s)
	}
	if !strings.Contains(p.log.String(), "disable --now ahoy-box") {
		t.Error("the log doesn't say how to go back")
	}
	p.stop()
	if db, err = open(dir, true); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	b := &box{db: db, us: netip.MustParsePrefix("192.168.1.20/24"), bridge: &bridge.Bridge{}}
	if b.Well() == nil {
		t.Error("nobody can call, and it is well")
	}
	if _, home, err := b.owner(); !home || err != nil {
		t.Errorf("the family is gone: %v", err)
	}
}

// taken is a way to telephones that needs a port of this computer.
type taken struct {
	line.Provider
	tries int
	errs  []error
}

func (p *taken) Run(ctx context.Context, _ func(line.Line)) error {
	if p.tries++; p.tries <= len(p.errs) {
		return fmt.Errorf("listening: %w", p.errs[p.tries-1])
	}
	<-ctx.Done()
	return nil
}

// TestBesides: a computer that is a telephone itself may run an Asterisk, too, which has the port for adapters.
func TestBesides(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var log bytes.Buffer
		p := &taken{errs: []error{syscall.EADDRINUSE, syscall.EADDRINUSE, syscall.EADDRINUSE}}
		ctx, stop := context.WithTimeout(t.Context(), 5*time.Minute)
		defer stop()
		if err := (besides{p, slog.New(slog.NewTextHandler(&log, nil))}).Run(ctx, nil); err != nil {
			t.Error(err)
		}
		if n := strings.Count(log.String(), "phone adapters"); p.tries != 4 || n != 1 {
			t.Errorf("%d tries, and it says so %d times", p.tries, n)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		p := &taken{errs: []error{syscall.EADDRINUSE, syscall.EADDRINUSE}}
		ctx, stop := context.WithTimeout(t.Context(), time.Second)
		defer stop()
		if err := (besides{p, slog.New(slog.DiscardHandler)}).Run(ctx, nil); err != nil || p.tries != 1 {
			t.Errorf("switched off while it waits: %v, %d tries", err, p.tries)
		}
	})
	// Everything else is for the box: with a new address it starts all telephones again.
	p := &taken{errs: []error{ata.ErrMoved}}
	if err := (besides{p, slog.New(slog.DiscardHandler)}).Run(t.Context(), nil); !errors.Is(err, ata.ErrMoved) {
		t.Error(err)
	}
}

// TestNobodyToTell: without an adapter, nothing has to learn a new address of the box, or that it took over.
func TestNobodyToTell(t *testing.T) {
	db, err := open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for adapters, want := range map[string]bool{`[]`: false, `[{"mac":"0a0b0c0d0e0f","admin":"x","ports":[{"id":"a","user":"b","password":"c"}]}]`: true} {
		path := filepath.Join(t.TempDir(), "adapters.json")
		if err := os.WriteFile(path, []byte(adapters), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := ata.OpenStore(path)
		if err != nil {
			t.Fatal(err)
		}
		b := &box{db: db, store: s, front: &front{}, us: netip.MustParsePrefix("192.168.1.20/24"), without: time.Now().Add(-time.Hour), way: outside.New(outside.Config{Log: slog.New(slog.DiscardHandler)}),
			kept: kept{Where: here, Name: "ahoy.example", Home: "192.168.1.7", Wake: time.Now().Unix()}}
		if got := b.State(httptest.NewRequestWithContext(t.Context(), "GET", "/state", nil)); got.Moved != want || got.Wake != want {
			t.Errorf("with %s: moved %t, wake %t", adapters, got.Moved, got.Wake)
		}
	}
}
