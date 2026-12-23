package server

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/rules"
)

// There are no passwords in Ahoy. Every phone holds a long random key. A new
// phone gets one in one of three ways: from the setup link the server prints,
// from an invite link, or by showing a code that a captain types in the Helm.

const (
	cookieAge  = 400 * 24 * time.Hour // the longest browsers allow; renewed on every visit
	pairFor    = 10 * time.Minute
	maxPairing = 40
	setupKey   = "setup"
)

func cookieName(secure bool) string {
	if secure {
		return "__Host-ahoy"
	}
	return "ahoy"
}

func (s *Server) setKey(w http.ResponseWriter, r *http.Request, key string) {
	secure := s.secureURL(r)
	c := &http.Cookie{Name: cookieName(secure), Value: key, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode, MaxAge: int(cookieAge / time.Second)}
	if key == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func (s *Server) keyOf(r *http.Request) string {
	if k, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return k
	}
	if c, err := r.Cookie(cookieName(s.secureURL(r))); err == nil {
		return c.Value
	}
	return ""
}

var errSignedOut = errors.New("signed out")

// who finds the phone behind a request.
func (s *Server) who(r *http.Request) (store.Device, store.Person, error) {
	key := s.keyOf(r)
	if key == "" {
		return store.Device{}, store.Person{}, errSignedOut
	}
	var d store.Device
	var p store.Person
	err := s.db.Do(func(tx *store.Tx) (err error) {
		if d, err = tx.DeviceByKey(key); err != nil {
			return err
		}
		p, err = tx.Person(d.PersonID)
		return err
	})
	if errors.Is(err, store.ErrNotFound) {
		s.limits.spend(s.ip(r), 5)
		err = errSignedOut
	}
	return d, p, err
}

func (s *Server) ip(r *http.Request) string {
	if s.cfg.BehindProxy {
		// The proxy adds the address it saw at the end; anything before it may be made up.
		hops := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if ip := net.ParseIP(strings.TrimSpace(hops[len(hops)-1])); ip != nil {
			return bucket(ip)
		}
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); ip != nil {
		return bucket(ip)
	}
	return host
}

// bucket counts a whole IPv6 network as one visitor.
func bucket(ip net.IP) string {
	if ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String()
	}
	return ip.String()
}

// limiter slows down anybody who tries things: 60 tokens, one back each second.
type limiter struct {
	mu   sync.Mutex
	left map[string]*allowance
}

type allowance struct {
	n  float64
	at time.Time
}

func (l *limiter) spend(who string, n float64) bool {
	const most = 60
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.left == nil {
		l.left = map[string]*allowance{}
	}
	if len(l.left) > 5000 { // forget everybody who has all their tokens back
		for k, a := range l.left {
			if now.Sub(a.at) > most*time.Second {
				delete(l.left, k)
			}
		}
		if len(l.left) > 50_000 {
			clear(l.left)
		}
	}
	a := l.left[who]
	if a == nil {
		a = &allowance{most, now}
		l.left[who] = a
	}
	a.n = min(most, a.n+now.Sub(a.at).Seconds())
	a.at = now
	if a.n < n {
		return false
	}
	a.n -= n
	return true
}

/* ---------- the first captain ---------- */

// SetupToken makes a fresh token for the first captain, or returns "" when the
// server already has a home. An older token stops working.
func SetupToken(db *store.DB) (token string, err error) {
	err = db.Do(func(tx *store.Tx) error {
		homes, err := tx.Homes()
		if err != nil || len(homes) > 0 {
			return err
		}
		token = store.NewSecret()
		return tx.Set(setupKey, store.Hash(token))
	})
	return token, err
}

