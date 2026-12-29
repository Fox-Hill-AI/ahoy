//go:build unix

package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

var ctx = context.Background()

// maker is where releases come from.
type maker struct {
	*httptest.Server
	pub   ed25519.PublicKey
	key   ed25519.PrivateKey
	mu    sync.Mutex
	files map[string][]byte
	slow  chan struct{} // if set, a program stops coming after its first two bytes until this is closed
}

func newMaker(t *testing.T) *maker {
	m := &maker{files: map[string][]byte{}}
	m.pub, m.key, _ = ed25519.GenerateKey(nil)
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		b, ok := m.files[r.URL.Path]
		slow := m.slow
		m.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		if slow != nil && strings.HasPrefix(r.URL.Path, "/get/ahoy-") {
			w.Header().Set("Content-Length", "3")
			_, _ = w.Write(b[:2])
			w.(http.Flusher).Flush()
			select {
			case <-slow:
			case <-r.Context().Done():
			}
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(m.Close)
	return m
}

func (m *maker) set(path string, b []byte) { m.mu.Lock(); m.files[path] = b; m.mu.Unlock() }

func (m *maker) release(version, program string) {
	sum := sha256.Sum256([]byte(program))
	b, _ := json.Marshal(Release{Version: version, Notes: "It rings nicer.", Files: map[string]File{
		runtime.GOOS + "-" + runtime.GOARCH: {URL: "ahoy-" + version, Size: int64(len(program)), SHA256: strings.ToUpper(hex.EncodeToString(sum[:]))}}})
	m.set("/get/ahoy-"+version, []byte(program))
	m.set("/get/list.json", b)
	m.set("/get/list.json.sig", []byte(Sign(m.key, b)+"\n"))
}

// home is a box with a family's data on it.
type home struct {
	*testing.T
	m         *maker
	dir, home string // the keeper's folder, and Ahoy's
	card      string // version of the program on the card
	last      Run
}

func newHome(t *testing.T) *home {
	h := &home{T: t, m: newMaker(t), dir: filepath.Join(t.TempDir(), "keeper"), home: t.TempDir(), card: "0.1.0"}
	h.put("ahoy.db", "the family")
	return h
}

func (h *home) put(name, words string) {
	h.Helper()
	h.must(os.WriteFile(filepath.Join(h.home, name), []byte(words), 0o600))
}

func (h *home) words(name string) string { return read1(filepath.Join(h.home, name)) }

func read1(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return "nothing"
	}
	return string(b)
}

func (h *home) locker() *Locker {
	return &Locker{Dir: h.dir, Home: h.home, Data: Data, Card: "/user/ahoy", Version: h.card, Key: h.m.pub, Say: func(s string) { h.Log(s) }}
}

func (h *home) shop(version string) *Shop {
	return &Shop{List: h.m.URL + "/get/list.json", Key: h.m.pub, Version: version, Home: h.home, Data: Data, Notes: h.dir}
}

// start plugs the box in and says which version runs, with "?" while it is on trial.
func (h *home) start() string {
	h.Helper()
	r, err := h.locker().Next()
	if err != nil {
		return "error: " + err.Error()
	}
	h.last = r
	if r.Path != "/user/ahoy" {
		if i, err := os.Stat(r.Path); err != nil || i.Mode().Perm()&0o111 != 0o111 {
			h.Fatal("not a program that everybody may run:", i, err)
		}
	}
	if r.Trial {
		return r.Version + "?"
	}
	return r.Version
}

func (h *home) runs(want ...string) {
	h.Helper()
	for i, w := range want {
		if got := h.start(); got != w {
			h.Fatalf("start %d: %s runs instead of %s", i+1, got, w)
		}
	}
}

func (h *home) fetch(from string) error {
	s := h.shop(from)
	r, err := s.Newer(ctx)
	if err != nil {
		return err
	}
	if r == nil {
		return errors.New("nothing newer")
	}
	return s.Fetch(ctx, r, nil)
}

// updated brings a new version and says that it runs well.
func (h *home) updated(from, to string) {
	h.Helper()
	h.m.release(to, "program "+to)
	h.must(h.fetch(from))
	h.runs(to + "?")
	h.must(h.locker().Good())
}

