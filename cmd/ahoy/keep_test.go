//go:build unix

package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/update"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// slip is where a box and its keeper lie, with two programs that are only words.
type slip struct {
	*testing.T
	k      *keeper
	home   string
	log    bytes.Buffer
	kicked int
	well   func() error
	trial  func() gangway.Trial
	silent func() bool
	online bool
}

func newSlip(t *testing.T) *slip {
	dir := t.TempDir()
	s := &slip{T: t, home: filepath.Join(dir, "home"), well: func() error { return nil }, trial: func() gangway.Trial { return gangway.Trial{} }, silent: func() bool { return false }, online: true}
	card := filepath.Join(dir, "card")
	s.must(errors.Join(os.Mkdir(s.home, 0o700), os.WriteFile(card, []byte("card"), 0o755)))
	s.k = &keeper{Locker: update.Locker{Dir: filepath.Join(dir, "keeper"), Home: s.home, Data: update.Data, Card: card, Version: "0.1.0", Tests: true, Say: func(x string) { s.log.WriteString(x + "\n") }},
		link: filepath.Join(dir, "run", "ahoy"), rest: time.Millisecond, look: 5 * time.Second, steady: 3 * time.Minute, patience: 10 * time.Minute, most: 4 * time.Hour}
	s.k.ask = func(context.Context) health {
		if s.silent() {
			return health{why: errors.New("no answer"), silent: true}
		}
		return health{why: s.well(), Trial: s.trial()}
	}
	s.k.online = func(context.Context) bool { return s.online }
	s.k.kick = func() error { s.kicked++; return nil }
	return s
}

func (s *slip) must(err error) {
	s.Helper()
	if err != nil {
		s.Fatal(err)
	}
}

func (s *slip) shop() *update.Shop {
	return &update.Shop{Home: s.home, Notes: s.k.Dir, Tests: true, Version: "0.1.0", Check: func(string) error { return nil }}
}

func (s *slip) send(words string) {
	s.Helper()
	s.must(s.shop().Take(strings.NewReader(words), 0, nil))
}

// runs is one start: what the link leads to.
func (s *slip) runs(want string) {
	s.Helper()
	s.must(s.k.choose())
	if b, err := os.ReadFile(s.k.link); err != nil || string(b) != want {
		s.Fatalf("%q runs instead of %q: %v", b, want, err)
	}
}

func TestKeep(t *testing.T) {
	s := newSlip(t)
	s.runs("card")
	s.runs("card")
	synctest.Test(t, func(t *testing.T) {
		from := time.Now()
		if err := s.k.watch(t.Context()); err != nil || time.Since(from) > 0 {
			t.Error("nothing is on trial:", err, time.Since(from))
		}
	})
	s.send("new")
	s.runs("new")
	synctest.Test(t, func(t *testing.T) {
		from := time.Now()
		s.well = func() error {
			switch d := time.Since(from); {
			case d < 40*time.Second:
				return errors.New("it only starts")
			case d > 2*time.Minute && d < 130*time.Second:
				return errors.New("a bad moment")
			}
			return nil
		}
		if err := s.k.watch(t.Context()); err != nil || s.kicked > 0 {
			t.Error(err, s.kicked)
		}
		if d := time.Since(from); d < 5*time.Minute || d > 330*time.Second { // three good minutes after the bad moment
			t.Error("it took", d)
		}
	})
	if _, trying, err := s.k.Trial(); trying || err != nil {
		t.Error("still on trial", err)
	}
	s.runs("new")
}

