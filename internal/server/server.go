// Package server is the heart of Ahoy: it knows the families, decides every
// call, and introduces phones to each other. It never carries the sound of a
// call between two Ahoy phones and cannot record one.
package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// Config is what the server needs from outside.
type Config struct {
	DB      *store.DB
	Web     fs.FS // the web app
	Version string
	Log     *slog.Logger
	// URL is how phones reach the server, such as https://ahoy.example.com.
	URL string
	// Secure says that every request comes in over https.
	Secure bool
	// BehindProxy trusts the X-Forwarded-For and X-Forwarded-Proto headers.
	BehindProxy bool
	// Emergency lists the numbers that are emergency calls here. Default 911.
	Emergency []string
	// ICE hands out ways for two phones to find each other, with a login for
	// this phone in this call. May be nil.
	ICE func(user string) []protocol.ICEServer
	// Relay is true when ICE includes a relay.
	Relay bool
	// Push wakes a sleeping phone. May be nil.
	Push Pusher
	// Trunk connects to other calling platforms. May be nil.
	Trunk Trunk
	// Box is the secret of a box that runs this server and the family's old
	// telephones in one program. A telephone that comes with it waits in the Helm
	// of the home that owns the server, and nobody has to type its numbers.
	Box string
	// Inside is the secret of a program part that speaks for phones elsewhere, see
	// ForHeader. May be empty.
	Inside string
	// Copy packs everything this server and its box remember into one file that
	// is locked with a password, and says where it is. May be nil.
	Copy func(ctx context.Context, password string) (file string, err error)
	// Update brings newer versions of Ahoy here. Nil where somebody else has to do that.
	Update Updater
}

// Pusher sends a web push message to a browser that is not open.
type Pusher interface {
	// PublicKey is what a browser needs to subscribe.
	PublicKey() string
	// Send delivers payload. A later one with the same topic replaces one that
	// is still on its way. It returns ErrPushGone when the browser has
	// unsubscribed for good.
	Send(ctx context.Context, subscription string, payload []byte, ttl time.Duration, topic string) error
}

// ErrPushGone means a push subscription no longer exists.
var ErrPushGone = errors.New("push subscription is gone")

// Trunk rings numbers on other calling platforms.
type Trunk interface {
	// Dial calls number over a line. It returns at once with a function that
	// takes the server's messages. up takes the line's messages, as if the line
	// were a phone: Media "ringing", then Answer, then Signal and Media, or
	// HangUp with State set to why it did not work. up must not be called
	// before Dial has returned.
	Dial(line store.Line, number string, up func(protocol.Up)) (send func(protocol.Down))
	// Lines tells the trunk which lines exist now.
	Lines([]store.Line)
	// Retry makes the next Lines connect a line anew, even if nothing about it
	// has changed.
	Retry(id string)
	// State says how a line is doing: "ready", "connecting" or "error", and
	// what is wrong in plain words.
	State(id string) (state, problem string)
}

// Server is one running Ahoy server.
type Server struct {
	db        *store.DB
	log       *slog.Logger
	cfg       Config
	build     string // of the web app
	emergency map[string]bool
	trunk     Trunk
	limits    limiter

	mu      sync.Mutex // guards everything below, and the order of all decisions
	phones  map[*phone]bool
	calls   map[string]*call
	tickets map[string]ticket // by device
	pairs   map[string]*pairing
	cached  *store.World
	spent   map[string]time.Duration // friend time today, by person, while cached
	stale   *time.Timer
	helped  map[string]helped             // the last emergency call, by line
	opened  map[string]time.Time          // when a phone last used a Helm that has a code
	free    func() (bytes int64, ok bool) // on the disk
	copy    ready
	copying bool
	taking  int // copies on their way to a phone
	closed  bool
	wakes   sync.WaitGroup
}

// New prepares a server.
func New(cfg Config) *Server {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if len(cfg.Emergency) == 0 {
		cfg.Emergency = []string{"911"}
	}
	s := &Server{db: cfg.DB, log: cfg.Log, cfg: cfg, trunk: cfg.Trunk, free: cfg.DB.Room, emergency: map[string]bool{},
		phones: map[*phone]bool{}, calls: map[string]*call{}, tickets: map[string]ticket{}, pairs: map[string]*pairing{}, spent: map[string]time.Duration{}, helped: map[string]helped{}, opened: map[string]time.Time{}}
	for _, n := range cfg.Emergency {
		s.emergency[n] = true
	}
	if cfg.Web != nil {
		s.build = buildOf(cfg.Web)
	}
	return s
}

