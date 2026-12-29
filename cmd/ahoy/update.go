package main

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
	"github.com/Fox-Hill-AI/ahoy/internal/outside"
	"github.com/Fox-Hill-AI/ahoy/internal/server"
	"github.com/Fox-Hill-AI/ahoy/internal/update"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// A captain brings a newer Ahoy to the box in the Helm. It comes here, waits until nobody is on the phone, and then Ahoy
// ends, so that the keeper starts the new one. See package update.

const (
	lookEvery = 24 * time.Hour   // while somebody has the Helm open
	lookAgain = time.Hour        // when nobody has answered
	lookFor   = 40 * time.Second // at most
	comesFor  = 2 * time.Hour    // at most
	comesBack = time.Hour        // for what worked when the update came and doesn't now, although the internet is there
	enough    = 30 * time.Minute // for telephones that are off the hook without a call: somebody has left them there
)

// renewal is the box's server.Updater.
type renewal struct {
	log     *slog.Logger
	shop    *update.Shop
	off     bool
	changed func()                     // the Helm has something new to show
	quiet   func() bool                // nobody is on the phone
	fit     func() bool                // all that worked when hand was called still does
	online  func() bool                // the internet is there
	hand    func(version string) error // remembers what the keeper gets, empty when it goes back
	leave   func()                     // ends Ahoy
	kept    func() kept
	seen    func() error
	life    func() context.Context
	rest    time.Duration // between two looks at whether somebody is on the phone

	mu      sync.Mutex
	now     protocol.Update
	release *update.Release
	asked   time.Time // when we looked last, with or without an answer
	back    bool      // somebody wants the version from before
}

// busy says whether something goes on that a second one would disturb. Hold r.mu.
func (r *renewal) busy() bool { return r.now.State != "" }

// Now implements server.Updater.
func (r *renewal) Now() protocol.Update {
	version, trial := update.Running(r.shop.Notes)
	back := r.kept().Back
	r.mu.Lock()
	defer r.mu.Unlock()
	u := r.now
	u.Off, u.Files, u.Back = r.off || !r.shop.On(), r.shop.Tests, name(back)
	u.Test, u.Passed = strings.HasPrefix(version, "test-"), r.shop.Passed()
	if trial && u.State == "" {
		u.State, u.New = "trying", name(version)
	}
	return u
}

// name is what a person sees of a version.
func name(version string) string {
	if strings.HasPrefix(version, "test-") {
		return "test"
	}
	return version
}

// set changes what the Helm shows.
func (r *renewal) set(f func(*protocol.Update)) {
	r.mu.Lock()
	f(&r.now)
	r.mu.Unlock()
	r.changed()
}

// Look implements server.Updater.
func (r *renewal) Look(hurry bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	wait := lookEvery
	if r.now.Problem != "" {
		wait = lookAgain
	}
	if r.busy() || r.off || !r.shop.On() || !hurry && time.Since(r.asked) < wait && !r.asked.IsZero() {
		return
	}
	r.asked, r.now.State = time.Now(), "looking"
	go func() {
		ctx, stop := context.WithTimeout(r.life(), lookFor)
		defer stop()
		found, err := r.shop.Newer(ctx)
		r.set(func(u *protocol.Update) {
			u.State, u.Problem = "", ""
			if err != nil {
				u.Problem = server.ProblemWith(err)
				r.log.Warn("can't look for a newer Ahoy", "error", err)
				return
			}
			at := time.Now()
			r.release, u.Looked, u.New, u.Notes = found, &at, "", ""
			if found != nil {
				u.New, u.Notes = found.Version, found.Notes
			}
		})
	}()
}

// Install implements server.Updater.
func (r *renewal) Install(version string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.busy():
		return update.ErrBusy
	case r.off || !r.shop.On():
		return update.ErrOff
	case update.Trying(r.shop.Notes):
		return update.ErrTooSoon
	case r.release == nil || r.release.Version != version: // it may be another one by now, and the captain has read about this one
		return update.ErrOutdated
	}
	r.now.State, r.now.Percent, r.now.Problem = "coming", 0, ""
	found := r.release
	go func() {
		ctx, stop := context.WithTimeout(r.life(), comesFor)
		defer stop()
		err := r.shop.Fetch(ctx, found, r.percent())
		if err != nil {
			r.log.Warn("the update didn't come", "version", version, "error", err)
			r.set(func(u *protocol.Update) {
				u.State, u.Percent, u.Problem = "", 0, server.ProblemWith(err)
				r.asked = time.Now() // the next look takes the problem away, and somebody should see it before
			})
			return
		}
		r.handOver(version)
	}()
	return nil
}

// Take implements server.Updater.
func (r *renewal) Take(in io.Reader, size int64) error {
	r.mu.Lock()
	if r.busy() {
		r.mu.Unlock()
		return update.ErrBusy
	}
	was := r.now
	r.now = protocol.Update{State: "coming", New: "test", Looked: was.Looked}
	r.mu.Unlock()
	r.changed()
	err := r.shop.Take(in, max(size, 0), r.percent())
	if err != nil {
		r.set(func(u *protocol.Update) { *u = was })
		return err
	}
	go r.handOver(r.shop.Waiting())
	return nil
}

