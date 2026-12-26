package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/ata"
	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
	"github.com/Fox-Hill-AI/ahoy/internal/chest"
	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
	"github.com/Fox-Hill-AI/ahoy/internal/outside"
	"github.com/Fox-Hill-AI/ahoy/internal/server"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/internal/update"
	"github.com/Fox-Hill-AI/ahoy/web"
)

// What the page that sets up the box shows and does. Everybody on the home network can open it, kids too, so it never
// gives away anything about the family, and nothing on it weakens what a grown-up has decided.

// lost is a captain who has no phone left. They show who they are by signing in at Tailscale again, with the account
// the box belongs to. A kid can't do that.
//
// A kid could try to get a parent to do it for them, who thinks that the box itself needs it. So all captains hear at
// once that somebody has begun, nobody else sees the page at Tailscale meanwhile, and it can't begin while somebody
// signs in for the box.
type lost struct {
	ticket string // which browser this is about
	before int    // Way.Renewed when it began
	until  time.Time
	busy   bool // the link is being made
	link   string
}

// open is true until they have shown who they are, or have run out of time.
func (l *lost) open() bool { return l.ticket != "" && l.link == "" && time.Now().Before(l.until) }

// asked is the last time somebody wanted to sign in for the box, before its sign-in runs out.
type asked struct {
	at     time.Time
	before int // Way.Renewed
}

const lostFor, askedFor = 15 * time.Minute, time.Hour

const lostCookie = "ahoy-lost"