// CaptainLink makes a sign-in link token for a captain who lost every phone. It
// works once, for an hour. Only somebody at the server itself can do this.
func CaptainLink(db *store.DB, name string) (token string, p store.Person, err error) {
	err = db.Do(func(tx *store.Tx) error {
		homes, err := tx.Homes()
		if err != nil {
			return err
		}
		var names []string
		for _, h := range homes {
			people, err := tx.People(h.ID)
			if err != nil {
				return err
			}
			for _, q := range people {
				if q.Captain {
					names = append(names, fmt.Sprintf("%s (%s)", q.Name, h.Name))
					if strings.EqualFold(q.Name, name) || name == "" {
						p = q
					}
				}
			}
		}
		if p.ID == "" || (name == "" && len(names) > 1) {
			return fmt.Errorf("say which captain: %s", strings.Join(names, ", "))
		}
		token = store.NewSecret()
		return tx.AddInvite(store.Invite{ID: store.NewID(), HomeID: p.HomeID, PersonID: p.ID, Kind: "device", Name: p.Name, Grown: true, Expires: time.Now().Add(time.Hour)}, token)
	})
	return token, p, err
}

type setupIn struct {
	Token string        `json:"token"`
	Home  string        `json:"home"`
	TZ    string        `json:"tz"`
	Name  string        `json:"name"`
	Flag  protocol.Flag `json:"flag"`
	Phone string        `json:"device"`
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var in setupIn
	if !read(w, r, &in) || !s.gentle(w, r, 10) {
		return
	}
	name, home := cleanName(in.Name), cleanName(in.Home)
	if name == "" || home == "" {
		fail(w, http.StatusBadRequest, "name", "Please fill in both names.")
		return
	}
	if _, err := time.LoadLocation(in.TZ); err != nil || in.TZ == "" || in.TZ == "Local" {
		in.TZ = "UTC"
	}
	key := store.NewSecret()
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.save("set up", func(tx *store.Tx) error {
		want, ok, err := tx.Setting(setupKey)
		if err != nil {
			return err
		}
		if !ok || subtle.ConstantTimeCompare(want, store.Hash(in.Token)) != 1 {
			return errSignedOut
		}
		if err := tx.Unset(setupKey); err != nil {
			return err
		}
		p, err := s.newHome(tx, home, in.TZ, name, in.Flag, cleanName(in.Phone), r, key)
		if err != nil {
			return err
		}
		return tx.Set(store.OwnerKey, []byte(p.HomeID))
	})
	if err != nil {
		if errors.Is(err, errSignedOut) {
			fail(w, http.StatusForbidden, "setup", "This setup link has been used or replaced. Look at the server for the newest one.")
			return
		}
		s.oops(w, err)
		return
	}
	s.setKey(w, r, key)
	reply(w, map[string]bool{"ok": true})
}

func (s *Server) newHome(tx *store.Tx, home, tz, name string, flag protocol.Flag, device string, r *http.Request, key string) (store.Person, error) {
	h := store.Home{ID: store.NewID(), Name: home, TZ: tz, KeepLog: 30, KeepMessages: 30}
	if err := tx.AddHome(h); err != nil {
		return store.Person{}, err
	}
	p := store.Person{ID: store.NewID(), HomeID: h.ID, Name: name, Flag: cleanFlag(flag), ChoseFlag: true, Grown: true, Captain: true, Rules: rules.AlwaysOpen(), TakesMessages: true}
	if err := tx.AddPerson(p); err != nil {
		return p, err
	}
	return p, tx.AddDevice(store.Device{ID: store.NewID(), PersonID: p.ID, Name: deviceName(device, r), Kind: "app"}, key)
}

func deviceName(given string, r *http.Request) string {
	if given != "" {
		return given
	}
	ua := r.UserAgent()
	for _, k := range []string{"iPhone", "iPad", "Android", "Windows", "Macintosh", "CrOS", "Linux"} {
		if strings.Contains(ua, k) {
			return map[string]string{"Macintosh": "Mac", "CrOS": "Chromebook", "Android": "Android phone", "Windows": "Windows computer", "Linux": "Linux computer"}[k] + map[string]string{"iPhone": "iPhone", "iPad": "iPad"}[k]
		}
	}
	return "New phone"
}