func (h *home) must(err error) {
	h.Helper()
	if err != nil {
		h.Fatal(err)
	}
}

func (h *home) want(got, want string) {
	h.Helper()
	if got != want {
		h.Fatalf("got %q, want %q", got, want)
	}
}

func (h *home) kept() string { return names(h.dir) }

func names(dir string) string {
	var all []string
	found, _ := os.ReadDir(dir)
	for _, f := range found {
		all = append(all, f.Name())
	}
	return strings.Join(all, " ")
}

/* ---------- all goes well ---------- */

func TestUpdate(t *testing.T) {
	h := newHome(t)
	h.runs("0.1.0")
	h.m.release("0.2.0", "two")
	s := h.shop("0.1.0")
	r, err := s.Newer(ctx)
	h.must(err)
	h.want(r.Version+" "+r.Notes, "0.2.0 It rings nicer.")
	var done, all int64
	h.must(s.Fetch(ctx, r, func(d, a int64) { done, all = d, a; s.Failed(); s.Waiting() }))
	if done != 3 || all != 3 {
		t.Fatal(done, all)
	}
	h.want(s.Waiting(), "0.2.0")
	if r, err := s.Newer(ctx); r != nil || err != nil {
		t.Fatal("what is waiting is offered again:", r, err)
	}
	h.runs("0.2.0?")
	h.want(read1(h.last.Path), "two")
	h.want(names(h.home), "ahoy.db")
	h.must(h.locker().Good())
	h.want(h.kept(), "ahoy-0.2.0 ahoy-0.2.0.2 state.2.json state.json")
	h.runs("0.2.0", "0.2.0", "0.2.0", "0.2.0", "0.2.0")
	if r, err := h.shop("0.2.0").Newer(ctx); r != nil || err != nil {
		t.Fatal(r, err)
	}
	if h.locker().Good() == nil {
		t.Fatal("nothing is on trial")
	}
	// And the next one, falling back to 0.2.0 and not to the card.
	h.m.release("0.10.0", "ten")
	h.must(h.fetch("0.2.0"))
	h.runs("0.10.0?", "0.10.0?", "0.10.0?", "0.2.0", "0.2.0")
	h.want(strings.Join(h.shop("0.2.0").Failed(), " "), "0.10.0")
	h.want(h.fetch("0.2.0").Error(), "nothing newer")
	h.updated("0.2.0", "0.10.1")
	h.runs("0.10.1")
	h.want(h.kept(), "ahoy-0.10.1 ahoy-0.10.1.2 state.2.json state.json")
}

func TestFailedOnes(t *testing.T) {
	h := newHome(t)
	for _, v := range []string{"0.2.0", "0.3.0"} {
		h.m.release(v, v)
		h.must(h.fetch("0.1.0"))
		h.runs(v+"?", v+"?", v+"?", "0.1.0")
	}
	h.m.release("0.2.0", "0.2.0") // the makers take 0.3.0 back
	h.want(h.fetch("0.1.0").Error(), "nothing newer")
	h.want(h.kept(), "state.2.json state.json")
}

func TestNewCard(t *testing.T) {
	h := newHome(t)
	h.updated("0.1.0", "0.2.0")
	h.card = "0.2.0"
	h.runs("0.2.0")
	h.want(h.last.Path, "/user/ahoy")
	h.want(h.kept(), "state.2.json state.json")
}

/* ---------- the family's data ---------- */