// percent tells the Helm how far it is, but not at every step.
func (r *renewal) percent() func(done, all int64) {
	last, at := 0, time.Time{}
	return func(done, all int64) {
		if p := int(100 * done / all); p >= last+3 && time.Since(at) > time.Second {
			last, at = p, time.Now()
			r.set(func(u *protocol.Update) { u.Percent = p })
		}
	}
}

// handOver waits until nobody is on the phone, and ends Ahoy. Whoever starts it takes what is here, or goes back when
// version is empty.
func (r *renewal) handOver(version string) {
	state := "waiting"
	if version == "" {
		state = "returning"
	}
	remember := func() {
		if err := r.hand(version); err != nil {
			r.log.Error("can't remember which update it is", "error", err)
		}
	}
	remember() // now, because the power may go while we wait
	show := func(state string) { r.set(func(u *protocol.Update) { u.State, u.Percent = state, 0 }) }
	show(state)
	r.log.Info("Ahoy starts again when nobody is on the phone", "with", cmp.Or(version, "the version from before"))
	// Without the internet nobody could see that a new version lets people in from outside. And when it goes away, the
	// calls end, so that it would seem to be a good moment.
	now := func() bool { return r.quiet() && (version == "" || r.fit()) }
	ctx := r.life()
	for whole, looked := time.Now(), time.Now(); ; pause(ctx, r.rest) {
		if ctx.Err() != nil {
			return
		}
		if now() {
			show("starting")
			pause(ctx, r.rest) // until the Helm has heard it
			if now() {
				r.leave()
				return
			}
			show(state) // somebody was faster
		}
		if version == "" || r.fit() {
			whole = time.Now()
		} else if time.Since(looked) >= time.Minute {
			if looked = time.Now(); !r.online() {
				whole = time.Now()
			}
		}
		if time.Since(whole) >= comesBack {
			remember() // what is gone for so long, the new version needn't have either
		}
	}
}

// Back implements server.Updater.
func (r *renewal) Back() error {
	r.mu.Lock()
	was := r.back
	r.back = true // first, so that the trial can't end well any more
	r.mu.Unlock()
	if was {
		return nil
	}
	if err := r.shop.Back(); err != nil {
		r.mu.Lock()
		r.back = false
		r.mu.Unlock()
		return err
	}
	go r.handOver("")
	return nil
}

func (r *renewal) returning() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.back }

// Seen implements server.Updater.
func (r *renewal) Seen() error {
	err := r.seen()
	go r.changed()
	return err
}

/* ---------- the box ---------- */

// renew prepares updates where somebody starts us who can try out a new version. Without one it is nil.
func (g given) renew(b *box) *renewal {
	if g.keeper == "" {
		return nil
	}
	r := &renewal{log: g.log, off: g.updates == "", rest: 2 * time.Second, quiet: b.quiet, fit: func() bool { return b.missing() == "" }, kept: b.memory,
		shop: &update.Shop{List: g.updates, Key: update.Makers(), Version: version, Home: g.dir, Data: update.Data, Notes: g.keeper, Tests: g.tests}}
	r.changed = func() {
		if c := b.company(); c != nil {
			c.s.Changed()
		}
	}
	r.hand = func(version string) error {
		works := b.works()
		return b.keep(func(k *kept) {
			if k.Next, k.Back = version, ""; version != "" {
				k.Worked = works
			}
		})
	}
	r.seen = func() error { return b.keep(func(k *kept) { k.Back = "" }) }
	r.online = func() bool { return online(r.life()) }
	r.life = func() context.Context { b.mu.Lock(); defer b.mu.Unlock(); return b.life }
	r.leave = func() { b.mu.Lock(); end := b.end; b.mu.Unlock(); end(errRenewed) }
	return r
}

// errRenewed ends Ahoy when a new version is here.
var errRenewed = errors.New("a new version is here")

func (b *box) company() *company { b.mu.Lock(); defer b.mu.Unlock(); return b.now }

// quiet says whether nobody at home would notice if the box ended now.
func (b *box) quiet() bool {
	b.mu.Lock()
	c, busy := b.now, b.busy || b.filling
	b.mu.Unlock()
	busy = busy || c != nil && !c.s.Quiet()
	up := slices.ContainsFunc(slices.Concat(b.phones(), b.homemade()), func(t bridge.Telephone) bool { return t.Up || t.Sign == bridge.Ringing })
	return b.still(busy, up)
}

// still counts how long a handset has been up without a call. Somebody who has just hung up may want to dial again.
func (b *box) still(busy, up bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if busy || !up {
		b.upSince = time.Time{}
		return !busy
	}
	if b.upSince.IsZero() {
		b.upSince = time.Now()
	}
	return time.Since(b.upSince) >= enough
}