// Known says whether a phone with this key is part of a home here.
func (s *Server) Known(key string) bool {
	err := s.db.Do(func(tx *store.Tx) error { _, err := tx.DeviceByKey(key); return err })
	return err == nil
}

// Spend slows down whoever ties one string after the other. It is like gentle, but doesn't count against the app.
func (s *Server) Spend(from string, n float64) bool { return s.limits.spend("line "+from, n) }

// buildOf is short for all files of the web app. The version alone isn't enough: people who work on Ahoy have many builds
// with the same one.
func buildOf(web fs.FS) string {
	all := sha256.New()
	err := fs.WalkDir(web, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(web, name)
		fmt.Fprintf(all, "%s %d\n", name, len(b))
		all.Write(b)
		return err
	})
	if err != nil {
		return ""
	}
	return hex.EncodeToString(all.Sum(nil))[:12]
}

// SetTrunk connects the server to its lines. Call it once, before Run.
func (s *Server) SetTrunk(t Trunk) { s.trunk = t }

// Run looks after the clock: rules that change with the hour, and old data that
// must go. It returns when ctx ends, after saying goodbye to every phone.
func (s *Server) Run(ctx context.Context) {
	s.mu.Lock()
	s.syncLines()
	s.mu.Unlock()
	tidy := time.NewTicker(time.Hour)
	defer tidy.Stop()
	s.tidy()
	small := make(chan struct{}, 1) // one at a time
	shrink := func() {
		select {
		case small <- struct{}{}:
		case <-ctx.Done():
			return
		}
		if err := s.db.Shrink(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("cannot give back the room of what was deleted", "error", err)
		}
		<-small
	}
	go shrink()
	defer func() { small <- struct{}{} }() // the database may close after us
	for {
		// Just after each full minute, so a door opens when the clock says so.
		tick := time.NewTimer(time.Until(time.Now().Truncate(time.Minute).Add(time.Minute + 50*time.Millisecond)))
		select {
		case <-ctx.Done():
			tick.Stop()
			s.close()
			return
		case <-tick.C:
			s.mu.Lock()
			clear(s.spent)
			s.refresh()
			s.mu.Unlock()
		case <-tidy.C:
			tick.Stop()
			s.tidy()
			go shrink()
		}
	}
}

// bitByBit repeats f until there is nothing more to do, each time in a transaction of its own. Hold nothing: nobody's
// call should wait until all of it is done.
func (s *Server) bitByBit(what string, f func(*store.Tx) (more bool, err error)) {
	for more := true; more; {
		s.mu.Lock()
		if err := s.save(what, func(tx *store.Tx) (err error) { more, err = f(tx); return err }); err != nil {
			more = false
		}
		s.mu.Unlock()
	}
}

func (s *Server) tidy() {
	s.bitByBit("tidy up", (*store.Tx).Tidy)
	s.mu.Lock()
	defer s.mu.Unlock()
	for d, t := range s.tickets {
		if time.Now().After(t.until) {
			delete(s.tickets, d)
		}
	}
	s.refreshSoon()
}

func (s *Server) close() {
	s.mu.Lock()
	s.closed = true
	if s.stale != nil {
		s.stale.Stop()
	}
	for _, c := range s.calls {
		s.end(c, nil, protocol.WhyLost)
	}
	for p := range s.phones {
		p.kick()
	}
	if s.stale != nil {
		s.stale.Stop()
	}
	s.mu.Unlock()
	s.wakes.Wait()
}

/* ---------- the state of the world. Hold s.mu for all of these ---------- */

func (s *Server) world() *store.World {
	if s.cached == nil {
		err := s.db.Do(func(tx *store.Tx) (err error) { s.cached, err = tx.World(); return err })
		if err != nil {
			s.log.Error("cannot read the database", "error", err)
			return &store.World{} // refuses everybody until the file can be read again
		}
	}
	return s.cached
}

// save changes the database and forgets what was cached from it.
func (s *Server) save(what string, f func(*store.Tx) error) error {
	err := s.db.Do(f)
	s.cached = nil
	clear(s.spent)
	if _, ours := errors.AsType[told](err); err != nil && !ours && !errors.Is(err, store.ErrNotFound) {
		s.log.Error("cannot "+what, "error", err)
	}
	return err
}

func (s *Server) friendTime(p store.Person) time.Duration {
	if d, ok := s.spent[p.ID]; ok {
		return d
	}
	now := time.Now().In(s.world().Loc(p))
	var days map[string]time.Duration
	if err := s.db.Do(func(tx *store.Tx) (err error) { days, err = tx.FriendTime(p.ID); return err }); err != nil {
		s.log.Error("cannot add up friend time", "error", err)
		return 24 * time.Hour
	}
	s.spent[p.ID] = days[now.Format(time.DateOnly)]
	return s.spent[p.ID]
}