func TestDataGoBack(t *testing.T) {
	for _, wal := range []bool{false, true} {
		h := newHome(t)
		if wal {
			h.put("ahoy.db-wal", "and what happened last")
		}
		h.put("bridge.json", "the key of the phone in the hall")
		h.m.release("0.2.0", "two")
		h.must(h.fetch("0.1.0"))
		if Trying(h.dir) || Trying("") {
			t.Fatal("too early")
		}
		for range tries {
			h.runs("0.2.0?")
			h.put("ahoy.db", "something the old program can't read")
			h.put("ahoy.db-wal", "more of it")
			h.put("ahoy.db-shm", "more of it")
			h.put("ahoy.db-journal", "more of it")
			h.put("bridge.json", "{}")
			h.put("box.json", "ours to keep")
			if !Trying(h.dir) {
				t.Fatal("it doesn't say so")
			}
		}
		h.runs("0.1.0")
		if Trying(h.dir) {
			t.Fatal("still")
		}
		h.want(h.words("bridge.json"), "the key of the phone in the hall")
		h.want(h.words("ahoy.db"), "the family")
		want := "ahoy.db box.json bridge.json"
		if wal {
			want = "ahoy.db ahoy.db-wal box.json bridge.json"
			h.want(h.words("ahoy.db-wal"), "and what happened last")
		}
		h.want(names(h.home), want)
		h.want(h.kept(), "state.2.json state.json")
		if i, err := os.Stat(filepath.Join(h.home, "ahoy.db")); err != nil || i.Mode().Perm() != 0o600 {
			t.Fatal(i, err)
		}
		h.put("ahoy.db", "three weeks later")
		h.runs("0.1.0", "0.1.0")
		h.want(h.words("ahoy.db"), "three weeks later")
	}
}

// TestPowerCut: the power goes at every step of going back, and the box ends up with one whole set of data.
func TestPowerCut(t *testing.T) {
	for cut := range 4 {
		h := newHome(t)
		h.put("ahoy.db-wal", "last")
		h.m.release("0.2.0", "two")
		h.must(h.fetch("0.1.0"))
		h.runs("0.2.0?", "0.2.0?", "0.2.0?")
		h.put("ahoy.db", "new")
		h.put("ahoy.db-wal", "new")
		h.put("ahoy.db-journal", "new")
		// As Next does it, up to the cut.
		l := h.locker()
		s, err := recall(h.dir)
		h.must(err)
		h.must(l.giveUp(&s, "a test", true))
		for _, c := range s.Copies[:cut] {
			if c.SHA256 == "" {
				h.must(os.RemoveAll(filepath.Join(h.home, c.Name)))
			} else {
				h.must(os.Rename(filepath.Join(l.before(), c.Name), filepath.Join(h.home, c.Name)))
			}
		}
		h.runs("0.1.0")
		h.want(h.words("ahoy.db")+" "+h.words("ahoy.db-wal")+" "+h.words("ahoy.db-journal"), "the family last nothing")
	}
}

// TestCantPutBack: nothing runs on data that are half old and half new, and nothing is lost when it works again later.
func TestCantPutBack(t *testing.T) {
	h := newHome(t)
	h.put("ahoy.db-wal", "last")
	h.m.release("0.2.0", "two")
	h.must(h.fetch("0.1.0"))
	h.runs("0.2.0?", "0.2.0?", "0.2.0?")
	l := h.locker()
	s, err := recall(h.dir)
	h.must(err)
	h.must(l.giveUp(&s, "a test", true))
	h.must(os.Remove(filepath.Join(h.home, "ahoy.db-wal")))
	h.must(os.Rename(filepath.Join(l.before(), "ahoy.db-wal"), filepath.Join(h.dir, "elsewhere")))
	if got := h.start(); !strings.HasPrefix(got, "error: the family's data can't be put back") {
		t.Fatal(got)
	}
	h.must(os.Rename(filepath.Join(h.dir, "elsewhere"), filepath.Join(l.before(), "ahoy.db-wal")))
	h.runs("0.1.0")
	h.want(h.words("ahoy.db")+" "+h.words("ahoy.db-wal"), "the family last")
}

// TestDamagedCopy: the copy has gone bad, so the data stay as the newer program left them, all of them.
func TestDamagedCopy(t *testing.T) {
	for _, gone := range []bool{false, true} {
		h := newHome(t)
		h.put("ahoy.db-wal", "last")
		h.m.release("0.2.0", "two")
		h.must(h.fetch("0.1.0"))
		h.runs("0.2.0?", "0.2.0?", "0.2.0?")
		h.put("ahoy.db", "new")
		h.put("ahoy.db-wal", "newer")
		one := filepath.Join(h.dir, "before", "ahoy.db-wal")
		if gone {
			h.must(os.Remove(one))
		} else {
			h.must(os.WriteFile(one, []byte("lost"), 0o600))
		}
		h.runs("0.1.0", "0.1.0")
		h.want(h.words("ahoy.db")+" "+h.words("ahoy.db-wal"), "new newer")
	}
}

