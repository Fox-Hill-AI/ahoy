//go:build unix

package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// tester is a home where a person has allowed test builds, with a real program on the card.
func newTester(t *testing.T) *tester {
	h := &tester{home: newHome(t), file: filepath.Join(t.TempDir(), "ahoy")}
	h.onCard("the card's program")
	return h
}

type tester struct {
	*home
	file string // the program on the card
}

func (h *tester) onCard(words string) { h.Helper(); h.must(os.WriteFile(h.file, []byte(words), 0o755)) }

func (h *tester) locker() *Locker {
	l := h.home.locker()
	l.Card, l.Tests = h.file, true
	return l
}

func (h *tester) shop(version string) *Shop {
	s := h.home.shop(version)
	s.Tests, s.Check = true, func(path string) error {
		if !strings.HasPrefix(read1(path), "build") {
			return ErrNoAhoy
		}
		return nil
	}
	return s
}

func (h *tester) send(words string) error {
	return h.shop("0.1.0").Take(strings.NewReader(words), int64(len(words)), nil)
}

// start is like home.start, and shows what runs instead of its number.
func (h *tester) start() string {
	h.Helper()
	r, err := h.locker().Next()
	if err != nil {
		return "error: " + err.Error()
	}
	if h.last = r; r.Trial {
		return read1(r.Path) + "?"
	}
	return read1(r.Path)
}

func (h *tester) runs(want ...string) {
	h.Helper()
	for _, w := range want {
		h.want(h.start(), w)
	}
}

func TestTestBuild(t *testing.T) {
	h := newTester(t)
	h.runs("the card's program")
	h.must(h.send("build one"))
	if w := h.shop("0.1.0").Waiting(); !testName.MatchString(w) {
		t.Fatalf("%q is waiting", w)
	}
	h.runs("build one?")
	h.put("ahoy.db", "changed by build one")
	h.must(h.locker().Good())
	h.runs("build one", "build one")
	h.want(h.words("ahoy.db"), "changed by build one")

	// The next one doesn't run. Whoever sends it again means it.
	for range 2 {
		h.must(h.send("build two"))
		h.runs("build two?")
		h.put("ahoy.db", "broken by build two")
		h.runs("build two?", "build two?", "build one")
		h.want(h.words("ahoy.db"), "changed by build one")
		if f := h.shop("0.1.0").Failed(); len(f) > 0 {
			t.Fatal(f)
		}
	}

	// The same one again is no news, and neither is the one on the card when that runs.
	h.must(h.send("build one"))
	h.runs("build one")
	if exists(filepath.Join(h.home.home, come)) {
		t.Error("what came is still there")
	}

	// Another program on the card goes first, whatever its number. There is no other way to say so.
	h.onCard("the card's second program")
	h.runs("the card's second program")
	if k := h.kept(); strings.Contains(k, "ahoy-") {
		t.Error("still there:", k)
	}
}

// TestReleaseAfterTestBuild: a test build counts as the version it was sent to.
func TestReleaseAfterTestBuild(t *testing.T) {
	h := newTester(t)
	h.must(h.send("build one"))
	h.runs("build one?")
	h.must(h.locker().Good())
	s := h.shop("test") // that's what a test build says about itself
	if !s.On() {
		t.Fatal("no way back to releases")
	}
	h.m.release("0.1.0", "old")
	if r, err := s.Newer(ctx); r != nil || err != nil {
		t.Fatal(r, err)
	}
	h.m.release("0.2.0", "release 0.2.0")
	r, err := s.Newer(ctx)
	h.must(err)
	if r == nil {
		t.Fatal("a test build doesn't see the next release")
	}
	h.must(s.Fetch(ctx, r, nil))
	h.runs("release 0.2.0?")
	h.must(h.locker().Good())
	h.runs("release 0.2.0")
	h.must(h.send("build two"))
	h.runs("build two?")
	h.must(h.locker().Good())
	n, err := recall(h.dir)
	h.must(err)
	h.want(n.Now.release(), "0.2.0")
}

