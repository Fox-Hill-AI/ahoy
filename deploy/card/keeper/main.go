//go:build linux

// Command keeper looks after Ahoy on the memory card, where nobody can sign in and nobody sees an error message.
//
// It starts `ahoy box` as an ordinary user, and again whenever it ends. If that doesn't help, it shows a plain page in
// Ahoy's place, so that a grown-up at least learns what is wrong. When Ahoy has fetched a newer version of itself, the
// keeper tries that one, and goes back if it doesn't answer. It also gives the box a date to start with, because a
// Raspberry Pi has no clock that goes on without power.
package main

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
	"github.com/Fox-Hill-AI/ahoy/internal/update"
)

const (
	perm = "/perm"        // the family's own part of the card
	data = "/perm/ahoy"   // everything Ahoy remembers
	ours = "/perm/keeper" // newer programs, where Ahoy itself can't change them
	user = 1000           // who Ahoy is on this box
)

// Set when a card is built, see build.sh.
var (
	version   = "dev"
	updateKey = "" // of whoever makes releases; without it no update is taken
	updates   = "" // address of the signed list
)

func main() {
	runtime.LockOSThread() // Ahoy ends with the thread that has started it, and this one lasts as long as we do
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	out := io.Writer(os.Stderr)
	if c, err := os.OpenFile("/dev/console", os.O_WRONLY|syscall.O_NOCTTY, 0); err == nil { // a screen on the box, for whoever has one
		out = io.MultiWriter(os.Stderr, c)
	}
	self, _ := os.Executable()
	go keepTime(ctx, []string{self, filepath.Join(perm, "clock")})

	k := keeper{out: out, page: ":80", quick: 2 * time.Minute, wait: time.Second, most: time.Minute, grace: 10 * time.Second,
		look: 5 * time.Second, steady: 3 * time.Minute, patience: 10 * time.Minute}
	mounts, _ := os.ReadFile("/proc/self/mounts")
	err := errors.New("the family's part of the card can't be written")
	if writable(string(mounts), perm) {
		err = own(data, user)
	}
	if err != nil {
		fmt.Fprintln(out, "keeper:", err)
		k.show(ctx, trouble{Card: true, Why: err.Error()})
		return
	}
	key, _ := base64.StdEncoding.DecodeString(updateKey)
	programs := &update.Locker{Dir: ours, Home: data, Data: update.Data, Card: "/user/ahoy", Version: version, Key: key,
		Say: func(s string) { fmt.Fprintln(out, "keeper:", s) }}
	k.next, k.good = programs.Next, programs.Good
	k.start = func(path string) *exec.Cmd {
		c := exec.Command(path, "box", "--data", data, "--mooring", mooring.Socket)
		c.Dir = data
		// The database may need as much room again while a newer version changes it, and /tmp is only memory here.
		c.Env = append(os.Environ(), "HOME="+data, "USER=ahoy", "AHOY_KEEPER="+ours, "SQLITE_TMPDIR="+data, "AHOY_UPDATES="+cmp.Or(updates, "off"))
		c.SysProcAttr = &syscall.SysProcAttr{
			Credential:  &syscall.Credential{Uid: user, Gid: user},
			AmbientCaps: []uintptr{10}, // CAP_NET_BIND_SERVICE: the page is on port 80
		}
		return alone(c)
	}
	k.run(ctx)
}

// alone makes sure that nothing of a program outlives it, and that it doesn't outlive us. In a space of its own it is the
// first process there, and the kernel ends all others with it. Anything left behind would keep port 80, so that Ahoy could
// never start again, and it could answer in the place of a program on trial.
func alone(c *exec.Cmd) *exec.Cmd {
	c.SysProcAttr.Cloneflags |= syscall.CLONE_NEWPID
	c.SysProcAttr.Pdeathsig = syscall.SIGKILL
	return c
}

// keeper starts a program again and again.
type keeper struct {
	next  func() (update.Run, error)
	good  func() error // the program on trial runs well
	start func(path string) *exec.Cmd
	out   io.Writer // for everything the program says
	page  string    // where Ahoy's page is, and ours about trouble
	quick time.Duration
	wait  time.Duration // before the next start, twice as long each time
	most  time.Duration
	grace time.Duration // to save what it has when it is told to end

	look     time.Duration // how often we ask a program on trial whether it is there
	steady   time.Duration // for how long it has to answer
	patience time.Duration // until when
}

