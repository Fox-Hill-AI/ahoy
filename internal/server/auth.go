package server

import (
	"cmp"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"slices"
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
	if _, inside := s.inside(r); key == "" || strings.HasPrefix(key, protocol.LineSecret) && !inside {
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

// ForHeader names the phone that a request from inside this program is for: Config.Inside, a space and the
// address that phone comes from. So what a stranger asks for counts for the stranger.
const ForHeader = "Ahoy-For"

// IP is who a request counts for.
func (s *Server) IP(r *http.Request) string { return s.ip(r) }

// inside says whether a request comes from inside this program, and whom it is for.
func (s *Server) inside(r *http.Request) (who string, ok bool) {
	secret, who, ok := strings.Cut(r.Header.Get(ForHeader), " ")
	return who, ok && s.cfg.Inside != "" && subtle.ConstantTimeCompare([]byte(secret), []byte(s.cfg.Inside)) == 1
}

func (s *Server) ip(r *http.Request) string {
	if who, ok := s.inside(r); ok {
		return who // it went through here once already
	}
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

// CloseSetup makes sure that nobody can become the first captain any more. free is false when somebody already is.
func CloseSetup(db *store.DB) (free bool, err error) {
	err = db.Do(func(tx *store.Tx) error {
		homes, err := tx.Homes()
		if err != nil || len(homes) > 0 {
			return err
		}
		free = true
		return tx.Unset(setupKey)
	})
	return free && err == nil, err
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
		token, err = backIn(tx, p)
		return err
	})
	return token, p, err
}

// backIn makes the token. Somebody who forgot the Helm's four digits comes this way too, so they go.
func backIn(tx *store.Tx, p store.Person) (token string, err error) {
	h, err := tx.Home(p.HomeID)
	if err != nil {
		return "", err
	}
	if h.Code != nil {
		h.Code = nil
		if err := tx.SaveHome(h); err != nil {
			return "", err
		}
	}
	token = store.NewSecret()
	return token, tx.AddInvite(store.Invite{ID: store.NewID(), HomeID: p.HomeID, PersonID: p.ID, Kind: inviteDevice, Name: p.Name, Grown: true, Expires: time.Now().Add(time.Hour)}, token)
}

// AllLost tells the captains of the home that owns this server that somebody says to be one of them without a phone.
// Whoever it is has to prove it, and could try to get a captain to do that for them.
func (s *Server) AllLost() {
	s.mu.Lock()
	defer s.mu.Unlock()
	home := s.world().Owner
	s.shout(home, "Somebody pressed “I’ve lost all my phones” on the page at ahoy.local. If that wasn’t you, don’t sign in at Tailscale now, or they get into your Helm.")
	_ = s.save("write down who lost their phones", func(tx *store.Tx) error {
		return tx.AddChange(store.Change{Home: home, Who: "The box", Say: "heard that a captain has lost all their phones", At: time.Now()})
	})
}

// OwnerLink is CaptainLink for the first captain of the home that owns this server, who has proved who they are.
func (s *Server) OwnerLink() (token string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	err = s.save("make a link for a captain", func(tx *store.Tx) error {
		id, _, err := tx.Setting(store.OwnerKey)
		if err != nil {
			return err
		}
		people, err := tx.People(string(id))
		if err != nil {
			return err
		}
		i := slices.IndexFunc(people, func(p store.Person) bool { return p.Captain })
		if i < 0 {
			return errors.New("this home has no captain")
		}
		if token, err = backIn(tx, people[i]); err != nil {
			return err
		}
		return tx.AddChange(store.Change{Home: string(id), Who: people[i].Name, Say: "signed in at Tailscale for a new phone. The Helm has no four digits any more", At: time.Now()})
	})
	s.refreshSoon()
	return token, err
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
	own                       string        // the key that it wants to have, because it has made one itself
	box                       bool          // it hangs on the box this server runs on
}

// boxHeader carries Config.Box.
const boxHeader = "Ahoy-Box"

const waitFor = 24 * time.Hour // a telephone at the box has time

func (s *Server) pairStart(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Kind, App, Key string }
	if !read(w, r, &in) || !s.gentle(w, r, 5) {
		return
	}
	if in.Kind != "bridge" {
		in.Kind = "app"
	}
	if in.Key != "" {
		secret, ok := strings.CutPrefix(in.Key, protocol.LineSecret)
		if _, inside := s.inside(r); !ok || !inside || in.Kind != "bridge" || !GoodKey(secret) {
			fail(w, http.StatusBadRequest, "key", "This phone can’t use that key.")
			return
		}
		if s.Known(in.Key) { // a captain has said yes while nobody here was listening
			reply(w, map[string]any{"key": in.Key})
			return
		}
	}
	secret := store.NewSecret()
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, p := range s.pairs {
		if time.Now().After(p.expires) {
			delete(s.pairs, id)
		}
	}
	ip, same, code := s.ip(r), 0, ""
	for id, p := range s.pairs {
		if in.Key != "" && p.own == in.Key && !p.decided() { // it asks again. Somebody may have written down the first numbers
			code = p.code
			delete(s.pairs, id)
			continue
		}
		if p.ip == ip {
			same++
		}
	}
	if len(s.pairs) >= maxPairing || same >= maxPairing/4 {
		fail(w, http.StatusTooManyRequests, "busy", "Too many phones are waiting. Try again in a few minutes.")
		return
	}
	p := &pairing{id: store.NewID(), ip: ip, kind: in.Kind, name: deviceName(cleanName(in.Name), r), app: clip(in.App, 40), secret: store.Hash(secret), own: in.Key, code: code, expires: time.Now().Add(pairFor), done: make(chan struct{})}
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

// GoodKey says whether a phone may use a secret that it has made itself. Nobody can measure chance, but what a hurried
// person types is easy to tell from 32 random letters and digits.
func GoodKey(key string) bool {
	seen := map[rune]bool{}
	for _, c := range key {
		if c <= ' ' || c > '~' {
			return false
		}
		seen[c] = true
	}
	return len(key) >= 22 && len(key) <= 128 && len(seen) >= 8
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
	if above(me, who) {
		s.oops(w, errAbove)
		return
	}
	key := cmp.Or(p.own, store.NewSecret())
	name := p.name
	if n := cleanName(in.Name); n != "" {
		name = n
	}
	if err := s.save("add a phone", func(tx *store.Tx) error {
		return cmp.Or(tx.AddDevice(store.Device{ID: store.NewID(), PersonID: who.ID, Name: name, Kind: p.kind, App: p.app}, key), note(tx, me, "added a phone for %s, “%s”", who.Name, name))
	}); err != nil {
		s.oops(w, err)
		return
	}
	s.newPhone(who, name)
	p.key = key
	close(p.done)
	s.refreshSoon()
	reply(w, map[string]bool{"ok": true})
}

// newPhone tells the captains when one more phone can use the Helm.
func (s *Server) newPhone(who store.Person, name string) {
	if who.Captain {
		s.shout(who.HomeID, "One more phone can use the Helm as "+who.Name+": “"+name+"”. If that wasn’t one of you, remove it.")
	}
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
		Always             bool   // they get through at any hour, for a grown-up
		Ask                string // the question this link answers
	}
	if !read(w, r, &in) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := store.Invite{ID: store.NewID(), HomeID: me.HomeID, PersonID: in.Person, Kind: in.Kind, Name: cleanName(in.Name), Grown: in.Kind != inviteFriend, Always: in.Always && in.Kind == inviteGuest}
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
	if in.Kind == inviteDevice && above(me, who) {
		s.oops(w, errAbove)
		return
	}
	if in.Kind != inviteDevice && !s.room(w, me.HomeID) {
		return
	}
	say := map[string]string{inviteCaptain: "made a link that lets " + i.Name + " use the Helm", inviteGuest: "made a link for " + i.Name + " to call " + who.Name, inviteFriend: "made a link for the family of " + i.Name + ", for " + who.Name}[in.Kind]
	token := store.NewSecret()
	if err := s.save("make an invite", func(tx *store.Tx) error {
		if say == "" { // a phone is written down when it arrives
			return tx.AddInvite(i, token)
		}
		return cmp.Or(tx.AddInvite(i, token), note(tx, me, "%s", say))
	}); err != nil {
		s.oops(w, err)
		return
	}
	if in.Ask != "" {
		say := me.Name + " said yes to " + i.Name + ". Now " + i.Name + "’s family gets a link."
		if in.Kind == inviteGuest {
			say = me.Name + " said yes to " + i.Name + ". Now they get a link."
		}
		fits := func(a store.Ask) bool {
			return a.PersonID == in.Person && (a.Kind == protocol.AskFriend && in.Kind == inviteFriend || a.Kind == protocol.AskGrown && in.Kind == inviteGuest)
		}
		s.settleAsk(me, in.Ask, fits, "yes", say)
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
		if i.Kind == inviteGuest { // the emblems this kid sees already
			taken := []string{p.Flag.P}
			for _, c := range wd.Crew[p.ID] {
				taken = append(taken, wd.Peer(c).Flag.P)
			}
			out["taken"] = taken
		}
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
		out["you"], out["captain"], out["children"], out["sameHome"] = me.Name, me.Captain, mine, me.HomeID == i.HomeID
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
	Start  rules.Start   `json:"start"`
	Phone  string        `json:"device"`
	// Replace says that a phone which is somebody's already may become another's.
	Replace bool `json:"replace"`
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
	if say := notHere(i, me, meErr == nil, in); say != "" {
		fail(w, http.StatusConflict, "signed-in", say)
		return
	}
	bad := errors.New("")
	family := "" // a new one on this server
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
			if err := befriend(tx, wd.People[i.PersonID], person, i.Always); err != nil {
				return err
			}
		case inviteFriend:
			child, ok := wd.People[in.Person]
			if ok && (meErr != nil || !me.Captain || child.HomeID != me.HomeID || child.Grown || child.HomeID == i.HomeID) {
				return bad
			}
			if !ok {
				name, home, name2 := cleanName(in.Name), cleanName(in.Home), cleanName(in.Child)
				if name == "" || home == "" || name2 == "" {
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
				family = home
				child = kid(parent.HomeID, name2, in.Start)
				child.Flag = flagBesides(wd, i.PersonID, parent.Flag)
				if err := tx.AddPerson(child); err != nil {
					return err
				}
				if err := befriend(tx, child, parent, true); err != nil {
					return err
				}
			} else {
				key = "" // they are signed in already
			}
			ours := wd.People[i.PersonID]
			return cmp.Or(know(tx, child, ours, ours.Name, false), s.meet(tx, ours, child, i.Name))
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
	switch i.Kind {
	case inviteDevice:
		s.newPhone(wd.People[i.PersonID], device.Name)
	case inviteCaptain:
		s.shout(i.HomeID, cmp.Or(cleanName(in.Name), i.Name)+" can use the Helm now and change everything.")
	case inviteFriend:
		for _, a := range slices.Backward(s.asksFor(i.PersonID)) { // the newest is this one
			if a.Kind == protocol.AskMet {
				for _, c := range s.world().Captains(i.HomeID) {
					s.word(c.ID, "ask", a.Name+"’s family said yes. The last yes is yours, at the Helm.")
				}
				break
			}
		}
		if family != "" && i.HomeID != wd.Owner {
			s.shout(wd.Owner, "A new family joined your Ahoy: "+family+". You see them at the Helm, under Settings.")
		}
	}
	s.refreshSoon()
	reply(w, map[string]bool{"ok": true})
}

// notHere says why a link must not be used on the phone it was opened on. Links
// get opened on the wrong phone all the time: by the captain who just made one
// for somebody else, or by the kid whose friend it is about.
func notHere(i store.Invite, me store.Person, signedIn bool, in joinIn) string {
	switch {
	case !signedIn:
		return ""
	case i.Kind != inviteFriend && in.Replace:
		return ""
	case i.Kind != inviteFriend:
		return "This phone is " + me.Name + "’s. Open the link on the other phone."
	case me.HomeID == i.HomeID:
		return "This link is for a parent of " + i.Name + ". Send it to them."
	case !me.Captain:
		return "This link is for a parent. Open it on their phone."
	case in.Person == "":
		return "Add your kid at the Helm first. Then open this link again."
	}
	return ""
}

// befriend puts two people of one home in each other's crews. With always, the
// grown-up gets through at any hour.
func befriend(tx *store.Tx, a, b store.Person, always bool) error {
	return cmp.Or(know(tx, a, b, "", always), know(tx, b, a, "", always))
}

// know puts somebody in a crew. name is what the owner's family calls them, or
// empty for the name they have.
func know(tx *store.Tx, owner, other store.Person, name string, always bool) error {
	if owner.ID == "" || other.ID == "" {
		return store.ErrNotFound
	}
	if _, err := tx.ContactOf(owner.ID, other.ID); err == nil {
		return nil
	}
	c := store.Contact{ID: store.NewID(), OwnerID: owner.ID, PersonID: other.ID, Name: name, Grown: other.Grown, In: true, Out: true, Always: always && other.Grown}
	if !other.Grown && !owner.Grown && other.HomeID != owner.HomeID {
		c.Max = owner.Rules.Longest
	}
	// Two people with one flag in the same crew: this family sees another one.
	taken, err := flagsAround(tx, owner)
	if err != nil {
		return err
	}
	if other.ChoseFlag && slices.ContainsFunc(taken, func(f protocol.Flag) bool { return f.P == other.Flag.P }) {
		c.Flag = freeFlag(taken)
	}
	return tx.AddContact(c)
}

// flagsAround are the flags somebody sees on their phone, their own included.
func flagsAround(tx *store.Tx, who store.Person) ([]protocol.Flag, error) {
	crew, err := tx.Contacts(who.ID)
	if err != nil {
		return nil, err
	}
	seen := []protocol.Flag{who.Flag}
	for _, c := range crew {
		f := c.Flag
		if f == (protocol.Flag{}) && c.PersonID != "" {
			them, err := tx.Person(c.PersonID)
			if err != nil {
				return nil, err
			}
			f = them.Flag
		}
		seen = append(seen, f)
	}
	return seen, nil
}

// addPerson adds somebody to a home and introduces them to everybody there who
// lives there: captains and children, not guests. A child joins the phone lines.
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
	if p.Grown {
		return nil
	}
	// A kid's phone rings for the home's own number, too, like those of the others.
	lines, err := tx.Lines(p.HomeID)
	for _, l := range lines {
		l.Rings = append(l.Rings, p.ID)
		err = cmp.Or(err, tx.SaveLine(l))
	}
	return err
}