func (b *box) State(r *http.Request) gangway.State {
	way := b.way.Now()
	_, home, err := b.owner()
	var copied *time.Time
	if home {
		err = b.db.Do(func(tx *store.Tx) (err error) { copied, err = server.Copied(tx); return err })
	}
	if err != nil {
		return gangway.State{Version: version, Phones: []gangway.Phone{}, Wrecked: true}
	}
	theirs := b.isLost(r)
	if theirs {
		b.letBackIn()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	at, moored := b.berth()
	s := gangway.State{Version: version, Here: b.numbers(), Cable: b.cabled(), Phones: []gangway.Phone{}, Install: b.install, Left: b.left, Where: b.kept.Where, Server: b.kept.Server,
		Step: string(way.Step), URL: way.URL, Name: way.Name, Why: way.Why, Down: way.Down, Since: int(time.Since(b.since).Seconds()), Home: home, Copied: copied}
	if b.moored.Wifi == mooring.On {
		s.Wifi = b.moored.Home
	}
	if !way.Ends.IsZero() {
		s.Ends = &way.Ends
	}
	if s.Name == "" {
		s.Name = b.kept.Name
	}
	s.Elsewhere = home && b.kept.Where == ""
	if own := b.front.other; own != nil {
		s.Board, s.Broke, s.Keypad = true, own.Why(), own.Keypad()
		s.Plain, s.Button = !own.Board(), own.Button()
	}
	if b.bridge != nil {
		for _, t := range b.bridge.Telephones() {
			s.Phones = append(s.Phones, gangway.Phone{Name: labelOf(t.ID), State: stateOf(t), Ours: t.Ours})
		}
	}
	if !b.without.IsZero() {
		s.Waited = int(time.Since(b.without).Seconds())
		adapter := b.store != nil && !b.store.Empty() // nothing else has to be told where we are
		s.Moved = adapter && moored && b.kept.Home != "" && b.kept.Home != at.net.Addr().String()
		s.Wake = adapter && time.Since(time.Unix(b.kept.Wake, 0)) < 7*24*time.Hour // after that they do without that phone
	}
	for _, f := range b.found {
		if !f.Ours || s.Waited > 0 {
			s.Adapters = append(s.Adapters, labelOf(f.MAC))
		}
	}
	if way.Step == outside.Ready && !home && !b.ending {
		if b.token == "" {
			t, err := server.SetupToken(b.db)
			if err != nil {
				b.log.Error("can't make the link for the first captain", "error", err)
			}
			b.token = t
		}
		if b.token != "" {
			s.Link = "https://" + way.Name + "/#setup=" + b.token
		}
	}
	switch {
	case theirs && b.lost.link != "":
		s.Lost, s.Link = "done", b.lost.link
	case theirs:
		s.Lost = "sign-in"
	case home:
		// A page to sign in is only for who asked for it, unless the box itself needs it.
		s.Taken = b.lost.open()
		needs := way.Step == outside.SignIn || way.Step == outside.TurnOn || way.Step == outside.Approve || b.asking() && ending(way.Ends)
		if s.Taken || !needs {
			s.URL = ""
		}
	}
	return s
}

// ending is true when it's time to sign in again at Tailscale.
func ending(at time.Time) bool { return !at.IsZero() && time.Until(at) < 45*24*time.Hour }

// asking is true while somebody signs in for the box. Hold b.mu.
func (b *box) asking() bool {
	return time.Since(b.asked.at) < askedFor && b.way.Renewed() == b.asked.before
}

// isLost says whether this is the browser of a captain without a phone.
func (b *box) isLost(r *http.Request) bool {
	c, err := r.Cookie(lostCookie)
	b.mu.Lock()
	defer b.mu.Unlock()
	return err == nil && b.lost.ticket != "" && time.Now().Before(b.lost.until) && subtle.ConstantTimeCompare([]byte(c.Value), []byte(b.lost.ticket)) == 1
}

// letBackIn makes the link for a captain without a phone, once they have shown who they are.
func (b *box) letBackIn() {
	b.mu.Lock()
	was, at := b.lost, b.now
	due := was.open() && !was.busy && b.way.Renewed() > was.before && at != nil
	if due {
		b.lost.busy = true
	}
	b.mu.Unlock()
	if !due {
		return
	}
	token, err := at.s.OwnerLink() // it may ask us something, so not while we hold b.mu
	b.mu.Lock()
	defer b.mu.Unlock()
	if err != nil || b.lost.ticket != was.ticket {
		b.lost.busy = false
		return
	}
	b.lost.link = "https://" + b.kept.Name + "/#join=" + token
	b.log.Warn("a captain has shown who they are with the box's Tailscale account, and got a new sign-in link")
}

// labelOf is how a person finds an adapter: the end of the number on its label.
func labelOf(id string) string {
	mac, _, _ := strings.Cut(id, "-")
	if len(mac) != 12 {
		return id
	}
	mac = strings.ToUpper(mac)
	return mac[6:8] + ":" + mac[8:10] + ":" + mac[10:]
}

// nameOf tells telephones apart in the Helm.
func nameOf(id string) string {
	if id == "hat" {
		return "on the box"
	}
	return labelOf(id)
}

func stateOf(t bridge.Telephone) string {
	switch {
	case !t.Here:
		return "gone"
	case t.Up:
		return "up"
	case t.Sign == bridge.Ringing:
		return "ringing"
	case t.Used:
		return "used"
	}
	return "quiet"
}

// Well says whether everything that should run does: the server and the telephones, not only this page. Without the
// internet a box is well too, because that isn't ours to mend. Without a cable nobody can tell yet, so that counts only
// after a while: the keeper would keep a new version that has shown nothing.
//
// A new version on trial also has to do what the one before did. Above all people must get in from outside: without that,
// no captain could reach the Helm to mend it. And when somebody has asked for the version from before, it may not stay.
func (b *box) Well() error {
	if err := b.runs(); err != nil {
		return err
	}
	if !update.Trying(b.keeper) {
		return nil
	}
	if b.renewal.returning() {
		return errors.New("somebody has asked for the version from before")
	}
	if w := b.missing(); w != "" {
		return errors.New("it worked before the update and doesn't now: " + w)
	}
	return nil
}

// Trial says more about a new version to the keeper.
func (b *box) Trial() gangway.Trial {
	if !update.Trying(b.keeper) {
		return gangway.Trial{}
	}
	why := b.runs()
	return gangway.Trial{Phone: !b.quiet(), Wait: b.renewal.returning(), Lost: why == nil && b.missing() != "" || errors.Is(why, errNoNetwork)}
}

var errNoNetwork = errors.New("the telephones don't run, because there is no network")

func (b *box) runs() error {
	_, home, err := b.owner()
	if err != nil {
		return errors.New("the family's data can't be read")
	}
	b.mu.Lock()
	_, moored := b.berth()
	switch {
	case home && b.kept.Where == "":
		err = errors.New("the family belongs to another server")
	case b.now == nil && b.kept.Where == here && b.kept.Name != "":
		err = errors.New("the server doesn't run")
	case b.bridge == nil && (moored || time.Since(b.began) <= noCable):
		if err = errors.New("the telephones don't run"); !b.us.IsValid() {
			err = errNoNetwork
		}
	}
	b.mu.Unlock()
	return err
}

// noCable leaves the keeper enough of its ten minutes for three good ones.
const noCable = 6 * time.Minute

func (b *box) Ring() {
	b.mu.Lock()
	br := b.bridge
	b.mu.Unlock()
	if br != nil {
		br.Hello()
	}
}

func (b *box) Look(ctx context.Context) error {
	b.mu.Lock()
	s := b.settings
	b.mu.Unlock()
	if s == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	found, err := s.Find(ctx)
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.found = found
	b.mu.Unlock()
	return nil
}

// Install sets up an adapter with the password from its label. It never tries twice by itself, because a few wrong
// passwords make an adapter deaf for a while.
func (b *box) Install(adapter, password string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	i := slices.IndexFunc(b.found, func(f ata.Found) bool { return labelOf(f.MAC) == adapter })
	switch {
	case b.busy || b.all == nil:
		return gangway.Sorry("One moment, the last try is still going.")
	case i < 0 || b.settings == nil:
		return gangway.Sorry("That adapter isn’t there any more. Look again.")
	case strings.TrimSpace(password) == "":
		return gangway.Sorry("Type the password from the label.")
	}
	f, s := b.found[i], b.settings
	b.busy, b.install, b.left = true, "busy", 0
	b.all.Go(func() {
		ctx, cancel := context.WithTimeout(b.life, 4*time.Minute)
		defer cancel()
		err := s.Install(ctx, f, password)
		b.mu.Lock()
		defer b.mu.Unlock()
		b.busy = false
		wrong := ata.WrongPassword{}
		switch {
		case err == nil:
			b.install, b.without = "done", time.Now()
		case errors.As(err, &wrong):
			b.install, b.left = "wrong", wrong.Left
		case errors.Is(err, ata.ErrLocked):
			b.install = "locked"
		case errors.Is(err, ata.ErrSilent):
			b.install = "silent"
		default:
			b.install = "failed"
		}
		if err != nil {
			b.log.Warn("could not set up the adapter", "mac", f.MAC, "error", err)
		}
	})
	return nil
}

var (
	errCard   = gangway.Sorry("The box can’t read its card right now. Unplug it, plug it in again, and try once more in two minutes.")
	errFamily = gangway.Sorry("This box already has a family of its own.")
)

// free is nil when nobody at all relies on this box. Then it can become something else.
func (b *box) free() error {
	if _, ok, err := b.owner(); err != nil {
		return errCard
	} else if ok {
		return errFamily
	}
	k := b.memory()
	if k.Where != there {
		return nil
	}
	if held, err := bridge.Held(b.dir, k.Server); err != nil {
		return errCard
	} else if held {
		return gangway.Sorry("The home phone here belongs to somebody on the other Ahoy. A captain has to remove it there first, in the Helm, while it’s plugged in here. If that Ahoy is gone for good, start this box with a fresh card.")
	}
	return nil
}

func (b *box) Address() error {
	if err := b.free(); errors.Is(err, errFamily) {
		return nil // it has one
	} else if err != nil {
		return err
	}
	return b.keep(func(k *kept) { k.Where, k.Server = here, "" })
}

// There makes this box only the place where the telephones plug in: the family is on another Ahoy already.
func (b *box) There(ctx context.Context, at string) error {
	if err := b.free(); err != nil {
		return err
	}
	if at = strings.TrimSpace(at); at == "" { // back to the choice
		return b.keep(func(k *kept) { k.Where, k.Server = "", "" })
	}
	if !strings.Contains(at, "://") {
		at = "https://" + at
	}
	u, err := url.Parse(at)
	if err != nil || u.Host == "" || !strings.Contains(u.Host, ".") {
		return gangway.Sorry("That doesn’t look like an address. It starts with https:// and is in every link you got from your Ahoy.")
	}
	if u.Scheme != "https" {
		return gangway.Sorry("The address has to start with https://, or others could listen in.")
	}
	at = "https://" + u.Host
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, at+"/healthz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return gangway.Sorry("Nobody answers at " + u.Host + ". Check the address, and whether that Ahoy is switched on.")
	}
	defer res.Body.Close()
	if body, _ := io.ReadAll(io.LimitReader(res.Body, 100)); res.StatusCode != http.StatusOK || string(body) != "ok\n" {
		return gangway.Sorry("There is something at " + u.Host + ", but it isn’t an Ahoy.")
	}
	return b.keep(func(k *kept) { k.Where, k.Server = there, at })
}