func TestKeepGoesBack(t *testing.T) {
	s := newSlip(t)
	s.runs("card")
	s.must(os.WriteFile(filepath.Join(s.home, "ahoy.db"), []byte("family"), 0o600))
	s.send("new")
	s.runs("new")
	s.must(os.WriteFile(filepath.Join(s.home, "ahoy.db"), []byte("spoiled"), 0o600))
	synctest.Test(t, func(t *testing.T) {
		from := time.Now()
		s.well = func() error { return errors.New("the telephones don't run") }
		if err := s.k.watch(t.Context()); err != nil || s.kicked != 1 {
			t.Error(err, s.kicked)
		}
		if d := time.Since(from); d < 10*time.Minute || d > 10*time.Minute+10*time.Second {
			t.Error("it took", d)
		}
	})
	if !strings.Contains(s.log.String(), "the telephones don't run") {
		t.Error("the log doesn't say why:", s.log.String())
	}
	s.runs("card")
	if b, _ := os.ReadFile(filepath.Join(s.home, "ahoy.db")); string(b) != "family" {
		t.Errorf("the family's data are %q", b)
	}
}

// TestKeepWaits: a call isn't cut off, and an hour without the internet says nothing about a new version.
func TestKeepWaits(t *testing.T) {
	begin := func(t *testing.T) *slip {
		s := newSlip(t)
		s.runs("card")
		s.send("new")
		s.runs("new")
		return s
	}
	never := func() error { return errors.New("no way in") }
	for _, x := range []struct {
		what   string
		set    func(s *slip, from time.Time)
		took   time.Duration // about
		kicked int
		stays  bool
	}{
		{"somebody is on the phone at the end", func(s *slip, from time.Time) {
			s.well, s.trial = never, func() gangway.Trial { return gangway.Trial{Phone: time.Since(from) < 40*time.Minute} }
		}, 40 * time.Minute, 1, false},
		{"it says for ever that somebody is on the phone", func(s *slip, _ time.Time) {
			s.well, s.trial = never, func() gangway.Trial { return gangway.Trial{Phone: true} }
		}, 4*time.Hour + 10*time.Minute, 1, false},
		{"no internet for an hour", func(s *slip, from time.Time) {
			out := func() bool { s.online = time.Since(from) > time.Hour; return !s.online }
			s.well = func() error {
				if out() {
					return never()
				}
				return nil
			}
			s.trial = func() gangway.Trial { return gangway.Trial{Lost: out()} }
		}, 63 * time.Minute, 0, true},
		{"no internet for an hour, and the phone line comes back seven minutes later", func(s *slip, from time.Time) {
			out := func() bool { s.online = time.Since(from) > time.Hour; return time.Since(from) < 67*time.Minute }
			s.well = func() error {
				if out() {
					return never()
				}
				return nil
			}
			s.trial = func() gangway.Trial { return gangway.Trial{Lost: out()} }
		}, 70 * time.Minute, 0, true},
		{"the phone line comes back late", func(s *slip, from time.Time) {
			s.well = func() error {
				if time.Since(from) < 9*time.Minute {
					return never()
				}
				return nil
			}
			s.trial = func() gangway.Trial { return gangway.Trial{Lost: time.Since(from) < 9*time.Minute} }
		}, 12 * time.Minute, 0, true},
		{"it is well for a moment only, again and again", func(s *slip, from time.Time) {
			s.well = func() error {
				if int(time.Since(from).Seconds())%10 < 5 {
					return never()
				}
				return nil
			}
		}, 13 * time.Minute, 1, false},
		{"one late answer during a call", func(s *slip, from time.Time) {
			s.well, s.trial = never, func() gangway.Trial { return gangway.Trial{Phone: time.Since(from) < 40*time.Minute} }
			s.silent = func() bool { d := time.Since(from); return d > 20*time.Minute && d < 20*time.Minute+20*time.Second }
		}, 40 * time.Minute, 1, false},
		{"it stops answering during a call", func(s *slip, from time.Time) {
			s.well, s.trial = never, func() gangway.Trial { return gangway.Trial{Phone: true} }
			s.silent = func() bool { return time.Since(from) > 20*time.Minute }
		}, 21 * time.Minute, 1, false},
		{"the internet is there, but nobody gets in", func(s *slip, _ time.Time) {
			s.well, s.trial = never, func() gangway.Trial { return gangway.Trial{Lost: true} }
		}, 10 * time.Minute, 1, false},
		{"it says for ever that somebody has asked for the one before", func(s *slip, _ time.Time) {
			s.well, s.trial = never, func() gangway.Trial { return gangway.Trial{Wait: true} }
		}, 4*time.Hour + 10*time.Minute, 1, false},
	} {
		s := begin(t)
		synctest.Test(t, func(t *testing.T) {
			from := time.Now()
			x.set(s, from)
			if err := s.k.watch(t.Context()); err != nil || s.kicked != x.kicked {
				t.Errorf("%s: %v, started again %d times", x.what, err, s.kicked)
			}
			if d := time.Since(from) - x.took; d < 0 || d > time.Minute {
				t.Errorf("%s: it took %v too long", x.what, d)
			}
		})
		s.runs(map[bool]string{true: "new", false: "card"}[x.stays])
	}

	// Somebody pulls the plug again and again, because the internet is gone. That isn't the version's fault.
	s := begin(t)
	s.online = false
	s.well, s.trial = never, func() gangway.Trial { return gangway.Trial{Lost: true} }
	for range 5 {
		synctest.Test(t, func(t *testing.T) {
			ctx, stop := context.WithTimeout(t.Context(), 20*time.Minute)
			defer stop()
			if err := s.k.watch(ctx); err != nil || s.kicked > 0 {
				t.Error(err, s.kicked)
			}
		})
		s.runs("new")
	}
	// When somebody asks for the one before in the last moment, it's still not too late.
	s.well, s.trial, s.kicked = func() error { return nil }, func() gangway.Trial { return gangway.Trial{} }, 0
	s.k.Ask = func() error { return errors.New("somebody has asked for the version from before") }
	if s.k.Good() == nil {
		t.Error("it stays")
	}

	// The watch starts again after it was decided, for example because it had an accident.
	s = begin(t)
	s.must(s.k.Bad("a test", true))
	synctest.Test(t, func(t *testing.T) {
		from := time.Now()
		if err := s.k.watch(t.Context()); err != nil || s.kicked != 1 || time.Since(from) > time.Minute {
			t.Error(err, s.kicked, time.Since(from))
		}
	})
	s.runs("card")
}