// TestSameAgain: a version that has gone bad here comes again, and doesn't run. What to go back to is the card's program,
// not itself.
func TestSameAgain(t *testing.T) {
	h := newHome(t)
	h.updated("0.1.0", "0.2.0")
	for _, f := range []string{"ahoy-0.2.0", "ahoy-0.2.0.2"} {
		h.must(os.WriteFile(filepath.Join(h.dir, f), []byte("rot"), 0o755))
	}
	h.runs("0.1.0")
	h.must(h.fetch("0.1.0"))
	h.runs("0.2.0?", "0.2.0?", "0.2.0?", "0.1.0", "0.1.0")
}

// TestNotGood: the file has gone bad while the program was running, so the older one is the safe one.
func TestNotGood(t *testing.T) {
	h := newHome(t)
	h.m.release("0.2.0", "two")
	h.must(h.fetch("0.1.0"))
	h.runs("0.2.0?")
	h.put("ahoy.db", "new")
	h.must(os.WriteFile(filepath.Join(h.dir, "ahoy-0.2.0"), []byte("rot"), 0o755))
	if h.locker().Good() == nil {
		t.Fatal("a program that can't start any more stays")
	}
	h.runs("0.1.0", "0.1.0")
	h.want(h.words("ahoy.db"), "the family")
	h.want(strings.Join(h.shop("0.1.0").Failed(), " "), "") // it may come again
}

// TestMend: one bad spot after the other doesn't add up.
func TestMend(t *testing.T) {
	h := newHome(t)
	h.updated("0.1.0", "0.2.0")
	for range 2 {
		for _, f := range []string{NotesName, "state.2.json", "ahoy-0.2.0", "ahoy-0.2.0.2"} {
			was := read1(filepath.Join(h.dir, f))
			for _, spoil := range []func(string) error{func(f string) error { return os.WriteFile(f, []byte("rot"), 0o755) }, os.Remove} {
				h.must(spoil(filepath.Join(h.dir, f)))
				h.runs("0.2.0")
				h.want(read1(filepath.Join(h.dir, f)), was)
			}
		}
	}
}

// TestBadMoment: something is there but can't be read. That may pass, so nothing is decided too soon.
func TestBadMoment(t *testing.T) {
	h := newHome(t)
	h.updated("0.1.0", "0.2.0")
	h.m.release("0.3.0", "three")
	h.must(h.fetch("0.2.0"))
	h.runs("0.3.0?", "0.3.0?", "0.3.0?")
	h.put("ahoy.db", "new")
	for _, f := range []string{filepath.Join(h.dir, "before", "ahoy.db"), filepath.Join(h.dir, NotesName)} {
		h.must(errors.Join(os.Rename(f, f+".x"), os.Mkdir(f, 0o700)))
		if strings.HasSuffix(f, NotesName) {
			h.must(errors.Join(os.Rename(filepath.Join(h.dir, "state.2.json"), filepath.Join(h.dir, "x")), os.Mkdir(filepath.Join(h.dir, "state.2.json"), 0o700)))
		}
		l := h.locker()
		for range patient {
			if r, err := l.Next(); err == nil {
				t.Fatal(r)
			}
		}
		h.want(h.words("ahoy.db"), "new")
		h.must(errors.Join(os.Remove(f), os.Rename(f+".x", f)))
	}
	h.must(errors.Join(os.Remove(filepath.Join(h.dir, "state.2.json")), os.Rename(filepath.Join(h.dir, "x"), filepath.Join(h.dir, "state.2.json"))))
	h.runs("0.2.0")
	h.want(h.words("ahoy.db"), "the family")
}