// spare is the room on the card that a copy may not use. The server keeps more than that free, see littleRoom there.
const spare = 50_000_000

func (b *box) pack(ctx context.Context, password string) (string, error) {
	return chest.Pack(ctx, b.db, b.dir, version, password, spare)
}

// Restore starts this box over with a copy of another one. Only a box without a family takes one, so nobody at home can
// put an old or a strange family in the place of theirs.
func (b *box) Restore(ctx context.Context, password string, copied io.Reader) (err error) {
	if err := b.free(); err != nil {
		return err
	}
	if update.Trying(b.keeper) { // if it fails, what we have now comes back, and that is no family
		return gangway.Sorry("This box is trying out a new version of Ahoy. Come back in ten minutes.")
	}
	b.mu.Lock()
	busy := b.filling
	b.filling = true
	b.mu.Unlock()
	if busy {
		return gangway.Sorry("One moment, somebody is sending a copy already.")
	}
	b.log.Info("a copy of another box is on its way")
	defer func() {
		if err != nil { // or nothing else happens here any more
			b.mu.Lock()
			b.filling, b.ending, b.token = false, false, ""
			b.mu.Unlock()
		}
	}()
	room, ok := b.db.Disk()
	if !ok {
		room = 1 << 40
	}
	err = chest.Unpack(ctx, copied, password, b.dir, room-spare, b.takeOver)
	switch {
	case errors.Is(err, chest.ErrPassword):
		return gangway.Sorry("That isn’t the password of this copy. Capital and small letters matter.")
	case errors.Is(err, chest.ErrNewer):
		return gangway.Sorry("This copy comes from a newer Ahoy than the one on this box. Put the newest Ahoy on the card first.")
	case errors.Is(err, chest.ErrFull):
		return gangway.Sorry("The copy doesn’t fit on this box. It needs a bigger card.")
	case errors.Is(err, chest.ErrBroken):
		b.log.Warn("can't use the copy", "error", err)
		return gangway.Sorry("This file isn’t a whole copy from Ahoy. Its name starts with ahoy-copy.")
	case err != nil:
		return err
	}
	time.AfterFunc(time.Second/2, func() { b.end(errCopied) }) // when the page has its answer
	return nil
}