// TestKeepOneStart: whoever watches one start doesn't judge the next one.
func TestKeepOneStart(t *testing.T) {
	s := newSlip(t)
	s.runs("card")
	s.send("new")
	s.runs("new")
	was, _, _ := s.k.Trial()
	s.runs("new") // systemd has started it again, because it ended by itself
	for _, end := range []func() error{s.k.Good, func() error { return s.k.Bad("late", true) }} {
		if done, err := s.k.judge(was, end); !done || err != nil {
			t.Error(done, err)
		}
	}
	if now, trying, _ := s.k.Trial(); !trying || now.Try != 2 {
		t.Error("the trial is over, though this start has shown nothing")
	}
	s.runs("new")
	synctest.Test(t, func(t *testing.T) { // it has been told to end
		ctx, stop := context.WithTimeout(t.Context(), time.Minute)
		defer stop()
		if err := s.k.watch(ctx); err != nil || s.kicked > 0 {
			t.Error(err, s.kicked)
		}
	})
}

func TestWellAt(t *testing.T) {
	code, say := http.StatusOK, "ok\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			t.Error("it asks for", r.URL)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(say))
	}))
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]
	for _, at := range []string{port, "0.0.0.0" + port, "[::]" + port, "127.0.0.1" + port} {
		if err := wellAt(t.Context(), at, 5*time.Second).why; err != nil {
			t.Error(at, err)
		}
	}
	code, say = http.StatusServiceUnavailable, "not well: the server doesn't run\n"
	if h := wellAt(t.Context(), port, 5*time.Second); h.why == nil || !strings.Contains(h.why.Error(), "the server doesn't run") || h.silent {
		t.Error(h)
	}
	code, say = http.StatusOK, "<html>another program</html>"
	if err := wellAt(t.Context(), port, 5*time.Second).why; err == nil {
		t.Error("another program has the port, and all is well")
	}
	srv.Close()
	if h := wellAt(t.Context(), port, 5*time.Second); h.why == nil || !h.silent {
		t.Error("nobody is there, and all is well")
	}
}