// enough is how often the program may end soon after its start before we show the page.
const enough = 3

func (k *keeper) run(ctx context.Context) {
	wait, quick, last := k.wait, 0, ""
	for ctx.Err() == nil {
		began, why := time.Now(), ""
		r, err := k.next()
		if err != nil {
			fmt.Fprintln(k.out, "keeper:", err)
			why, quick = err.Error(), enough // nothing may run now, so the page is all there is
		} else {
			if r.Version != last {
				wait, quick, last = k.wait, 0, r.Version
			}
			why = k.once(ctx, r)
		}
		if ctx.Err() != nil {
			return
		}
		if err == nil && time.Since(began) >= k.quick {
			wait, quick = k.wait, 0
		}
		quick++
		fmt.Fprintf(k.out, "keeper: Ahoy starts again in %v\n", wait)
		rest, stop := context.WithTimeout(ctx, wait)
		if quick >= enough {
			k.show(rest, trouble{Why: why})
		}
		<-rest.Done()
		stop()
		wait = min(2*wait, k.most)
	}
}

// once runs the program until it ends, and says why it did.
func (k *keeper) once(ctx context.Context, r update.Run) string {
	c, last := k.start(r.Path), &tail{}
	c.Stdout = io.MultiWriter(k.out, last)
	c.Stderr = c.Stdout
	c.WaitDelay = k.grace // whoever else has its output open can't make us wait
	if err := c.Start(); err != nil {
		fmt.Fprintln(k.out, "keeper:", err)
		return err.Error()
	}
	ended, late, why := make(chan error, 1), make(chan struct{}), ""
	go func() { ended <- c.Wait() }()
	if r.Trial {
		var watch sync.WaitGroup
		defer watch.Wait() // so that nobody changes the notes while the next program is chosen
		trial, stop := context.WithCancel(ctx)
		defer stop()
		watch.Go(func() { k.watch(trial, late) })
	}
	select {
	case err := <-ended:
		return last.why(err)
	case <-late:
		why = "version " + r.Version + " doesn't answer"
		fmt.Fprintln(k.out, "keeper:", why)
	case <-ctx.Done():
	}
	_ = c.Process.Signal(syscall.SIGTERM) // it saves what it has
	select {
	case <-ended:
	case <-time.After(k.grace):
		_ = c.Process.Kill()
		<-ended
	}
	return why
}

// watch ends the trial of a new program: well when its page has answered for a while, or by closing late.
func (k *keeper) watch(ctx context.Context, late chan<- struct{}) {
	var since time.Time
	for end := time.Now().Add(k.patience); ; {
		select {
		case <-ctx.Done():
			return
		case <-time.After(k.look):
		}
		switch now := time.Now(); {
		case !k.answers(ctx):
			since = time.Time{}
		case since.IsZero():
			since = now
		case now.Sub(since) >= k.steady:
			err := k.good()
			if err == nil {
				fmt.Fprintln(k.out, "keeper: the new version runs well and stays")
				return
			}
			fmt.Fprintln(k.out, "keeper:", err)
		}
		if time.Now().After(end) {
			close(late)
			return
		}
	}
}

// answers says whether Ahoy is there, and well as far as it can tell. A version that doesn't know the question answers
// that there is no such page, and that is fine too.
func (k *keeper) answers(ctx context.Context) bool {
	host, port, err := net.SplitHostPort(k.page)
	if err != nil {
		return false
	}
	if host == "" {
		host = "127.0.0.1"
	}
	ctx, stop := context.WithTimeout(ctx, k.look)
	defer stop()
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/healthz", nil)
	if err != nil {
		return false
	}
	a, err := http.DefaultTransport.RoundTrip(q)
	if err != nil {
		return false
	}
	_ = a.Body.Close()
	return a.StatusCode < http.StatusInternalServerError
}

// trouble is what the page tells.
type trouble struct {
	Card bool // the family's part of the card is out of reach
	Why  string
}

// show is a page in the place of Ahoy's own until ctx ends.
func (k *keeper) show(ctx context.Context, t trouble) {
	ln, err := net.Listen("tcp", k.page)
	if err != nil {
		fmt.Fprintln(k.out, "keeper: no page about the trouble:", err)
		<-ctx.Done()
		return
	}
	s := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = sorry.Execute(w, t)
	})}
	defer context.AfterFunc(ctx, func() { _ = s.Close() })()
	_ = s.Serve(ln)
	<-ctx.Done()
}