// TestNoTestBuilds: only a person at the box allows them. Ahoy itself can write whatever it wants, and the keeper leaves it.
func TestNoTestBuilds(t *testing.T) {
	h := newTester(t)
	s := h.shop("0.1.0")
	s.Tests = false
	if err := s.Take(strings.NewReader("build"), 5, nil); !errors.Is(err, ErrOff) {
		t.Error(err)
	}
	s = h.shop("0.1.0")
	s.Notes = ""
	if err := s.Take(strings.NewReader("build"), 5, nil); !errors.Is(err, ErrOff) {
		t.Error("without a keeper:", err)
	}
	h.must(h.send("build one"))
	l := h.locker()
	l.Tests = false
	h.must(os.MkdirAll(h.dir, 0o755))
	h.must(remember(h.dir, &notes{Gone: h.shop("0.1.0").Waiting()}))
	r, err := l.Next()
	h.must(err)
	h.want(r.Path, h.file)
	h.want(Gone(h.dir), "") // it has gone back from it once, but not this time
	if exists(filepath.Join(h.home.home, come)) {
		t.Error("it is still there")
	}

	// Once nobody may send any, the one from before has to go, too.
	for _, good := range []bool{true, false} {
		h.must(h.send("build one"))
		h.runs("build one?")
		h.put("ahoy.db", "changed by build one")
		if good {
			h.must(h.locker().Good())
		}
		r, err = l.Next()
		h.must(err)
		h.want(r.Path, h.file)
		if k := h.kept(); strings.Contains(k, "ahoy-") {
			t.Error("still there:", k)
		}
		h.want(h.words("ahoy.db"), map[bool]string{true: "changed by build one", false: "the family"}[good])
		h.put("ahoy.db", "the family")
	}
	// Also when another test build is on trial.
	h.must(h.send("build one"))
	h.runs("build one?")
	h.must(h.locker().Good())
	h.must(h.send("build two"))
	h.runs("build two?")
	r, err = l.Next()
	h.must(err)
	h.want(r.Path, h.file)
	// Without notes, too.
	h.must(h.send("build one"))
	h.runs("build one?")
	h.must(h.locker().Good())
	h.must(errors.Join(os.Remove(filepath.Join(h.dir, "state.json")), os.Remove(filepath.Join(h.dir, "state.2.json"))))
	r, err = l.Next()
	h.must(err)
	h.want(r.Path, h.file)
}

// TestTestBuildLies: what Ahoy hands over needn't be what it says.
func TestTestBuildLies(t *testing.T) {
	good := strings.Repeat("ab", 32)
	for _, x := range []struct{ what, test, program string }{
		{"another program", good, "build one"}, {"no sum", "", "x"}, {"a path", "../../../../../../../../../etc/passwd", "x"}, {"a long one", good + good, "x"},
	} {
		h := newTester(t)
		h.runs("the card's program")
		dir := filepath.Join(h.home.home, come)
		h.must(errors.Join(os.Mkdir(dir, 0o700), os.WriteFile(filepath.Join(dir, "test"), []byte(x.test), 0o600), os.WriteFile(filepath.Join(dir, "program"), []byte(x.program), 0o600)))
		if got := h.start(); got != "the card's program" || exists(dir) {
			t.Errorf("%s: %s runs", x.what, got)
		}
	}
	// A signed release that says it's a test build as well is a test build, and one of the two sums is wrong.
	h := newTester(t)
	h.m.release("0.2.0", "release 0.2.0")
	h.must(h.fetch("0.1.0"))
	h.must(os.WriteFile(filepath.Join(h.home.home, come, "test"), []byte(good), 0o600))
	h.runs("the card's program")
}

