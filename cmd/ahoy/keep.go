package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/internal/update"
)

// Where systemd starts "ahoy box", it asks the installed program first which one to start: a newer one that Ahoy has
// fetched, or itself. The installed program never changes through the Helm, so there is always one that works. This runs
// as root, and does as little as it can. See package update for the rest.
//
//	ahoy keep next    before each start: chooses the program, and leaves a link to it where systemd looks for it
//	ahoy keep watch   after each start: ends the trial of a new program, or starts Ahoy again when that one isn't well

const (
	keeperDir = "/var/lib/ahoy-keeper"  // newer programs, where Ahoy itself can't change them
	chosen    = "/run/ahoy-keeper/ahoy" // the link
	boxUnit   = "ahoy-box.service"      // what systemd starts

	// Without Tailscale nobody gets in from outside, whatever version runs. So this is where we look for the internet.
	theInternet = "controlplane.tailscale.com:443"
)

type keeper struct {
	update.Locker
	link   string
	ask    func(context.Context) health // how Ahoy is
	online func(context.Context) bool   // the internet is there
	kick   func() error                 // starts it again
	rest   time.Duration                // before we try to read the card again

	look     time.Duration // how often we ask
	steady   time.Duration // for how long it has to be well
	patience time.Duration // until when
	most     time.Duration // for how long it may tell us to wait. A broken version may say anything
}

// health is what Ahoy says about itself.
type health struct {
	why    error // it isn't well
	silent bool  // it says nothing at all, so nobody knows whether somebody is on the phone
	gangway.Trial
}

func keep(ctx context.Context, args []string) error {
	f := newFlags("keep", "Chooses the program that starts, and tries out new ones. Only systemd runs this, see ahoy-box.service.\nUsage: ahoy keep next, or ahoy keep watch")
	dir := f.data()
	own := f.String("keeper", keeperDir, "the `folder` for newer programs")
	link := f.String("link", chosen, "where the `link` to the program goes")
	unit := f.String("unit", boxUnit, "the `name` of the service to start again")
	listen := f.String("listen", ":80", "the `address` where the box has its page")
	tests := f.tests()
	patience := f.Duration("patience", 10*time.Minute, "how `long` a new version may take until it runs well")
	what := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		what, args = args[0], args[1:]
	}
	if err := f.parse(args); err != nil {
		return err
	}
	if f.NArg() > 0 {
		what = ""
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	readable()
	k := keeper{Locker: update.Locker{Dir: *own, Home: *dir, Data: update.Data, Card: self, Version: version, Key: update.Makers(), Tests: *tests,
		Say: func(s string) { fmt.Fprintln(os.Stderr, "keeper:", s) }}, link: *link, rest: time.Second, look: 5 * time.Second, steady: 3 * time.Minute, patience: *patience, most: 4 * time.Hour}
	k.ask = func(ctx context.Context) health { return wellAt(ctx, *listen, k.look) }
	k.online = online
	k.kick = func() error { return exec.Command("systemctl", "--no-block", "try-restart", *unit).Run() } //nolint:gosec // whoever starts us names it
	switch what {
	case "next":
		return k.choose()
	case "watch":
		return k.watch(ctx)
	}
	return errors.New("say what to do: ahoy keep next, or ahoy keep watch")
}

// online says whether the internet is there.
func online(ctx context.Context) bool {
	c, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", theInternet)
	if err == nil {
		_ = c.Close()
	}
	return err == nil
}

// choose leaves the link to the program that starts now. With an error nothing may start, and systemd tries again.
func (k *keeper) choose() error {
	if unlock, err := k.Lock(); err == nil { // else Next says what that means
		defer unlock()
	}
	r, err := k.Next()
	for again := 0; err != nil && again < 8; again++ { // it takes something for lost after a few times only, and counts them itself
		k.Say(err.Error())
		time.Sleep(k.rest)
		r, err = k.Next()
	}
	if err != nil {
		return err
	}
	if r.Trial {
		k.Say("trying out version " + r.Version)
	}
	if err := os.MkdirAll(filepath.Dir(k.link), 0o755); err != nil {
		return err
	}
	next := k.link + ".new"
	if err := os.Remove(next); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return errors.Join(os.Symlink(r.Path, next), os.Rename(next, k.link))
}

