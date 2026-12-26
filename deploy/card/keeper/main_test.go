//go:build linux

package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/update"
)

func address(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// lived runs a shell script under a keeper until the test is over.
func lived(t *testing.T, script string) (k *keeper, stop func()) {
	k = &keeper{out: io.Discard, page: address(t), quick: time.Minute, wait: 20 * time.Millisecond, most: 300 * time.Millisecond, grace: 5 * time.Second}
	k.next = func() (update.Run, error) { return update.Run{Version: "0.1.0"}, nil }
	k.start = func(string) *exec.Cmd { return exec.Command("/bin/sh", "-c", script) }
	return k, k.live(t)
}

// live runs a keeper until the test is over.
func (k *keeper) live(t *testing.T) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { k.run(ctx); close(done) }()
	stop = func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("it doesn't stop")
		}
	}
	t.Cleanup(stop)
	return stop
}

func soon(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !f(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("not in time: ", what)
		}
	}
}

func size(p string) int64 {
	i, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return i.Size()
}

func TestStartsAgain(t *testing.T) {
	for _, code := range []string{"0", "1", "125"} {
		f := filepath.Join(t.TempDir(), "starts")
		_, stop := lived(t, "printf x >>"+f+"; exit "+code)
		soon(t, "the third start after code "+code, func() bool { return size(f) >= 3 })
		stop()
	}
}