func TestKeepArguments(t *testing.T) {
	if err := keep(t.Context(), []string{"-h"}); !errors.Is(err, flag.ErrHelp) {
		t.Error("no help:", err)
	}
	for _, args := range [][]string{nil, {"everything"}, {"next", "more"}} {
		if err := keep(t.Context(), args); err == nil {
			t.Errorf("ahoy keep %v did something", args)
		}
	}
}

/* ---------- Ahoy's side ---------- */

// berthed is a renewal without a box around it.
type berthed struct {
	*renewal
	kept   kept
	left   int
	phone  atomic.Bool // somebody is on it
	broken atomic.Bool // something that worked doesn't any more
	out    atomic.Bool // the internet
	handed int
}

func newBerthed(ctx context.Context, s *slip) *berthed {
	b := &berthed{}
	b.renewal = &renewal{log: slog.New(slog.DiscardHandler), shop: s.shop(), rest: 2 * time.Second,
		changed: func() {},
		quiet:   func() bool { return !b.phone.Load() },
		fit:     func() bool { return !b.broken.Load() },
		online:  func() bool { return !b.out.Load() },
		kept:    func() kept { return b.kept },
		hand: func(v string) error {
			if b.handed++; b.handed > 1 {
				b.broken.Store(false) // the new version needn't have it either
			}
			b.kept.Next, b.kept.Back = v, ""
			return nil
		}, leave: func() { b.left++ },
		seen: func() error { b.kept.Back = ""; return nil }, life: func() context.Context { return ctx }}
	return b
}

func (b *berthed) shows(t *testing.T, state string) protocol.Update {
	t.Helper()
	u := b.Now()
	if u.State != state {
		t.Errorf("the Helm shows %+v instead of %q", u, state)
	}
	return u
}