// watch sees one start of a new program through its trial. The next start gets a new one of us.
func (k *keeper) watch(ctx context.Context) error {
	now, trying, err := k.Trial()
	if err != nil || !trying {
		return err
	}
	if now.Over {
		return k.again(ctx, true)
	}
	k.Ask = func() error { return k.ask(ctx).why }
	var since time.Time // it is well
	waited, end := time.Duration(0), time.Now().Add(k.patience)
	phone, spared, bad := false, false, 0
	for {
		began := time.Now()
		if pause(ctx, k.look); ctx.Err() != nil {
			return nil //nolint:nilerr // somebody has told us to end
		}
		h := k.ask(ctx)
		if !h.silent {
			phone = h.Phone
		}
		if h.Wait && waited < k.most {
			since = time.Time{}
			took := time.Since(began)
			waited, end = waited+took, end.Add(took)
			continue
		}
		if h.Lost && !k.online(ctx) { // this start shows nothing about the new version
			since, end = time.Time{}, time.Now().Add(k.patience) // a phone line may need minutes to come back after the internet
			if !spared {
				_, err := k.judge(now, k.Spare)
				spared = err == nil
			}
			continue
		}
		var card error // it is well, but the trial can't end
		switch {
		case h.why != nil:
			since = time.Time{}
			bad++
		case since.IsZero():
			since, bad = time.Now(), 0
		case time.Since(since) >= k.steady:
			var done bool
			if done, card = k.judge(now, k.Good); done {
				k.Say("version " + now.Version + " runs well and stays")
				return nil
			}
		}
		// Whatever is well now gets its three minutes, also when the time is over.
		if over := time.Since(end); over > 0 && (bad > 1 || card != nil || h.why != nil && over > k.steady) {
			why := cmp.Or(h.why, card)
			if _, err := k.judge(now, func() error { return k.Bad(why.Error(), card == nil && !h.Lost) }); err != nil {
				k.Say(err.Error()) // then it gets another try, but not for ever
			}
			return k.again(ctx, phone)
		}
	}
}

// hush is how often in a row Ahoy may say nothing while somebody was on the phone. The card may have a slow moment.
const hush = 12

// again starts Ahoy again, as soon as nobody is on the phone. phone is what it has said last.
func (k *keeper) again(ctx context.Context, phone bool) error {
	silent := 0
	for end := time.Now().Add(k.most); time.Now().Before(end); {
		h := k.ask(ctx)
		if silent++; !h.silent {
			phone, silent = h.Phone, 0
		}
		if !phone || silent >= hush {
			break
		}
		if pause(ctx, k.look); ctx.Err() != nil {
			return nil //nolint:nilerr // somebody has told us to end
		}
	}
	return k.kick()
}

// judge ends the trial, unless Ahoy has started again in the meantime: then somebody else watches over it.
func (k *keeper) judge(was update.Trial, end func() error) (done bool, err error) {
	unlock, err := k.Lock()
	if err != nil {
		return false, err
	}
	defer unlock()
	if now, trying, err := k.Trial(); err != nil {
		return false, err
	} else if !trying || now != was {
		return true, nil
	}
	if err := end(); err != nil {
		return false, err
	}
	return true, nil
}

// wellAt asks a box on this computer how it is.
func wellAt(ctx context.Context, listen string, patience time.Duration) (h health) {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return health{why: err}
	}
	if at, err := netip.ParseAddr(host); host == "" || err == nil && at.IsUnspecified() {
		host = "127.0.0.1"
	}
	ctx, stop := context.WithTimeout(ctx, patience)
	defer stop()
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/healthz", nil)
	if err != nil {
		return health{why: err}
	}
	a, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(q) // no proxy, whatever the environment says
	if err != nil {
		return health{why: err, silent: true}
	}
	defer a.Body.Close() //nolint:errcheck // only read
	say, err := io.ReadAll(io.LimitReader(a.Body, 200))
	if err == nil && (a.StatusCode != http.StatusOK || string(say) != "ok\n") {
		err = errors.New(strings.TrimSpace(string(say)))
	}
	return health{why: err, Trial: gangway.ReadTrial(a.Header.Get(gangway.TrialHeader))}
}

func (f flags) tests() *bool {
	return f.Bool("test-builds", false, "let a captain send a program of your own to this box in the Helm, one that the makers of Ahoy haven't signed. For people who build Ahoy themselves")
}

/* ---------- a person at the keyboard ---------- */

// newer is for a person who types "ahoy link" while a newer program looks after the family's data: the installed one can't
// read them any more. It gives back err when there is no other program to ask.
func newer(err error, args ...string) error {
	if !errors.Is(err, store.ErrNewer) {
		return err
	}
	to, e := filepath.EvalSymlinks(chosen)
	if e != nil {
		return err
	}
	if me, e := os.Executable(); e != nil || me == to {
		return err
	}
	// Whoever has a captain's phone can send a test build. It runs as the user "ahoy" and stays that. The data are its own,
	// so it can also make them look newer to somebody who isn't root.
	if strings.HasPrefix(filepath.Base(to), "ahoy-test-") {
		return fmt.Errorf("this box runs a test build, and that one gets no more rights than it has. Type: sudo -u ahoy %s %s", chosen, strings.Join(args, " "))
	}
	return handOver(to, append([]string{"ahoy"}, args...))
}