var sorry = template.Must(template.New("").Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<meta http-equiv="refresh" content="20">
<title>Ahoy can't start</title>
<style>
body { margin: 0 auto; max-width: 34rem; padding: 2.5rem 1.25rem; font: 1.125rem/1.55 system-ui, sans-serif; color: #14213d; background: #fbf7ef }
h1 { font-size: 1.75rem; line-height: 1.2 }
pre { padding: 1rem; overflow-x: auto; font-size: .8125rem; background: #fff; border: 1px solid #d8d2c4; border-radius: .5rem }
</style>
{{if .Card}}<h1>This box can't use its memory card</h1>
<p>Pull its power plug, wait ten seconds, and plug it back in. That may take care of it.</p>
<p>If this page comes back, the card is worn out or damaged. Ahoy needs a new card then. Keep the old one: somebody who knows computers may still get your family's data from it.</p>
{{else}}<h1>Ahoy can't start on this box</h1>
<p>It keeps trying by itself. You can also pull the box's power plug, wait ten seconds, and plug it back in.</p>
<p>Your family's data stays on the memory card. Please don't write the card again, because that erases it.</p>
{{end}}<p>While this page is here, the home phone can't make calls.</p>
<p>For whoever helps you:</p>
<pre>{{.Why}}</pre>
</html>
`))

// tail keeps the end of what a program says.
type tail struct {
	mu sync.Mutex
	b  []byte
}

const longest = 16 << 10

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.b = append(t.b, p...); len(t.b) > 2*longest {
		t.b = append([]byte(nil), t.b[len(t.b)-longest:]...)
	}
	return len(p), nil
}

// why finds the reason among the last words. Everybody on the home network can open the page, so ordinary lines of the
// log stay out: only the last error and what follows it count.
func (t *tail) why(err error) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines, at := strings.Split(strings.TrimSpace(string(t.b)), "\n"), -1
	for i, l := range lines {
		if strings.HasPrefix(l, "ahoy: ") || strings.HasPrefix(l, "panic: ") || strings.HasPrefix(l, "fatal error: ") {
			if at = i; !strings.HasPrefix(l, "ahoy: ") {
				break // what follows belongs to it
			}
		}
	}
	end := "It has ended by itself."
	if err != nil {
		end = err.Error()
	}
	if at < 0 {
		return end
	}
	return strings.Join(lines[at:min(at+40, len(lines))], "\n") + "\n" + end
}

/* ---------- the card ---------- */

// writable says whether a part of the card is there and can be written.
func writable(mounts, at string) bool {
	ok := false
	for l := range strings.Lines(mounts) {
		if f := strings.Fields(l); len(f) > 3 && f[1] == at {
			ok = f[2] != "tmpfs" && strings.HasPrefix(f[3]+",", "rw,")
		}
	}
	return ok
}

// own makes the folder and gives everything in it to the user that Ahoy runs as.
func own(dir string, id int) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		if s, ok := i.Sys().(*syscall.Stat_t); ok && int(s.Uid) == id && int(s.Gid) == id {
			return nil
		}
		return os.Lchown(p, id, id)
	})
}

/* ---------- the clock ---------- */

// keepTime starts the clock where it was, or when this program was made, and remembers it every ten minutes. The real
// time comes from the internet a little later. Without a date from us it would be 1970 until then: the hours that a
// parent has set would be wrong, and voice messages would look too old to keep.
func keepTime(ctx context.Context, files []string) {
	if t := newest(files); time.Now().Before(t) {
		v := syscall.NsecToTimeval(t.UnixNano())
		if err := syscall.Settimeofday(&v); err != nil {
			fmt.Fprintln(os.Stderr, "keeper: the clock:", err)
		}
	}
	at := files[len(files)-1]
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Minute):
		}
		if f, err := os.OpenFile(at, os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			f.Close()
			now := time.Now()
			_ = os.Chtimes(at, now, now)
		}
	}
}

func newest(files []string) (t time.Time) {
	for _, f := range files {
		if i, err := os.Stat(f); err == nil && i.ModTime().After(t) {
			t = i.ModTime()
		}
	}
	return t
}