// takeOver has the last word on an unpacked copy. When it says yes, nobody can set up a family here any more: the copy
// was on its way for a while, and what somebody sets up meanwhile must not disappear.
func (b *box) takeOver(from string) error {
	var k kept
	raw, err := os.ReadFile(filepath.Join(from, "box.json"))
	if err == nil {
		err = json.Unmarshal(raw, &k)
	}
	if err == nil && (k.Where != here || k.Name == "") {
		err = errors.New("the box it comes from had no address")
	}
	if err == nil {
		_, err = ata.OpenStore(filepath.Join(from, "adapters.json"))
	}
	if err == nil {
		_, err = bridge.Held(from, "")
	}
	if err != nil {
		return errors.Join(chest.ErrBroken, err)
	}
	b.mu.Lock()
	b.ending = true
	b.mu.Unlock()
	if free, err := server.CloseSetup(b.db); err != nil {
		return err
	} else if !free {
		return gangway.Sorry("Somebody has set up a family on this box while the copy was on its way. So it stays as it is.")
	}
	return b.free()
}

func (b *box) Renew() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.lost.open() {
		return gangway.Sorry("Not now: on another screen, somebody says they have lost all their phones, and is signing in. Try again in fifteen minutes.")
	}
	if !ending(b.way.Now().Ends) {
		return gangway.Sorry("There is time. This page offers it when it’s needed.")
	}
	b.asked = asked{at: time.Now(), before: b.way.Renewed()}
	b.way.Renew()
	return nil
}