func TestSentInPieces(t *testing.T) {
	h := newTester(t)
	s := h.shop("0.1.0")
	if err := s.Take(strings.NewReader("build"), 6, nil); !errors.Is(err, ErrDamaged) {
		t.Error("too short:", err)
	}
	if err := s.Take(strings.NewReader("build"), 4, nil); !errors.Is(err, ErrDamaged) {
		t.Error("too long:", err)
	}
	if err := s.Take(io.MultiReader(strings.NewReader("build"), broken{}), 0, nil); err == nil {
		t.Error("it was cut off")
	}
	if err := h.send("a picture"); !errors.Is(err, ErrNoAhoy) {
		t.Error(err)
	}
	if n := names(h.home.home); n != "ahoy.db" {
		t.Error("left behind:", n)
	}
	h.must(s.Take(strings.NewReader("build"), 0, nil)) // nobody knows how much will come
	h.runs("build?")
	if err := h.send("build two"); !errors.Is(err, ErrTooSoon) {
		t.Error("on trial:", err)
	}
}

type broken struct{}

func (broken) Read([]byte) (int, error) { return 0, errors.New("cut off") }

func TestAskedBack(t *testing.T) {
	h := newHome(t)
	if err := h.shop("0.1.0").Back(); !errors.Is(err, ErrOutdated) {
		t.Error("nothing is on trial:", err)
	}
	h.put(goBack, "") // left from somewhere
	h.runs("0.1.0")
	h.m.release("0.2.0", "program 0.2.0")
	h.must(h.fetch("0.1.0"))
	h.runs("0.2.0?")
	h.put("ahoy.db", "changed")
	h.must(h.shop("0.2.0").Back())
	h.runs("0.1.0", "0.1.0")
	h.want(h.words("ahoy.db"), "the family")
	if exists(filepath.Join(h.home, goBack)) {
		t.Error("it would go back again")
	}
	if r, err := h.shop("0.1.0").Newer(ctx); r != nil || err != nil {
		t.Error("the one that nobody wanted is offered again", err)
	}
	// Once the trial is over, a leftover changes nothing.
	h.updated("0.1.0", "0.3.0")
	h.put(goBack, "")
	h.runs("0.3.0", "0.3.0")
}

// TestAskedBackOnABadCard: what a captain has asked for isn't forgotten because the card can't be read for a moment.
func TestAskedBackOnABadCard(t *testing.T) {
	h := newHome(t)
	h.m.release("0.2.0", "program 0.2.0")
	h.must(h.fetch("0.1.0"))
	h.runs("0.2.0?")
	h.must(h.shop("0.2.0").Back())
	l, at := h.locker(), filepath.Join(h.dir, "before", "ahoy.db")
	h.must(errors.Join(os.Rename(at, at+".x"), os.Mkdir(at, 0o700))) // reading a folder fails, but it is there
	if r, err := l.Next(); err == nil {
		t.Error("it starts all the same:", r)
	}
	h.must(errors.Join(os.Remove(at), os.Rename(at+".x", at)))
	r, err := l.Next()
	h.must(err)
	h.want(r.Path, l.Card)
}

// TestComesBackByItself: a program that has to go can't put itself on trial again. It may also still lie there because the
// power went.
func TestComesBackByItself(t *testing.T) {
	h := newTester(t)
	h.must(h.send("build"))
	h.runs("build?")
	shop := h.shop("0.1.0")
	shop.Notes = t.TempDir() // it doesn't care about the trial
	h.must(shop.Take(strings.NewReader("build"), 5, nil))
	h.must(h.locker().Bad("a test", true))
	h.runs("the card's program", "the card's program")
}

// TestSpare: a start without the internet doesn't count, but a program can't live on that.
func TestSpare(t *testing.T) {
	h := newHome(t)
	h.m.release("0.2.0", "program 0.2.0")
	h.must(h.locker().Spare()) // nothing is on trial
	h.must(h.fetch("0.1.0"))
	for range tries + spares {
		h.runs("0.2.0?")
		h.must(h.locker().Spare())
	}
	h.runs("0.1.0")
}