/* ---------- pairing with a code ---------- */

// pairing is a new phone that waits for a captain. It lives in memory only.
type pairing struct {
	id, code, kind, name, app string
	ip                        string
	secret                    []byte // hash of what the new phone uses to pick up its key
	expires                   time.Time
	done                      chan struct{} // closed when a captain has said yes or no
	key                       string        // the new phone's key, picked up once
	box                       bool          // it hangs on the box this server runs on
}

// boxHeader carries Config.Box.
const boxHeader = "Ahoy-Box"

const waitFor = 24 * time.Hour // a telephone at the box has time

func (s *Server) pairStart(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Kind, App string }
	if !read(w, r, &in) || !s.gentle(w, r, 5) {
		return
	}
	if in.Kind != "bridge" {
		in.Kind = "app"
	}
	secret := store.NewSecret()
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, p := range s.pairs {
		if time.Now().After(p.expires) {
			delete(s.pairs, id)
		}
	}
	ip, same := s.ip(r), 0
	for _, p := range s.pairs {
		if p.ip == ip {
			same++
		}
	}
	if len(s.pairs) >= maxPairing || same >= maxPairing/4 {
		fail(w, http.StatusTooManyRequests, "busy", "Too many phones are waiting. Try again in a few minutes.")
		return
	}
	p := &pairing{id: store.NewID(), ip: ip, kind: in.Kind, name: deviceName(cleanName(in.Name), r), app: clip(in.App, 40), secret: store.Hash(secret), expires: time.Now().Add(pairFor), done: make(chan struct{})}
	if h := r.Header.Get(boxHeader); h != "" && s.cfg.Box != "" && subtle.ConstantTimeCompare([]byte(h), []byte(s.cfg.Box)) == 1 {
		p.box, p.expires = true, time.Now().Add(waitFor)
	}
	for p.code == "" || s.byCode(p.code) != nil {
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
		if err != nil {
			s.oops(w, err)
			return
		}
		p.code = fmt.Sprintf("%06d", n)
	}
	s.pairs[p.id] = p
	if p.box {
		s.refreshSoon()
	}
	reply(w, map[string]any{"id": p.id, "code": p.code, "secret": secret, "expires": p.expires})
}

func (p *pairing) decided() bool {
	select {
	case <-p.done:
		return true
	default:
		return time.Now().After(p.expires)
	}
}

// mayAdd says whether a captain may see this new phone. A telephone at the box
// is only for the home that owns the box. Hold s.mu.
func (s *Server) mayAdd(me store.Person, p *pairing) bool {
	return p != nil && (!p.box || s.world().Owner == me.HomeID)
}

func (s *Server) byCode(code string) *pairing {
	for _, p := range s.pairs {
		if p.code == code && time.Now().Before(p.expires) {
			return p
		}
	}
	return nil
}

// pairWait answers when a captain has decided, or after a while with "waiting".
func (s *Server) pairWait(w http.ResponseWriter, r *http.Request) {
	var in struct{ Secret string }
	if !read(w, r, &in) || !s.gentle(w, r, 1) {
		return
	}
	s.mu.Lock()
	p := s.pairs[r.PathValue("id")]
	s.mu.Unlock()
	if p == nil || subtle.ConstantTimeCompare(p.secret, store.Hash(in.Secret)) != 1 || time.Now().After(p.expires) {
		fail(w, http.StatusGone, "expired", "This code has run out. Ask for a new one.")
		return
	}
	select {
	case <-p.done:
	case <-time.After(25 * time.Second):
		reply(w, map[string]string{"state": "waiting"})
		return
	case <-r.Context().Done():
		return
	}
	s.mu.Lock()
	key := p.key
	p.key = ""
	delete(s.pairs, p.id)
	s.mu.Unlock()
	if key == "" {
		fail(w, http.StatusForbidden, "declined", "A grown-up said no to this phone.")
		return
	}
	if p.kind == "bridge" { // a box keeps its own key; a browser gets a cookie no script can read
		reply(w, map[string]string{"state": "paired", "key": key})
		return
	}
	s.setKey(w, r, key)
	reply(w, map[string]string{"state": "paired"})
}