func TestGoodKeepsTheData(t *testing.T) {
	h := newHome(t)
	h.updated("0.1.0", "0.2.0")
	h.put("ahoy.db", "newer")
	one, two := filepath.Join(h.dir, "ahoy-0.2.0"), filepath.Join(h.dir, "ahoy-0.2.0.2")
	// Much later the card forgets a bit. The second copy runs, and repairs the first one.
	h.must(os.WriteFile(one, []byte("program 0.2.1"), 0o700))
	h.runs("0.2.0")
	h.want(read1(one), "program 0.2.0")
	// Now both. The card's program has a look, and the same version can be had again.
	h.must(errors.Join(os.WriteFile(one, []byte("x"), 0o700), os.Remove(two)))
	h.runs("0.1.0", "0.1.0")
	h.want(h.words("ahoy.db"), "newer")
	h.must(h.fetch("0.1.0"))
	h.runs("0.2.0?")
	h.must(h.locker().Good())
	h.runs("0.2.0")
	h.want(h.words("ahoy.db"), "newer")
}

/* ---------- the keeper's notes ---------- */

func TestNotes(t *testing.T) {
	first, second := NotesName, "state.2.json"
	spoil := map[string]func(string) error{
		"half": func(f string) error { b := read1(f); return os.WriteFile(f, []byte(b[:len(b)/2]), 0o600) },
		"zero": func(f string) error { return os.WriteFile(f, make([]byte, 300), 0o600) },
		"gone": os.Remove,
		"dir":  func(f string) error { return errors.Join(os.Remove(f), os.Mkdir(f, 0o700)) }, // it can't be read
	}
	for how, f := range spoil {
		for _, name := range []string{first, second} {
			t.Run(how+" "+name, func(t *testing.T) {
				h := newHome(t)
				h.updated("0.1.0", "0.2.0")
				h.must(f(filepath.Join(h.dir, name)))
				h.runs("0.2.0")
				h.m.release("0.3.0", "three")
				h.must(h.fetch("0.2.0"))
				h.runs("0.3.0?", "0.3.0?", "0.3.0?", "0.2.0")
			})
		}
	}
	t.Run("both", func(t *testing.T) {
		h := newHome(t)
		h.updated("0.1.0", "0.2.0")
		h.must(errors.Join(spoil["half"](filepath.Join(h.dir, first)), spoil["zero"](filepath.Join(h.dir, second))))
		h.runs("0.2.0") // it has two copies, so it has run well here
		if _, err := recall(h.dir); err != nil {
			t.Error("the notes stay lost:", err)
		}
		h.runs("0.2.0")
		h.want(h.kept(), "ahoy-0.2.0 ahoy-0.2.0.2 state.2.json state.json")
	})
	t.Run("both, on trial", func(t *testing.T) { // nobody knows if it's any good
		h := newHome(t)
		h.m.release("0.2.0", "two")
		h.must(h.fetch("0.1.0"))
		h.runs("0.2.0?")
		h.must(errors.Join(spoil["half"](filepath.Join(h.dir, first)), spoil["zero"](filepath.Join(h.dir, second))))
		h.runs("0.1.0", "0.1.0")
	})
}

func TestTidy(t *testing.T) {
	h := newHome(t)
	h.updated("0.1.0", "0.2.0")
	for _, f := range []string{"ahoy-0.1.5", "ahoy-0.1.5.2", "new-123", "ahoy-notes", "something", "ahoy.db"} {
		h.must(os.WriteFile(filepath.Join(h.dir, f), []byte("x"), 0o600))
	}
	h.runs("0.2.0")
	h.want(h.kept(), "ahoy-0.2.0 ahoy-0.2.0.2 ahoy-notes ahoy.db something state.2.json state.json")
}

/* ---------- fetching ---------- */

func TestTooSoon(t *testing.T) {
	h := newHome(t)
	h.m.release("0.2.0", "two")
	h.must(h.fetch("0.1.0"))
	h.runs("0.2.0?")
	h.m.release("0.3.0", "three")
	if err := h.fetch("0.2.0"); !errors.Is(err, ErrTooSoon) {
		t.Fatal(err)
	}
	h.must(h.locker().Good())
	h.must(h.fetch("0.2.0"))
	h.runs("0.3.0?")
}