// Advancing the test clock alone doesn't synchronize access to the fake
// phone and keeper. Let the handover goroutine settle before touching them.
func advanceRenewal(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func TestSendATestBuild(t *testing.T) {
	s := newSlip(t)
	s.runs("card")
	synctest.Test(t, func(t *testing.T) {
		b := newBerthed(t.Context(), s)
		if u := b.shows(t, ""); !u.Files || !u.Off || u.New != "" {
			t.Errorf("%+v", u)
		}
		b.phone.Store(true)
		if err := b.Take(strings.NewReader("new"), 3); err != nil {
			t.Fatal(err)
		}
		advanceRenewal(time.Hour)
		b.shows(t, "waiting")
		if b.left > 0 {
			t.Fatal("it cut off a call")
		}
		if b.kept.Next == "" {
			t.Error("the power may go now, and nobody would know that an update was on its way")
		}
		if err := b.Take(strings.NewReader("newer"), 5); !errors.Is(err, update.ErrBusy) {
			t.Error("a second one:", err)
		}
		b.phone.Store(false)
		advanceRenewal(3 * time.Second)
		b.shows(t, "starting")
		advanceRenewal(3 * time.Second)
		if b.left != 1 {
			t.Error("left", b.left, "times")
		}
	})
	s.runs("new")
	synctest.Test(t, func(t *testing.T) {
		b := newBerthed(t.Context(), s)
		if u := b.shows(t, "trying"); u.New != "test" || !u.Test {
			t.Errorf("%+v", u)
		}
		if err := b.Take(strings.NewReader("newer"), 5); !errors.Is(err, update.ErrTooSoon) {
			t.Error("during the trial:", err)
		}
		b.shows(t, "trying")
		if err := b.Back(); err != nil {
			t.Fatal(err)
		}
		advanceRenewal(5 * time.Second)
		if b.left != 1 {
			t.Error("left", b.left, "times")
		}
	})
	s.runs("card")
	b := newBerthed(t.Context(), s)
	b.kept.Back = "test-0123456789ab"
	if u := b.shows(t, ""); u.Back != "test" {
		t.Errorf("%+v", u)
	}
	if err := errors.Join(b.Back()); !errors.Is(err, update.ErrOutdated) {
		t.Error("nothing is on trial:", err)
	}
	if err := b.Seen(); err != nil || b.Now().Back != "" {
		t.Error(err)
	}
}

// TestNotInAnOutage: when the internet goes away, all calls end. That isn't the moment for a new version, which has to show
// that people get in from outside.
func TestNotInAnOutage(t *testing.T) {
	s := newSlip(t)
	s.runs("card")
	synctest.Test(t, func(t *testing.T) {
		b := newBerthed(t.Context(), s)
		b.phone.Store(true)
		if err := b.Take(strings.NewReader("new"), 3); err != nil {
			t.Fatal(err)
		}
		advanceRenewal(3 * time.Hour)
		b.broken.Store(true)
		b.out.Store(true)
		b.phone.Store(false)
		advanceRenewal(5 * time.Hour)
		b.out.Store(false) // the phone line still waits for its next try
		advanceRenewal(5 * time.Minute)
		if b.shows(t, "waiting"); b.left > 0 || b.handed != 1 {
			t.Fatal("it starts without the internet:", b.left, b.handed)
		}
		b.broken.Store(false)
		advanceRenewal(10 * time.Second)
		if b.left != 1 {
			t.Error("left", b.left, "times")
		}
	})
	synctest.Test(t, func(t *testing.T) { // the internet is there, but something else never comes back
		b := newBerthed(t.Context(), s)
		b.broken.Store(true)
		if err := b.Take(strings.NewReader("newer"), 5); err != nil {
			t.Fatal(err)
		}
		advanceRenewal(61 * time.Minute)
		if b.left != 1 || b.handed != 2 {
			t.Error("left", b.left, "times, handed over", b.handed)
		}
	})
}

// TestStill: somebody who has talked for an hour and now dials the next number isn't somebody who has left the handset up.
func TestStill(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &box{}
		for i, x := range []struct {
			after    time.Duration
			busy, up bool
			still    bool
		}{
			{0, false, false, true}, {0, true, true, false}, {time.Hour, true, true, false},
			{time.Second, false, true, false}, {29 * time.Minute, false, true, false}, {2 * time.Minute, false, true, true},
			{time.Second, true, true, false}, {time.Second, false, true, false}, {time.Second, false, false, true}, {time.Hour, false, true, false},
		} {
			time.Sleep(x.after)
			if got := b.still(x.busy, x.up); got != x.still {
				t.Errorf("%d: %t", i, got)
			}
		}
	})
}

func TestCalls(t *testing.T) {
	ready, starting, gone := bridge.Telephone{Here: true, Sign: bridge.Ready}, bridge.Telephone{Here: true, Sign: bridge.Starting}, bridge.Telephone{Sign: bridge.Trouble}
	for _, x := range []struct {
		all          []bridge.Telephone
		here, online bool
	}{{nil, false, false}, {[]bridge.Telephone{gone}, false, false}, {[]bridge.Telephone{gone, starting}, true, false}, {[]bridge.Telephone{starting, ready, gone}, true, true}} {
		if here, online := calls(x.all); here != x.here || online != x.online {
			t.Errorf("%+v: %t, %t", x.all, here, online)
		}
	}
	all := []bridge.Telephone{{ID: "hat", Here: true}, {ID: "hall", Here: true, Keys: true}, {ID: "unplugged"}}
	if !keyless(all, "hat") || keyless(all, "hall") || keyless(all, "unplugged") || keyless(all, "nobody") {
		t.Error("it doesn't know who can't dial")
	}
}