// pairLook shows a captain what stands behind a code before they say yes.
func (s *Server) pairLook(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct{ Code string }
	if !read(w, r, &in) || !s.patient(w, me, 4) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.byCode(onlyDigits(in.Code))
	if !s.mayAdd(me, p) {
		fail(w, http.StatusNotFound, "code", "No phone is showing that code. Check the numbers, or ask the phone for a new code.")
		return
	}
	reply(w, map[string]any{"name": p.name, "kind": p.kind, "app": p.app, "expires": p.expires})
}

func (s *Server) pairDecide(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct {
		Code, Person, Name string
		No                 bool
	}
	// Codes are short, and other families have captains on this server too: nobody
	// may try them out one after the other.
	if !read(w, r, &in) || !s.patient(w, me, 4) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.byCode(onlyDigits(in.Code))
	if !s.mayAdd(me, p) {
		fail(w, http.StatusNotFound, "code", "That code has run out. Ask the phone for a new one.")
		return
	}
	if p.decided() {
		fail(w, http.StatusConflict, "code", "That phone has been added already.")
		return
	}
	if in.No {
		close(p.done)
		s.refreshSoon()
		reply(w, map[string]bool{"ok": true})
		return
	}
	who, ok := s.world().People[in.Person]
	if !ok || who.HomeID != me.HomeID {
		fail(w, http.StatusNotFound, "person", "Choose whose phone this is.")
		return
	}
	key := store.NewSecret()
	name := p.name
	if n := cleanName(in.Name); n != "" {
		name = n
	}
	if err := s.save("add a phone", func(tx *store.Tx) error {
		return tx.AddDevice(store.Device{ID: store.NewID(), PersonID: who.ID, Name: name, Kind: p.kind, App: p.app}, key)
	}); err != nil {
		s.oops(w, err)
		return
	}
	p.key = key
	close(p.done)
	s.refreshSoon()
	reply(w, map[string]bool{"ok": true})
}

/* ---------- invites ---------- */

// What an invite can do.
const (
	inviteDevice  = "device"  // sign one more phone in for somebody in the home
	inviteCaptain = "captain" // another grown-up who may steer this home
	inviteGuest   = "guest"   // a grown-up friend or relative, for one child's crew
	inviteFriend  = "friend"  // another family's child, for one child's crew
)

func (s *Server) inviteNew(w http.ResponseWriter, r *http.Request, _ store.Device, me store.Person) {
	var in struct {
		Kind, Person, Name string
		Ask                string // the question this link answers
	}
	if !read(w, r, &in) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := store.Invite{ID: store.NewID(), HomeID: me.HomeID, PersonID: in.Person, Kind: in.Kind, Name: cleanName(in.Name), Grown: in.Kind != inviteFriend}
	who, ok := s.world().People[in.Person]
	mine := ok && who.HomeID == me.HomeID
	switch in.Kind {
	case inviteDevice:
		i.Name, i.Expires = who.Name, time.Now().Add(time.Hour)
	case inviteCaptain:
		i.PersonID, mine, i.Expires = "", true, time.Now().Add(3*24*time.Hour)
	case inviteGuest, inviteFriend:
		i.Expires = time.Now().Add(7 * 24 * time.Hour)
	default:
		mine = false
	}
	if !mine || (i.Name == "" && in.Kind != inviteDevice) {
		fail(w, http.StatusBadRequest, "invite", "Say who the link is for.")
		return
	}
	if in.Kind != inviteDevice && !s.room(w, me.HomeID) {
		return
	}
	token := store.NewSecret()
	if err := s.save("make an invite", func(tx *store.Tx) error { return tx.AddInvite(i, token) }); err != nil {
		s.oops(w, err)
		return
	}
	if in.Ask != "" && in.Kind == inviteFriend {
		s.settleAsk(me, in.Ask, func(a store.Ask) bool { return a.Kind == askFriend && a.PersonID == in.Person }, "yes", me.Name+" said yes to "+i.Name+". Now "+i.Name+"’s family gets a link.")
	}
	s.refreshSoon()
	// The token goes behind the #, which browsers never send to a server, so it
	// stays out of every log on the way.
	reply(w, map[string]any{"id": i.ID, "path": "/#join=" + token, "expires": i.Expires})
}