// TestBackBeforeGood: while somebody is on the phone after a captain has asked for the version from before, the new one
// may not stay.
func TestBackBeforeGood(t *testing.T) {
	h := newHome(t)
	h.m.release("0.2.0", "program 0.2.0")
	h.must(h.fetch("0.1.0"))
	h.runs("0.2.0?")
	last := h.locker()
	last.Ask = func() error { return errors.New("somebody has asked for the one before") } // that very moment
	if last.Good() == nil {
		t.Error("it stays, though it says that it has to go")
	}
	h.must(h.shop("0.2.0").Back())
	if h.locker().Good() == nil {
		t.Error("somebody has asked for the one before, and this one stays")
	}
	h.runs("0.1.0")
	h.want(Gone(h.dir), "0.2.0")
	h.want(h.shop("0.1.0").Passed(), "0.2.0")
	h.want(h.shop("0.2.0").Passed(), "")

	// Once it is decided that it goes, it goes, whatever happens before the next start.
	h.m.release("0.3.0", "program 0.3.0")
	h.must(h.fetch("0.1.0"))
	h.runs("0.3.0?")
	h.must(h.locker().Bad("no way in", false))
	h.must(h.locker().Bad("no way in", true))
	if h.locker().Good() == nil {
		t.Error("it stays after all")
	}
	if now, ok, err := h.locker().Trial(); !ok || err != nil || !now.Over {
		t.Error(now, ok, err)
	}
	h.runs("0.1.0")
	if r, err := h.shop("0.1.0").Newer(ctx); r == nil || err != nil {
		t.Error("nobody has blamed it, but it can't come again:", err)
	}
	h.must(h.fetch("0.1.0"))
	h.runs("0.3.0?")
	h.want(Gone(h.dir), "")
}

// TestCutOffWhileTaking: copying the family's data may take longer than systemd waits. Then the old version has to run.
func TestCutOffWhileTaking(t *testing.T) {
	h := newHome(t)
	h.m.release("0.2.0", "program 0.2.0")
	cut := func(times int) { // as when the keeper is killed on the way
		h.must(h.fetch("0.1.0"))
		h.must(os.MkdirAll(h.dir, 0o755))
		h.must(remember(h.dir, &notes{Count: 9, Taking: times}))
	}
	cut(1)
	h.runs("0.2.0?")
	h.must(h.locker().Bad("a test", false))
	h.runs("0.1.0")
	cut(2)
	h.runs("0.1.0", "0.1.0")
	h.must(h.fetch("0.1.0"))
	h.runs("0.2.0?")
	h.must(h.locker().Good())

	l := h.locker()
	l.until = time.Now().Add(-time.Second)
	if _, err := io.ReadAll(l.hurried(strings.NewReader("a lot"))); err == nil {
		t.Error("it copies for ever")
	}
}

// TestWrapped: nobody has signed what is around the program.
func TestWrapped(t *testing.T) {
	if testing.Short() {
		t.Skip("packing takes a while")
	}
	pack := func(name string, size int64) io.Reader {
		in, out := io.Pipe()
		go func() {
			z, _ := gzip.NewWriterLevel(out, gzip.BestSpeed)
			w := tar.NewWriter(z)
			_ = w.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: size, Typeflag: tar.TypeReg})
			_, _ = io.CopyN(w, zeros{}, size)
			_ = w.WriteHeader(&tar.Header{Name: "ahoy", Mode: 0o755, Size: 1, Typeflag: tar.TypeReg})
			_, _ = w.Write([]byte("x"))
			_, _, _ = w.Close(), z.Close(), out.Close()
		}()
		t.Cleanup(func() { _ = in.Close() })
		return in
	}
	if _, err := inside(pack("LICENSE", 1<<20)); err != nil {
		t.Error(err)
	}
	if _, err := inside(pack("LICENSE", aroundIt+1)); !errors.Is(err, ErrDamaged) {
		t.Error("it unpacks whatever comes:", err)
	}
}

type zeros struct{}

func (zeros) Read(b []byte) (int, error) { clear(b); return len(b), nil }

