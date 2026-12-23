package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/ata"
	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
	"github.com/Fox-Hill-AI/ahoy/internal/chest"
	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/outside"
	"github.com/Fox-Hill-AI/ahoy/internal/server"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
)

// What the page that sets up the box shows and does. Everybody on the home network can open it, kids too, so it never
// gives away anything about the family, and nothing on it weakens what a grown-up has decided.

// lost is a captain who has no phone left. They show who they are by signing in at Tailscale again, with the account
// the box belongs to. A kid can't do that.
type lost struct {
	ticket string // which browser this is about
	before int    // Way.Renewed when it began
	until  time.Time
	link   string
}

const lostCookie = "ahoy-lost"

func (b *box) State(r *http.Request) gangway.State {
	way := b.way.Now()
	_, home := b.owner()
	var copied *time.Time
	if home {
		if err := b.db.Do(func(tx *store.Tx) (err error) { copied, err = server.Copied(tx); return err }); err != nil {
			b.log.Error("can't tell when somebody saved a copy", "error", err)
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	s := gangway.State{Version: version, Here: b.numbers(), Phones: []gangway.Phone{}, Install: b.install, Left: b.left, Where: b.kept.Where, Server: b.kept.Server,
		Step: string(way.Step), URL: way.URL, Name: way.Name, Why: way.Why, Down: way.Down, Since: int(time.Since(b.since).Seconds()), Home: home, Copied: copied}
	if !way.Ends.IsZero() {
		s.Ends = &way.Ends
	}
	if s.Name == "" {
		s.Name = b.kept.Name
	}
	if b.front.other != nil {
		s.Board, s.Broke = true, b.front.other.Why()
	}
	if b.bridge != nil {
		for _, t := range b.bridge.Telephones() {
			s.Phones = append(s.Phones, gangway.Phone{Name: labelOf(t.ID), State: stateOf(t), Ours: t.Ours})
		}
	}
	if !b.without.IsZero() {
		s.Waited = int(time.Since(b.without).Seconds())
		s.Moved = b.cable == "" && b.kept.Home != "" && b.kept.Home != b.us.Addr().String()
	}
	for _, f := range b.found {
		if !f.Ours || s.Waited > 0 {
			s.Adapters = append(s.Adapters, labelOf(f.MAC))
		}
	}
	if way.Step == outside.Ready && !home {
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
	if c, err := r.Cookie(lostCookie); err == nil && b.lost.ticket != "" && time.Now().Before(b.lost.until) && subtle.ConstantTimeCompare([]byte(c.Value), []byte(b.lost.ticket)) == 1 {
		s.Lost = "sign-in"
		if b.lost.link == "" && b.way.Renewed() > b.lost.before {
			b.lost.link = b.captainAgain()
		}
		if b.lost.link != "" {
			s.Lost, s.Link = "done", b.lost.link
		}
	} else if home {
		s.URL = "" // a page to sign in is only for who asked for it, unless the box itself needs it
		if way.Step == outside.SignIn || way.Step == outside.TurnOn || way.Step == outside.Approve || !way.Ends.IsZero() && time.Until(way.Ends) < soonEnds {
			s.URL = way.URL
		}
	}
	return s
}

const soonEnds = 45 * 24 * time.Hour

// captainAgain makes a link that signs in the first captain of the home that owns the box. Hold b.mu.
func (b *box) captainAgain() string {
	link := ""
	err := b.db.Do(func(tx *store.Tx) error {
		id, _, err := tx.Setting(store.OwnerKey)
		if err != nil {
			return err
		}
		people, err := tx.People(string(id))
		if err != nil {
			return err
		}
		for _, p := range people {
			if p.Captain {
				token := store.NewSecret()
				link = "https://" + b.kept.Name + "/#join=" + token
				return tx.AddInvite(store.Invite{ID: store.NewID(), HomeID: p.HomeID, PersonID: p.ID, Kind: "device", Name: p.Name, Grown: true, Expires: time.Now().Add(time.Hour)}, token)
			}
		}
		return errors.New("this home has no captain")
	})
	if err != nil {
		b.log.Error("can't make a link for a captain", "error", err)
		return ""
	}
	b.log.Warn("a captain has shown who they are with the box's Tailscale account, and got a new sign-in link")
	return link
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
	case b.busy:
		return gangway.Sorry("One moment, the last try is still going.")
	case i < 0 || b.settings == nil:
		return gangway.Sorry("That adapter isn’t there any more. Look again.")
	case strings.TrimSpace(password) == "":
		return gangway.Sorry("Type the password from the label.")
	}
	f, s := b.found[i], b.settings
	b.busy, b.install, b.left = true, "busy", 0
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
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
	}()
	return nil
}

func (b *box) Address() error {
	if _, ok := b.owner(); ok {
		return nil // it has one
	}
	return b.keep(func(k *kept) { k.Where, k.Server = here, "" })
}

// There makes this box only the place where the telephones plug in: the family is on another Ahoy already.
func (b *box) There(ctx context.Context, at string) error {
	if _, ok := b.owner(); ok {
		return gangway.Sorry("This box already has a family of its own.")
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

// spare is the room on the card that a copy may not use.
const spare = 100_000_000

func (b *box) pack(ctx context.Context, password string) (string, error) {
	return chest.Pack(ctx, b.db, b.dir, version, password)
}

// Restore starts this box over with a copy of another one. Only a box without a family takes one, so nobody at home can
// put an old or a strange family in the place of theirs.
func (b *box) Restore(ctx context.Context, password string, copied io.Reader) error {
	if _, ok := b.owner(); ok {
		return gangway.Sorry("This box already has a family of its own.")
	}
	b.mu.Lock()
	busy := b.filling
	b.filling = true
	b.mu.Unlock()
	if busy {
		return gangway.Sorry("One moment, somebody is sending a copy already.")
	}
	defer func() { b.mu.Lock(); b.filling = false; b.mu.Unlock() }()
	room, ok := b.db.Room()
	if !ok {
		room = 1 << 40
	}
	err := chest.Unpack(ctx, copied, password, b.dir, room-spare)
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

func (b *box) Renew() error {
	if s := b.way.Now(); s.Ends.IsZero() || time.Until(s.Ends) > soonEnds {
		return gangway.Sorry("There is time. This page offers it when it’s needed.")
	}
	b.way.Renew()
	return nil
}

func (b *box) Lost(w http.ResponseWriter, _ *http.Request) error {
	if s := b.way.Now(); s.Step != outside.Ready {
		return gangway.Sorry("The box has to be on the internet for this. Try again when it is.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.lost.ticket != "" && b.lost.link == "" && time.Now().Before(b.lost.until) {
		return gangway.Sorry("Somebody is doing this on another screen right now. Try again in fifteen minutes.")
	}
	b.lost = lost{ticket: store.NewSecret(), before: b.way.Renewed(), until: time.Now().Add(15 * time.Minute)}
	http.SetCookie(w, &http.Cookie{Name: lostCookie, Value: b.lost.ticket, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 900})
	b.way.Renew()
	return nil
}

func (b *box) Welcome() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.welcome = time.Now().Add(15 * time.Minute)
	return nil
}