// refreshSoon tells every phone what has changed, a moment from now, so that a
// burst of changes becomes one message.
func (s *Server) refreshSoon() {
	if s.stale != nil || s.closed {
		return
	}
	s.stale = time.AfterFunc(30*time.Millisecond, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.refresh()
	})
}

func (s *Server) refresh() {
	if s.stale != nil {
		s.stale.Stop()
		s.stale = nil
	}
	if s.closed {
		return
	}
	s.moot()
	for p := range s.phones {
		if p.tab != "" {
			s.tell(p)
		}
	}
}

// moot drops “may I call Leo now?” once Leo can be called anyway: the hour has
// come, or a captain opened the phone some other way.
func (s *Server) moot() {
	var asks []store.Ask
	_ = s.db.Do(func(tx *store.Tx) (err error) { asks, err = tx.Wishes(protocol.AskTime); return err })
	w := s.world()
	for _, a := range asks {
		kid, ok := w.People[a.PersonID]
		if !ok || a.Name == "" {
			continue
		}
		if slices.ContainsFunc(w.Crew[kid.ID], func(c store.Contact) bool {
			return w.Peer(c).Name == a.Name && s.may(kid, c, time.Now().In(w.Loc(kid))).ok
		}) {
			s.save("drop a question", func(tx *store.Tx) error { return tx.DeleteAsk(a.ID) })
			w = s.world()
		}
	}
}

// tell sends a phone its own view, if that has changed.
func (s *Server) tell(p *phone) {
	me, ok := s.world().People[p.person]
	if !ok {
		return
	}
	view := s.phoneView(me, p.device)
	if j := toJSON(view); j != p.sentPhone {
		p.sentPhone = j
		p.send(protocol.Down{Type: protocol.PhoneIs, Phone: view})
	}
	if p.helm && me.Captain && !s.locked(p.device, me) {
		h := s.helmView(me, p.device.ID)
		if j := toJSON(h); j != p.sentHelm {
			p.sentHelm = j
			p.send(protocol.Down{Type: protocol.HelmIs, Helm: h})
		}
	}
}

func toJSON(v any) string {
	b, _ := json.Marshal(v) //nolint:errchkjson // our own plain types
	return string(b)
}

// shout tells every captain of a home something they must know now.
func (s *Server) shout(home, say string) {
	for _, c := range s.world().Captains(home) {
		s.word(c.ID, "alert", say)
	}
}

// word sends a sentence to every phone of one person.
func (s *Server) word(person, why, say string) {
	for p := range s.phones {
		if p.person == person && p.tab != "" {
			p.send(protocol.Down{Type: protocol.Bell, Say: say, Why: why})
		}
	}
	m := push{Kind: why, Title: say}
	if s.world().People[person].Captain {
		m.At = "helm"
	}
	s.pushTo(person, m, time.Hour)
}

func (s *Server) iceServers(user string) []protocol.ICEServer {
	if s.cfg.ICE == nil {
		return nil
	}
	return s.cfg.ICE(user)
}

func (s *Server) syncLines() {
	if s.trunk == nil {
		return
	}
	lines := make([]store.Line, 0, len(s.world().Lines))
	for _, l := range s.world().Lines {
		lines = append(lines, l)
	}
	s.trunk.Lines(lines)
}

// LineChanged is called by the trunk when the state of a line has changed.
func (s *Server) LineChanged() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshSoon()
}

/* ---------- waking phones that are not open ---------- */

// push is what a sleeping browser gets. Only the browser can read it.
type push struct {
	Kind  string `json:"kind"`         // "ring", "stop", "message", "bell", "alert", "ask" or "yes"
	At    string `json:"at,omitempty"` // the page to open: "helm" or "calls"
	Call  string `json:"call,omitempty"`
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	Flag  any    `json:"flag,omitempty"`
}

// wake rings a person's phones that are closed. It says whether there are any.
func (s *Server) wake(c *call, to *callee) bool {
	title := to.peer.Name + " is calling"
	if to.over != nil {
		title = to.peer.Name + " is calling " + to.over.Name
	}
	if c.help {
		title = to.peer.Name + " needs you"
	}
	ttl := ringFor
	if c.backup != nil {
		ttl = time.Until(c.started.Add(appFirst))
		if ttl <= 0 {
			return false
		}
	}
	return s.pushTo(to.person, push{Kind: "ring", Call: c.id, Title: title, Flag: to.peer.Flag}, ttl)
}