func TestTrialOf(t *testing.T) {
	h := newHome(t)
	if _, ok, err := h.locker().Trial(); ok || err != nil {
		t.Error("a new box:", ok, err)
	}
	h.m.release("0.2.0", "program 0.2.0")
	h.must(h.fetch("0.1.0"))
	h.runs("0.2.0?", "0.2.0?")
	if now, ok, err := h.locker().Trial(); !ok || err != nil || now != (Trial{Version: "0.2.0", Try: 2}) {
		t.Error(now, ok, err)
	}
	h.must(h.locker().Good())
	if now, ok, err := h.locker().Trial(); ok || err != nil || now.Version != "0.2.0" {
		t.Error(now, ok, err)
	}
}

func TestLock(t *testing.T) {
	h := newHome(t)
	first, err := h.locker().Lock()
	h.must(err)
	got := make(chan string)
	go func() {
		second, err := h.locker().Lock()
		if err != nil {
			got <- err.Error()
			return
		}
		got <- ""
		second()
	}()
	select {
	case <-got:
		t.Error("two at once")
	default:
	}
	first()
	h.want(<-got, "")
}

func TestInside(t *testing.T) {
	packed := func(names ...string) []byte {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		w := tar.NewWriter(z)
		for _, n := range names {
			_ = w.WriteHeader(&tar.Header{Name: n, Mode: 0o755, Size: int64(len(n)), Typeflag: tar.TypeReg})
			_, _ = w.Write([]byte(n))
		}
		_, _ = w.Close(), z.Close()
		return b.Bytes()
	}
	zipped := func(names ...string) []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		for _, n := range names {
			f, _ := w.Create(n)
			_, _ = f.Write([]byte(n))
		}
		_ = w.Close()
		return b.Bytes()
	}
	for _, x := range []struct {
		what string
		file []byte
		want string
		err  error
	}{
		{"a program", []byte("\x7fELF"), "\x7fELF", nil}, {"nothing", nil, "", nil},
		{"a release", packed("LICENSE", "./ahoy", "README.md"), "./ahoy", nil}, {"a release without it", packed("LICENSE", "ahoy-phone"), "", ErrNoAhoy},
		{"files for a card", zipped("ahoy/ahoy.txt", "ahoy/", "ahoy/ahoy"), "ahoy/ahoy", nil}, {"some zip", zipped("a.txt"), "", ErrNoAhoy},
		{"half a release", packed("LICENSE", "ahoy")[:30], "", io.ErrUnexpectedEOF},
	} {
		at := filepath.Join(t.TempDir(), "sent")
		if err := os.WriteFile(at, x.file, 0o600); err != nil {
			t.Fatal(err)
		}
		in, done, err := ahoyIn(at)
		if !errors.Is(err, x.err) {
			t.Errorf("%s: %v", x.what, err)
		}
		if err != nil {
			continue
		}
		if b, err := io.ReadAll(in); err != nil || string(b) != x.want {
			t.Errorf("%s: %q, %v", x.what, b, err)
		}
		done()
	}
}

// TestOurs builds small programs, because only the compiler knows what it writes into them.
func TestOurs(t *testing.T) {
	if err := ours("tests_test.go"); !errors.Is(err, ErrNoAhoy) {
		t.Error("no program at all:", err)
	}
	if self, _ := os.Executable(); !errors.Is(ours(self), ErrNoAhoy) {
		t.Error("another program is no Ahoy")
	}
	if testing.Short() {
		t.Skip("building takes a while")
	}
	other := "arm64"
	if runtime.GOARCH == other {
		other = "amd64"
	}
	dir := t.TempDir()
	for name, text := range map[string]string{"go.mod": "module github.com/Fox-Hill-AI/ahoy\n\ngo 1.24\n", "cmd/ahoy/main.go": "package main\n\nfunc main() {}\n"} {
		at := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	for arch, want := range map[string]error{runtime.GOARCH: nil, other: ErrOther} {
		to := filepath.Join(dir, arch)
		c := exec.Command("go", "build", "-o", to, "./cmd/ahoy")
		c.Dir, c.Env = dir, append(os.Environ(), "GOARCH="+arch, "CGO_ENABLED=0", "GOFLAGS=")
		if say, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, say)
		}
		if err := ours(to); !errors.Is(err, want) || want == nil && err != nil {
			t.Errorf("for %s: %v", arch, err)
		}
	}
}