func (s *Server) inviteLook(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if !read(w, r, &in) || !s.gentle(w, r, 3) {
		return
	}
	i, err := s.invite(in.Token)
	if err != nil {
		s.badInvite(w, r, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	wd := s.world()
	out := map[string]any{"kind": i.Kind, "name": i.Name, "home": wd.Homes[i.HomeID].Name}
	if p, ok := wd.People[i.PersonID]; ok {
		out["for"] = map[string]any{"name": p.Name, "flag": p.Flag}
	}
	// Somebody who already has a home here can use that one for a friend.
	if _, me, err := s.who(r); err == nil {
		mine := []map[string]string{}
		if me.Captain && i.Kind == inviteFriend && me.HomeID != i.HomeID {
			for _, p := range wd.People {
				if p.HomeID == me.HomeID && !p.Grown {
					mine = append(mine, map[string]string{"id": p.ID, "name": p.Name})
				}
			}
		}
		out["you"], out["children"], out["sameHome"] = me.Name, mine, me.HomeID == i.HomeID
	}
	reply(w, out)
}

func (s *Server) invite(token string) (i store.Invite, err error) {
	err = s.db.Do(func(tx *store.Tx) (err error) { i, err = tx.InviteByToken(token); return err })
	return i, err
}

func (s *Server) badInvite(w http.ResponseWriter, r *http.Request, err error) {
	if !errors.Is(err, store.ErrNotFound) {
		s.oops(w, err)
		return
	}
	s.limits.spend(s.ip(r), 5)
	fail(w, http.StatusGone, "invite", "This link has been used or has run out. Ask for a new one.")
}

type joinIn struct {
	Token  string        `json:"token"`
	Name   string        `json:"name"`   // the grown-up's own name, for a new account
	Flag   protocol.Flag `json:"flag"`   //
	Home   string        `json:"home"`   // the family's name, when a new home is made
	TZ     string        `json:"tz"`     //
	Child  string        `json:"child"`  // the friend's name, when a new home is made
	Person string        `json:"person"` // or a child who is already here
	Phone  string        `json:"device"`
}

func (s *Server) inviteUse(w http.ResponseWriter, r *http.Request) {
	var in joinIn
	if !read(w, r, &in) || !s.gentle(w, r, 5) {
		return
	}
	i, err := s.invite(in.Token)
	if err != nil {
		s.badInvite(w, r, err)
		return
	}
	_, me, meErr := s.who(r)
	key := store.NewSecret()
	device := store.Device{ID: store.NewID(), Name: deviceName(cleanName(in.Phone), r), Kind: "app"}
	s.mu.Lock()
	defer s.mu.Unlock()
	wd := s.world()
	bad := errors.New("")
	err = s.save("use an invite", func(tx *store.Tx) error {
		if err := tx.DeleteInvite(i.ID); err != nil { // first, so that a link works once
			return err
		}
		person := store.Person{ID: store.NewID(), HomeID: i.HomeID, Name: cleanName(in.Name), Flag: cleanFlag(in.Flag), ChoseFlag: true, Grown: true, Rules: rules.AlwaysOpen(), TakesMessages: true}
		if person.Name == "" {
			person.Name = i.Name
		}
		switch i.Kind {
		case inviteDevice:
			device.PersonID = i.PersonID
			return tx.AddDevice(device, key)
		case inviteCaptain:
			person.Captain = true
			if err := s.addPerson(tx, wd, person); err != nil {
				return err
			}
		case inviteGuest:
			if err := tx.AddPerson(person); err != nil {
				return err
			}
			if err := befriend(tx, wd.People[i.PersonID], person, true); err != nil {
				return err
			}
		case inviteFriend:
			child, ok := wd.People[in.Person]
			if ok && (meErr != nil || !me.Captain || child.HomeID != me.HomeID || child.Grown || child.HomeID == i.HomeID) {
				return bad
			}
			if !ok {
				name, home, kid := cleanName(in.Name), cleanName(in.Home), cleanName(in.Child)
				if name == "" || home == "" || kid == "" {
					return bad
				}
				if len(wd.Homes) >= maxHomes {
					return told{http.StatusConflict, "full", "This server has no room for another family."}
				}
				if _, err := time.LoadLocation(in.TZ); err != nil || in.TZ == "" || in.TZ == "Local" {
					in.TZ = wd.Homes[i.HomeID].TZ
				}
				parent, err := s.newHome(tx, home, in.TZ, name, in.Flag, cleanName(in.Phone), r, key)
				if err != nil {
					return err
				}
				child = store.Person{ID: store.NewID(), HomeID: parent.HomeID, Name: kid, Flag: flagBesides(wd, i.PersonID, parent.Flag), Rules: rules.Default(), TakesMessages: true, AlsoRing: true}
				if err := tx.AddPerson(child); err != nil {
					return err
				}
				if err := befriend(tx, child, parent, true); err != nil {
					return err
				}
			} else {
				key = "" // they are signed in already
			}
			// Each family keeps the name it said yes to. If the other family renames
			// its kid to "Dad", nobody here is fooled.
			return introduce(tx, wd.People[i.PersonID], child, i.Name)
		}
		device.PersonID = person.ID
		return tx.AddDevice(device, key)
	})
	switch {
	case errors.Is(err, bad):
		fail(w, http.StatusBadRequest, "name", "Please fill in every name.")
		return
	case errors.As(err, new(told)):
		s.oops(w, err)
		return
	case err != nil:
		s.badInvite(w, r, err)
		return
	}
	if key != "" {
		s.setKey(w, r, key)
	}
	s.refreshSoon()
	reply(w, map[string]bool{"ok": true})
}

// befriend puts two people of one home in each other's crews.
func befriend(tx *store.Tx, a, b store.Person, always bool) error {
	return connect(tx, a, b, "", "", always)
}

// introduce puts two friends from two families in each other's crews. name is
// what a's family calls b.
func introduce(tx *store.Tx, a, b store.Person, name string) error {
	if name == "" {
		name = b.Name
	}
	return connect(tx, a, b, name, a.Name, false)
}

func connect(tx *store.Tx, a, b store.Person, nameOfB, nameOfA string, always bool) error {
	one := func(owner, other store.Person, name string) error {
		if owner.ID == "" || other.ID == "" {
			return store.ErrNotFound
		}
		if _, err := tx.ContactOf(owner.ID, other.ID); err == nil {
			return nil
		}
		c := store.Contact{ID: store.NewID(), OwnerID: owner.ID, PersonID: other.ID, Name: name, Grown: other.Grown, In: true, Out: true, Always: always && other.Grown}
		if !other.Grown && !owner.Grown {
			c.Max = 30
		}
		return tx.AddContact(c)
	}
	if err := one(a, b, nameOfB); err != nil {
		return err
	}
	return one(b, a, nameOfA)
}

// addPerson adds somebody to a home and introduces them to everybody there who
// lives there: captains and children, not guests.
func (s *Server) addPerson(tx *store.Tx, w *store.World, p store.Person) error {
	if err := tx.AddPerson(p); err != nil {
		return err
	}
	others, err := tx.People(p.HomeID)
	if err != nil {
		return err
	}
	for _, o := range others {
		if o.ID != p.ID && (o.Captain || !o.Grown) {
			if err := befriend(tx, p, o, true); err != nil {
				return err
			}
		}
	}
	return nil
}