// settle tells the phones that were woken for a call how it went on. The news
// takes the place of the notification that somebody is calling.
func (s *Server) settle(c *call) {
	for _, to := range c.callees {
		if !to.woken {
			continue
		}
		to.woken = false
		title, at := "Missed call from "+to.peer.Name, "calls"
		switch {
		case to.line != nil:
			title = "Trying your phone number for " + to.peer.Name
		case c.who == to:
			title = "You answered " + to.peer.Name + " on another phone"
		case c.who != nil:
			title = c.who.seen.Name + " answered " + to.peer.Name
		case c.help:
			title, at = to.peer.Name+" asked for help", "helm"
		case to.over != nil:
			title = to.over.Name + " missed a call from " + to.peer.Name
		}
		s.pushTo(to.person, push{Kind: "stop", At: at, Call: c.id, Title: title, Flag: to.peer.Flag}, 12*time.Hour)
	}
}

func (s *Server) pushTo(person string, m push, ttl time.Duration) bool {
	if s.cfg.Push == nil || s.closed {
		return false
	}
	open := map[string]bool{}
	for p := range s.phones {
		open[p.device.ID] = true
	}
	var devices []store.Device
	if err := s.db.Do(func(tx *store.Tx) (err error) { devices, err = tx.Devices(person); return err }); err != nil {
		return false
	}
	any := false
	for _, d := range devices {
		if d.Push == "" || open[d.ID] {
			continue
		}
		any = true
		payload := []byte(toJSON(m))
		s.wakes.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			err := s.cfg.Push.Send(ctx, d.Push, payload, ttl, m.Call)
			if errors.Is(err, ErrPushGone) {
				s.mu.Lock()
				defer s.mu.Unlock()
				_ = s.save("forget a push subscription", func(tx *store.Tx) error {
					now, err := tx.Device(d.ID)
					if err != nil || now.Push != d.Push {
						return err
					}
					now.Push = ""
					return tx.SaveDevice(now)
				})
			} else if err != nil {
				s.log.Warn("could not wake a phone", "device", d.ID, "error", err)
			}
		})
	}
	return any
}

/* ---------- the web side ---------- */

// Handler serves the app and everything under /api.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	mux.Handle("/", s.files())
	cross := http.NewCrossOriginProtection() // a page on another site can't use a signed-in browser
	cross.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusForbidden, "cross-origin", "This request came from another website.")
	}))
	return secure(cross.Handler(mux))
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "microphone=(self), camera=(), geolocation=(), payment=(), usb=()")
		next.ServeHTTP(w, r)
	})
}

// files serves the web app. Every file is checked with the server on each load,
// so a new version arrives at once and an unchanged one costs nothing.
func (s *Server) files() http.Handler {
	if s.cfg.Web == nil {
		return http.NotFoundHandler()
	}
	tag := `"` + url.PathEscape(s.cfg.Version) + "-" + s.build + `"`
	files := http.FileServerFS(s.cfg.Web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Version != "" && s.cfg.Version != "dev" {
			w.Header().Set("ETag", tag)
		}
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}

func (s *Server) secureURL(r *http.Request) bool {
	return s.cfg.Secure || r.TLS != nil || (s.cfg.BehindProxy && (r.Header.Get("X-Forwarded-Proto") == "https" || strings.HasPrefix(s.cfg.URL, "https://")))
}

// nowFor describes the hour for one person's phone.
func (s *Server) nowFor(p store.Person) protocol.Now {
	now := time.Now().In(s.world().Loc(p))
	mode := p.Rules.ModeAt(now)
	n := protocol.Now{Mode: mode, Label: mode.Label(), Who: p.Rules.Who[mode], FriendMinutes: -1}
	if u := p.Rules.ModeUntil(now); !u.IsZero() {
		n.Until = &u
	}
	if p.Rules.HushUntil.After(now) {
		h := p.Rules.HushUntil.In(now.Location())
		n.Hushed, n.Friends = &h, p.Rules.HushFriends
	}
	if p.Rules.OpenUntil.After(now) {
		o := p.Rules.OpenUntil.In(now.Location())
		n.Open = &o
	}
	if p.Rules.RestUntil.After(now) {
		r := p.Rules.RestUntil.In(now.Location())
		n.Rest = &r
	}
	if m := p.Rules.MinutesOn(now); m > 0 {
		n.OfMinutes = m
		n.FriendMinutes = max(0, m-int(s.friendTime(p)/time.Minute))
	}
	return n
}
