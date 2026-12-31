package outside_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/outside"
	"github.com/Fox-Hill-AI/ahoy/internal/outside/harbor"
)

// box is one family's box.
type box struct {
	t     *testing.T
	way   *outside.Way
	stop  func()
	mu    sync.Mutex
	seen  []outside.State
	opens []string
	from  atomic.Value
}

func newBox(t *testing.T, w *harbor.Harbor, dir string) *box {
	b := &box{t: t}
	b.way = outside.New(outside.Config{
		Dir: dir, Host: "ahoy", Pretend: w.Pretend(),
		Changed: func(s outside.State) { b.mu.Lock(); b.seen = append(b.seen, s); b.mu.Unlock() },
		Open: func(name string, on net.Listener, _ outside.Certificate) {
			b.mu.Lock()
			b.opens = append(b.opens, name)
			b.mu.Unlock()
			go http.Serve(on, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				b.from.Store(r.RemoteAddr)
				io.WriteString(rw, "ok\n")
			}))
		},
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { b.way.Run(ctx); close(done) }()
	b.stop = func() { cancel(); <-done }
	t.Cleanup(b.stop)
	return b
}

func (b *box) until(what string, is func(outside.State) bool) outside.State {
	b.t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if s := b.way.Now(); is(s) {
			return s
		}
	}
	b.t.Fatalf("never %s: %+v", what, b.way.Now())
	return outside.State{}
}

func at(s outside.Step) func(outside.State) bool {
	return func(n outside.State) bool { return n.Step == s }
}

// From a box nobody has signed in to an address that answers, and again after a power cut.
func TestAnAddressForTheBox(t *testing.T) {
	w := harbor.New(t)
	w.Open.Store(false)
	dir := filepath.Join(t.TempDir(), "outside")
	b := newBox(t, w, dir)
	if outside.Known(dir) {
		t.Error("a new box says it knows an account")
	}

	s := b.until("asks for a sign-in", func(s outside.State) bool { return s.Step == outside.SignIn && s.URL != "" })
	w.SignIn(s.URL)

	s = b.until("asks to allow the address", func(s outside.State) bool { return s.Step == outside.TurnOn && s.URL != "" })
	if s.URL != harbor.FunnelPage {
		t.Errorf("sends people to %q", s.URL)
	}
	const name = harbor.Name
	w.Allow()

	s = b.until("waits for the name", func(s outside.State) bool { return s.Step == outside.Naming && s.Why == "nobody there" })
	if s.Name != name || s.URL != "" {
		t.Errorf("while it waits: %+v", s)
	}
	if outside.Known(dir) {
		t.Error("tied to an account before anybody could know the address")
	}
	w.Open.Store(true)
	b.until("ready", at(outside.Ready))
	if from := b.from.Load(); from != harbor.From {
		t.Errorf("the box thinks the phone is at %v", from)
	}
	if len(b.opens) != 1 || b.opens[0] != name {
		t.Errorf("opened %q", b.opens)
	}
	if !outside.Known(dir) {
		t.Error("not tied to the account")
	}

	// Trouble shows, and passes.
	w.Open.Store(false)
	b.until("down", func(s outside.State) bool { return s.Step == outside.Ready && s.Down })
	w.Open.Store(true)
	b.until("up again", func(s outside.State) bool { return s.Step == outside.Ready && !s.Down })

	// A grown-up signs in again, long before it is needed.
	b.way.Renew()
	s = b.until("has a page to sign in again", func(s outside.State) bool { return s.URL != "" })
	if s.Step != outside.Ready || s.Down {
		t.Errorf("while somebody signs in again: %+v", s)
	}
	if n := b.way.Renewed(); n != 0 {
		t.Errorf("signed in again %d times before anybody did", n)
	}
	w.SignIn(s.URL)
	b.until("signed in again", func(s outside.State) bool { return s.URL == "" && b.way.Renewed() == 1 })
	w.Allow()
	if _, err := w.Get(t.Context(), name, "/healthz"); err != nil {
		t.Errorf("after somebody signed in again: %v", err)
	}

	// The power goes, and comes back: nobody has to do anything.
	b.stop()
	if s := b.way.Now(); s.Step != outside.Off {
		t.Errorf("after the end: %+v", s)
	}
	b = newBox(t, w, dir)
	b.until("ready after a restart", at(outside.Ready))
	b.stop()
	for _, s := range b.seen {
		if s.Step == outside.SignIn || s.Step == outside.TurnOn {
			t.Errorf("asks for something after a restart: %+v", s)
		}
	}
}