const wayIn, theBoard, aPhone, aMade, aLine, theKeys = "way-in", "board", "phone", "homemade", "line:", "keys:" // of which line, and of which telephone

// works lists what works now and might not with another version. The rest is what Well always looks at.
func (b *box) works() string {
	var all []string
	if b.letsIn() {
		all = append(all, wayIn)
	}
	if h := b.front.other; h != nil && h.Why() == "" {
		all = append(all, theBoard)
	}
	if _, online := calls(b.phones()); online {
		all = append(all, aPhone)
	}
	if _, online := calls(b.homemade()); online {
		all = append(all, aMade)
	}
	_, ready := b.lines()
	for _, id := range ready {
		all = append(all, aLine+id)
	}
	for _, t := range slices.Concat(b.phones(), b.homemade()) {
		if t.Here && t.Keys {
			all = append(all, theKeys+t.ID)
		}
	}
	return strings.Join(all, " ")
}

// missing is something that worked when the update came and doesn't now, or nothing.
func (b *box) missing() string {
	for _, w := range strings.Fields(b.memory().Worked) {
		ok := true
		if id, isLine := strings.CutPrefix(w, aLine); isLine { // 911 may need it. A captain may have taken it away
			all, ready := b.lines()
			ok = slices.Contains(ready, id) || b.company() != nil && !slices.Contains(all, id)
		} else if id, isPhone := strings.CutPrefix(w, theKeys); isPhone { // 911 needs them, too
			ok = !keyless(slices.Concat(b.phones(), b.homemade()), id)
		}
		switch w {
		case wayIn:
			ok = b.letsIn()
		case theBoard:
			ok = b.front.other != nil && b.front.other.Why() == ""
		case aPhone: // somebody may have unplugged it, or its adapter only looks for us once in a while
			here, online := calls(b.phones())
			ok = online || !here
		case aMade: // they come back by themselves. After one has, the new version can do it, and somebody may switch it off
			c := b.company()
			_, ok = calls(b.homemade())
			ok = ok || update.Trying(b.keeper) && c != nil && c.made.worked()
		}
		if !ok {
			return w
		}
	}
	return ""
}

// letsIn says whether people get in from outside.
func (b *box) letsIn() bool { s := b.way.Now(); return s.Step == outside.Ready && !s.Down }

// lines lists the phone lines, and which of them work.
func (b *box) lines() (all, ready []string) {
	if c := b.company(); c != nil && c.lines != nil {
		return c.lines.Now()
	}
	return nil, nil
}

// phones lists the telephones at this box.
func (b *box) phones() []bridge.Telephone {
	b.mu.Lock()
	br := b.bridge
	b.mu.Unlock()
	if br == nil {
		return nil
	}
	return br.Telephones()
}

// homemade lists the phones that people here made themselves.
func (b *box) homemade() []bridge.Telephone {
	if c := b.company(); c != nil {
		return c.made.phones()
	}
	return nil
}

// calls says whether a telephone is plugged in here, and whether one can call.
func calls(all []bridge.Telephone) (here, online bool) {
	for _, t := range all {
		here = here || t.Here
		online = online || t.Here && (t.Sign == bridge.Ready || t.Sign == bridge.Ringing)
	}
	return here, online
}

// keyless says whether a telephone is here and nobody can dial on it. When it isn't here, somebody may have unplugged it.
func keyless(all []bridge.Telephone, id string) bool {
	return slices.ContainsFunc(all, func(t bridge.Telephone) bool { return t.ID == id && t.Here && !t.Keys })
}

// afterUpdate finds out how the last update went, and tells the captains when it didn't go well.
func (b *box) afterUpdate(ctx context.Context) {
	for ; ctx.Err() == nil && b.memory().Next != ""; pause(ctx, 2*time.Second) {
		c := b.company()
		is, trial := update.Running(b.keeper)
		if trial || c == nil {
			continue
		}
		good, tried := false, false
		if err := b.keep(func(k *kept) {
			// Somebody may have installed a package by hand in the meantime.
			good, tried = k.Next == is || update.Reached(version, k.Next), k.Next == update.Gone(b.keeper)
			if !good && tried {
				k.Back = k.Next
			}
			k.Next, k.Worked = "", ""
		}); err != nil {
			b.log.Error("can't remember how the update went", "error", err)
			continue
		}
		c.s.Changed()
		switch {
		case good:
			b.log.Info("the update went well", "version", version)
		case tried:
			b.log.Warn("the update didn't go well, so the version from before is back", "version", version)
			c.s.Alert("The new Ahoy didn’t run well on your box, so the version from before is back. Your phones work.")
		default: // the keeper's words in the log say why
			b.log.Warn("the keeper hasn't taken the update", "version", version)
			c.s.Alert("Your box couldn’t take the new Ahoy, so nothing has changed. Your phones work.")
		}
	}
}