func (b *box) Lost(w http.ResponseWriter, _ *http.Request) error {
	b.mu.Lock()
	at, not := b.now, ""
	switch {
	case b.lost.open():
		not = "Somebody is doing this on another screen right now. Try again in fifteen minutes."
	case b.asking():
		not = "Somebody is signing in at Tailscale for the box right now. Finish that first, or try again in an hour."
	case at == nil || b.way.Now().Step != outside.Ready:
		not = "The box has to be on the internet for this. Try again when it is."
	}
	if not != "" {
		b.mu.Unlock()
		return gangway.Sorry(not)
	}
	b.lost = lost{ticket: store.NewSecret(), before: b.way.Renewed(), until: time.Now().Add(lostFor)}
	http.SetCookie(w, &http.Cookie{Name: lostCookie, Value: b.lost.ticket, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(lostFor.Seconds())})
	b.mu.Unlock()
	at.s.AllLost()
	b.way.Renew()
	return nil
}

func (b *box) Welcome() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.welcome = time.Now().Add(15 * time.Minute)
	return nil
}

/* ---------- a box that can't read its card ---------- */

// wrecked is the page of a box that can't do anything any more except say so.
type wrecked struct{}

func (wrecked) State(*http.Request) gangway.State {
	return gangway.State{Version: version, Phones: []gangway.Phone{}, Wrecked: true}
}
func (wrecked) Well() error                                      { return errCard }
func (wrecked) Trial() gangway.Trial                             { return gangway.Trial{} }
func (wrecked) Ring()                                            {}
func (wrecked) Look(context.Context) error                       { return errCard }
func (wrecked) Install(string, string) error                     { return errCard }
func (wrecked) Address() error                                   { return errCard }
func (wrecked) There(context.Context, string) error              { return errCard }
func (wrecked) Renew() error                                     { return errCard }
func (wrecked) Lost(http.ResponseWriter, *http.Request) error    { return errCard }
func (wrecked) Welcome() error                                   { return errCard }
func (wrecked) Restore(context.Context, string, io.Reader) error { return errCard }

// wreck shows it for a while. Without the page, a family would only see that nothing works.
func (b *box) wreck(ctx context.Context, d time.Duration) error {
	ln, err := net.Listen("tcp", b.listen)
	if err != nil {
		return err
	}
	defer ln.Close()
	ctx, stop := context.WithTimeout(ctx, d)
	defer stop()
	if us, err := home(); err == nil {
		b.mu.Lock()
		b.us = us
		b.mu.Unlock()
		if !b.loopback {
			go func() { _ = gangway.Announce(ctx, us.Addr(), func() {}) }()
		}
	}
	if err := serveHTTP(ctx, b.log, ln, gangway.HomeOnly(gangway.Handler(wrecked{}, web.App(), b.isUs))); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