func TestPage(t *testing.T) {
	dir := t.TempDir()
	k, _ := lived(t, `if [ -e `+dir+`/well ]; then touch `+dir+`/runs; exec sleep 60; fi
echo 'level=INFO msg="open http://ahoy.local/#setup=secret"'; echo 'ahoy: the <database> is broken' >&2; exit 1`)
	page := func() string {
		r, err := http.Get("http://" + k.page)
		if err != nil {
			return ""
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	var p string
	soon(t, "the page", func() bool { p = page(); return p != "" })
	if !strings.Contains(p, "the &lt;database&gt; is broken") || !strings.Contains(p, "exit status 1") || strings.Contains(p, "secret") {
		t.Fatal(p)
	}
	if err := os.WriteFile(dir+"/well", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	soon(t, "a good start", func() bool { return size(dir) > 0 && exists(dir+"/runs") })
	if page() != "" {
		t.Fatal("our page is still in the way")
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestStop(t *testing.T) {
	dir := t.TempDir()
	_, stop := lived(t, `trap 'touch `+dir+`/saved; exit 0' TERM; touch `+dir+`/up; while :; do sleep .05; done`)
	soon(t, "the start", func() bool { return exists(dir + "/up") })
	stop()
	if !exists(dir + "/saved") {
		t.Fatal("it couldn't save what it had")
	}
}

func TestWhy(t *testing.T) {
	for in, want := range map[string]string{
		"level=INFO msg=hello\n":                                      "failed",
		"level=INFO a\nahoy: one\nlevel=INFO secret\nahoy: two\n":     "ahoy: two\nfailed",
		"level=INFO a\npanic: oh\n\ngoroutine 1:\nmain.go:3\n":        "panic: oh\n\ngoroutine 1:\nmain.go:3\nfailed",
		strings.Repeat("level=INFO much\n", 9000) + "ahoy: at last\n": "ahoy: at last\nfailed",
	} {
		l := &tail{}
		for s := range strings.Lines(in) {
			_, _ = l.Write([]byte(s))
		}
		if got := l.why(errors.New("failed")); got != want {
			t.Errorf("%q", got)
		}
		if len(l.b) > 2*longest {
			t.Error("it keeps too much")
		}
	}
}

func TestWritable(t *testing.T) {
	const root = "/dev/root / squashfs ro,relatime 0 0\n"
	for in, want := range map[string]bool{
		root: false,
		root + "/dev/mmcblk0p4 /perm ext4 rw,relatime 0 0\n":        true,
		root + "/dev/mmcblk0p4 /perm ext4 rw 0 0\n":                 true,
		root + "/dev/mmcblk0p4 /perm ext4 ro,relatime 0 0\n":        false,
		root + "tmpfs /perm tmpfs rw 0 0\n":                         false,
		root + "/dev/mmcblk0p4 /perm/other ext4 rw,relatime 0 0\n":  false,
		root + "/dev/mmcblk0p4 /permanent ext4 rw,relatime 0 0\n\n": false,
	} {
		if writable(in, "/perm") != want {
			t.Error(in)
		}
	}
}

func TestOwn(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	if err := own(dir, os.Getuid()); err != nil {
		t.Fatal(err)
	}
	if i, err := os.Stat(dir); err != nil || i.Mode().Perm() != 0o700 {
		t.Fatal(i, err)
	}
}

func TestNewest(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	day := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	for f, at := range map[string]time.Time{a: day, b: day.Add(time.Hour)} {
		if err := errors.Join(os.WriteFile(f, nil, 0o600), os.Chtimes(f, at, at)); err != nil {
			t.Fatal(err)
		}
	}
	if got := newest([]string{a, b, "nowhere"}); !got.Equal(day.Add(time.Hour)) {
		t.Fatal(got)
	}
	if !newest([]string{"nowhere"}).IsZero() {
		t.Fatal("a date out of nothing")
	}
}

// TestTrial: a new version answers, hangs, or ends, and the keeper tells them apart.
func TestTrial(t *testing.T) {
	for _, c := range []struct {
		what, script string
		answers      bool
		good         int
	}{
		{"it answers", "exec sleep 60", true, 1},
		{"it hangs", "exec sleep 60", false, 0},
		{"it hangs and doesn't listen", "trap '' TERM; while :; do sleep .05; done", false, 0},
		{"it ends", "exit 1", false, 0},
	} {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			good, starts := 0, 0
			k := &keeper{out: io.Discard, page: address(t), quick: time.Minute, wait: time.Millisecond, most: time.Millisecond, grace: time.Second,
				look: 20 * time.Millisecond, steady: 200 * time.Millisecond, patience: time.Second}
			k.next = func() (update.Run, error) {
				mu.Lock()
				defer mu.Unlock()
				if starts++; starts > 2 {
					return update.Run{Version: "0.1.0", Path: "old"}, nil
				}
				return update.Run{Version: "0.2.0", Path: "new", Trial: good == 0}, nil
			}
			k.good = func() error { mu.Lock(); defer mu.Unlock(); good++; return nil }
			old := make(chan struct{})
			k.start = func(path string) *exec.Cmd {
				if path == "old" {
					close(old)
					return exec.Command("sleep", "60")
				}
				return exec.Command("/bin/sh", "-c", c.script)
			}
			if c.answers {
				ln, err := net.Listen("tcp", k.page)
				if err != nil {
					t.Fatal(err)
				}
				s := &http.Server{Handler: http.NotFoundHandler()} // any answer will do
				go func() { _ = s.Serve(ln) }()
				defer s.Close()
			}
			k.live(t)
			if !c.answers {
				select {
				case <-old:
				case <-time.After(30 * time.Second):
					t.Fatal("it never goes back")
				}
			} else {
				time.Sleep(1500 * time.Millisecond) // longer than our patience
			}
			mu.Lock()
			defer mu.Unlock()
			if good != c.good || c.answers && starts != 1 {
				t.Fatal(good, starts)
			}
		})
	}
}

// TestNothingToRun: the page is up at once, and Ahoy as soon as it may.
func TestNothingToRun(t *testing.T) {
	k := &keeper{out: io.Discard, page: address(t), quick: time.Minute, wait: 500 * time.Millisecond, most: 500 * time.Millisecond, grace: time.Second}
	var mu sync.Mutex
	well, up := false, filepath.Join(t.TempDir(), "up")
	k.next = func() (update.Run, error) {
		mu.Lock()
		defer mu.Unlock()
		if !well {
			return update.Run{}, errors.New("the family's data can't be put back")
		}
		return update.Run{Version: "0.1.0"}, nil
	}
	k.start = func(string) *exec.Cmd { return exec.Command("/bin/sh", "-c", "touch "+up+"; exec sleep 60") }
	k.live(t)
	soon(t, "the page", func() bool {
		r, err := http.Get("http://" + k.page)
		if err != nil {
			return false
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return strings.Contains(string(b), "can&#39;t be put back")
	})
	if exists(up) {
		t.Fatal("something runs")
	}
	mu.Lock()
	well = true
	mu.Unlock()
	soon(t, "a start", func() bool { return exists(up) })
}

// beating is a script that leaves a process behind, which adds to a file as long as it lives, and doesn't want to go.
func beating(file string) string {
	return `setsid sh -c "trap '' TERM HUP; while :; do echo >>` + file + `; sleep .02; done" &`
}

func still(file string) bool {
	time.Sleep(100 * time.Millisecond) // one that is just ending may finish its line
	n := size(file)
	time.Sleep(300 * time.Millisecond)
	return size(file) > n
}

// TestLeftBehind: what a program leaves behind neither keeps its place nor makes us wait.
func TestLeftBehind(t *testing.T) {
	for _, apart := range []bool{false, true} {
		if apart && os.Getuid() != 0 {
			t.Skip("only root can give a program a space of its own")
		}
		dir := t.TempDir()
		k := &keeper{out: io.Discard, page: address(t), quick: time.Minute, wait: time.Millisecond, most: time.Millisecond, grace: 200 * time.Millisecond}
		k.next = func() (update.Run, error) { return update.Run{Version: "0.1.0"}, nil }
		k.start = func(string) *exec.Cmd {
			c := exec.Command("/bin/sh", "-c", `if [ -e `+dir+`/one ]; then touch `+dir+`/two; exec sleep 60; fi; touch `+dir+`/one
`+beating(dir+"/beat")+` while [ ! -s `+dir+`/beat ]; do sleep .01; done; exit 1`)
			if c.SysProcAttr = (&syscall.SysProcAttr{}); apart {
				return alone(c)
			}
			c.SysProcAttr.Setpgid = true
			t.Cleanup(func() { _ = exec.Command("pkill", "-KILL", "-f", dir).Run() }) // nobody else would
			return c
		}
		k.live(t)
		soon(t, "the next start", func() bool { return exists(dir + "/two") })
		if still(dir+"/beat") == apart {
			t.Fatal("the process that was left behind, in a space of its own:", apart)
		}
	}
}

// TestEndsWithUs: when the keeper itself ends in the middle, the next one finds the place free.
func TestEndsWithUs(t *testing.T) {
	if beat := os.Getenv("AHOY_TEST_BEAT"); beat != "" {
		runtime.LockOSThread()
		k := &keeper{out: io.Discard, grace: time.Second}
		k.start = func(string) *exec.Cmd {
			c := exec.Command("/bin/sh", "-c", beating(beat)+" exec sleep 60")
			c.SysProcAttr = &syscall.SysProcAttr{}
			return alone(c)
		}
		k.once(t.Context(), update.Run{})
		return
	}
	if os.Getuid() != 0 {
		t.Skip("only root can give a program a space of its own")
	}
	beat := filepath.Join(t.TempDir(), "beat")
	c := exec.Command(os.Args[0], "-test.run", "^TestEndsWithUs$")
	c.Env = append(os.Environ(), "AHOY_TEST_BEAT="+beat)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	soon(t, "the start", func() bool { return size(beat) > 0 })
	_ = c.Process.Kill()
	_ = c.Wait()
	if still(beat) {
		t.Fatal("it goes on without us")
	}
}