func TestStall(t *testing.T) {
	h := newHome(t)
	h.m.release("0.2.0", "two")
	h.m.slow = make(chan struct{})
	s := h.shop("0.1.0")
	r, err := s.Newer(ctx)
	h.must(err)
	s.Stall = 200 * time.Millisecond
	begun, done := make(chan struct{}, 1), make(chan error, 1)
	go func() { done <- s.Fetch(ctx, r, func(int64, int64) { begun <- struct{}{} }) }()
	<-begun
	if err := s.Fetch(ctx, r, nil); !errors.Is(err, ErrBusy) {
		t.Error("a second one at the same time:", err)
	}
	if _, err := s.Newer(ctx); err != nil {
		t.Error("asking in the meantime:", err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, ErrStalled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it waits for ever")
	}
	h.want(names(h.home), "ahoy.db")
	// Somebody closes the page: that is no stall.
	c, stop := context.WithCancel(ctx)
	go func() { <-begun; stop() }()
	s.Stall = time.Minute
	if err := s.Fetch(c, r, func(int64, int64) { begun <- struct{}{} }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestLeftovers(t *testing.T) {
	h := newHome(t)
	h.m.release("0.2.0", "two")
	h.must(os.Mkdir(filepath.Join(h.home, "update.part"), 0o700)) // the power went during a download
	h.put("update.part/new-1", "tw")
	h.runs("0.1.0")
	h.must(h.fetch("0.1.0"))
	h.want(names(h.home), "ahoy.db update")
	h.want(names(filepath.Join(h.home, "update")), "list program sig")
	h.runs("0.2.0?")
}

func TestWaiting(t *testing.T) {
	h := newHome(t)
	h.m.release("0.2.0", "two")
	old, err := h.shop("0.1.0").Newer(ctx)
	h.must(err)
	h.m.release("0.3.0", "three")
	h.must(h.fetch("0.1.0"))
	if err := h.shop("0.1.0").Fetch(ctx, old, nil); !errors.Is(err, ErrOutdated) {
		t.Fatal("an older one takes the place of a newer one:", err)
	}
	h.m.release("0.4.0", "four")
	h.must(h.fetch("0.1.0"))
	h.runs("0.4.0?")
}

func TestOff(t *testing.T) {
	h := newHome(t)
	h.m.release("0.2.0", "two")
	for what, f := range map[string]func(*Shop){"no list": func(s *Shop) { s.List = "" }, "no key": func(s *Shop) { s.Key = nil },
		"no keeper": func(s *Shop) { s.Notes = "" }, "a build without a number": func(s *Shop) { s.Version = "dev" }} {
		s := h.shop("0.1.0")
		f(s)
		if _, err := s.Newer(ctx); !errors.Is(err, ErrOff) {
			t.Error(what, err)
		}
		if err := s.Fetch(ctx, nil, nil); !errors.Is(err, ErrOff) {
			t.Error(what, err)
		}
	}
	if err := h.shop("0.1.0").Fetch(ctx, nil, nil); !errors.Is(err, ErrOutdated) {
		t.Error(err)
	}
}

/* ---------- somebody means us no good ---------- */

func TestNoTrust(t *testing.T) {
	h := newHome(t)
	ask := func() error {
		t.Helper()
		err := h.fetch("0.1.0")
		h.runs("0.1.0")
		h.want(names(h.home), "ahoy.db")
		return err
	}
	h.m.release("0.2.0", "two")
	good := h.m.files["/get/list.json"]
	h.m.set("/get/list.json", []byte(strings.Replace(string(good), "nicer", "worse", 1)))
	if err := ask(); !errors.Is(err, ErrNotOurs) {
		t.Fatal("a changed list:", err)
	}
	h.m.set("/get/list.json", good)
	for _, other := range []string{"too", "tw", "two and more"} {
		h.m.set("/get/ahoy-0.2.0", []byte(other))
		if err := ask(); !errors.Is(err, ErrDamaged) {
			t.Fatal("another program:", other, err)
		}
	}
	delete(h.m.files, "/get/ahoy-0.2.0")
	if err := ask(); err == nil {
		t.Fatal("no program")
	}
	h.m.release("../../../etc/passwd", "x")
	if err := ask(); err == nil {
		t.Fatal("a strange number")
	}
	h.m.release("0.1.0", "one")
	h.want(ask().Error(), "nothing newer")

	// The caller can't slip in another file.
	h.m.release("0.2.0", "two")
	s := h.shop("0.1.0")
	r, err := s.Newer(ctx)
	h.must(err)
	h.m.set("/get/evil", []byte("evil"))
	r.Files[runtime.GOOS+"-"+runtime.GOARCH] = File{URL: "evil", Size: 4, SHA256: hexed([]byte("evil"))}
	h.must(s.Fetch(ctx, r, nil))
	h.runs("0.2.0?")
	h.want(read1(h.last.Path), "two")
}

// TestKeeperTrustsNobody: Ahoy itself has been taken over and leaves strange things for the keeper.
func TestKeeperTrustsNobody(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	for what, f := range map[string]func(h *home, dir string) error{
		"another program": func(_ *home, d string) error { return os.WriteFile(d+"/program", []byte("too"), 0o700) },
		"a program from outside": func(_ *home, d string) error {
			return errors.Join(os.Remove(d+"/program"), os.Symlink(secret, d+"/program"))
		},
		"a folder": func(_ *home, d string) error {
			return errors.Join(os.Remove(d+"/program"), os.Mkdir(d+"/program", 0o700))
		},
		"no list": func(_ *home, d string) error { return os.Remove(d + "/list") },
		"all from outside": func(_ *home, d string) error {
			return errors.Join(os.RemoveAll(d), os.Symlink(filepath.Dir(secret), d))
		},
		"a pipe": func(_ *home, d string) error { return errors.Join(os.Remove(d+"/list"), pipe(d+"/list")) },
		"data from outside": func(h *home, _ string) error {
			return errors.Join(os.Remove(h.home+"/ahoy.db"), os.Symlink(secret, h.home+"/ahoy.db"))
		},
		"data in a pipe": func(h *home, _ string) error {
			return errors.Join(os.Remove(h.home+"/ahoy.db"), pipe(h.home+"/ahoy.db"))
		},
	} {
		t.Run(what, func(t *testing.T) {
			h := newHome(t)
			h.m.release("0.2.0", "two")
			h.must(h.fetch("0.1.0"))
			h.must(f(h, filepath.Join(h.home, "update")))
			done := make(chan string, 1)
			go func() { done <- h.start() }()
			select {
			case got := <-done:
				h.want(got, "0.1.0")
			case <-time.After(5 * time.Second):
				t.Fatal("the keeper waits for ever")
			}
			h.want(strings.TrimPrefix(h.kept(), "state.2.json state.json"), "")
			if exists(filepath.Join(h.home, "update")) {
				t.Fatal("it stays there")
			}
			h.want(read1(secret), "secret")
		})
	}
	// An old list with a real signature doesn't bring an old mistake back.
	h := newHome(t)
	h.m.release("0.2.0", "two")
	h.must(h.fetch("0.1.0"))
	h.must(os.CopyFS(filepath.Join(h.home, "old"), os.DirFS(filepath.Join(h.home, "update"))))
	h.updated("0.1.0", "0.3.0")
	h.must(os.Rename(filepath.Join(h.home, "old"), filepath.Join(h.home, "update")))
	h.runs("0.3.0")
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func pipe(path string) error { return syscall.Mkfifo(path, 0o600) }

func TestLater(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.2.0", "0.1.9", true}, {"0.10.0", "0.9.0", true}, {"1.0.0", "0.99.99", true}, {"0.2.0", "0.2.0", false}, {"0.1.0", "0.2.0", false},
		{"0.2.0", "dev", false}, {"0.2.0", "", false}, {"v0.2.0", "0.1.0", false}, {"0.02.0", "0.1.0", false}, {"0.2.0-rc1", "0.1.0", false}} {
		if later(c.a, c.b) != c.want {
			t.Error(c)
		}
	}
}