// TestBackDuringACall: the Helm says what the box waits for, and pressing twice does no harm.
func TestBackDuringACall(t *testing.T) {
	s := newSlip(t)
	s.runs("card")
	s.send("new")
	s.runs("new")
	synctest.Test(t, func(t *testing.T) {
		b := newBerthed(t.Context(), s)
		b.phone.Store(true)
		for range 2 {
			if err := b.Back(); err != nil {
				t.Error(err)
			}
		}
		advanceRenewal(time.Hour)
		if b.shows(t, "returning"); b.left > 0 || !b.returning() {
			t.Error("it cut off a call")
		}
		b.phone.Store(false)
		advanceRenewal(10 * time.Second)
		if b.left != 1 {
			t.Error("left", b.left, "times")
		}
	})
	s.runs("card")
}

func TestLookForUpdates(t *testing.T) {
	s := newSlip(t)
	s.k.Tests = false
	pub, key, _ := ed25519.GenerateKey(nil)
	s.k.Key = pub
	new := []byte("release 0.2.0")
	files := map[string][]byte{"/ahoy": new}
	asked, down := 0, true
	list := func(v string) {
		sum := sha256.Sum256(new)
		l, _ := json.Marshal(update.Release{Version: v, Notes: "It hums.", Files: map[string]update.File{
			runtime.GOOS + "-" + runtime.GOARCH: {URL: "/ahoy", Size: int64(len(new)), SHA256: hex.EncodeToString(sum[:])},
		}})
		files["/update.json"], files["/update.json.sig"] = l, []byte(update.Sign(key, l))
	}
	list("0.2.0")
	s.runs("card")
	synctest.Test(t, func(t *testing.T) {
		b := newBerthed(t.Context(), s)
		b.shop.Tests, b.shop.Key, b.shop.List = false, pub, "https://example.org/update.json"
		b.shop.Client = &http.Client{Transport: tripper(func(r *http.Request) (*http.Response, error) {
			asked++
			f, ok := files[r.URL.Path]
			if down || !ok {
				return nil, errors.New("no way out")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(f)), Request: r}, nil
		})}
		b.off = true
		b.Look(true)
		if synctest.Wait(); asked > 0 || !b.Now().Off {
			t.Error("a box that never looks has looked")
		}
		b.off = false
		b.Look(false)
		b.shows(t, "looking")
		synctest.Wait()
		if u := b.shows(t, ""); u.Problem == "" || u.Looked != nil {
			t.Errorf("%+v", u)
		}
		for _, x := range []struct {
			after time.Duration
			hurry bool
			looks bool
		}{{time.Minute, false, false}, {time.Hour, false, true}, {time.Hour, false, true}, {time.Hour, false, true}, {time.Hour, false, false}, {time.Minute, true, true}, {24 * time.Hour, false, true}} {
			time.Sleep(x.after)
			was := asked
			b.Look(x.hurry)
			synctest.Wait()
			if looked := asked > was; looked != x.looks {
				t.Errorf("after %v it has looked: %t", x.after, looked)
			}
			down = asked < 3 // three times without an answer
		}
		if u := b.shows(t, ""); u.New != "0.2.0" || u.Notes != "It hums." || u.Problem != "" || u.Looked == nil {
			t.Errorf("%+v", u)
		}
		if err := b.Install("0.3.0"); !errors.Is(err, update.ErrOutdated) {
			t.Error("one that nobody has seen:", err)
		}
		new = []byte("release 0.2.1")
		files["/ahoy"] = new
		if err := b.Install("0.2.0"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if u := b.shows(t, ""); u.Problem == "" || u.New != "0.2.0" || b.left > 0 {
			t.Errorf("damaged: %+v", u)
		}
		files["/ahoy"] = []byte("release 0.2.0")
		if err := b.Install("0.2.0"); err != nil {
			t.Fatal(err)
		}
		advanceRenewal(5 * time.Second)
		if u := b.shows(t, "starting"); u.Problem != "" || b.left != 1 || b.kept.Next != "0.2.0" {
			t.Errorf("%+v, left %d times", u, b.left)
		}
	})
	s.runs("release 0.2.0")
}

type tripper func(*http.Request) (*http.Response, error)

func (f tripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
