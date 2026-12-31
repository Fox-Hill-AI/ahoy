// Package twine is the string between Ahoy and phones that people made
// themselves, on any hardware that can open a WebSocket. A string needs very
// little at its other end: the phone says what a hand does, and plays what it
// gets. The messages are in protocol/line.go, and docs/make-a-phone.md explains
// them to people who build a phone.
//
// To the rest of the program such a phone is a line.Line like any other, so
// package bridge is its operator. Every phone makes its own key, and the server
// keeps only a fingerprint of it, as with all phones.
//
// Everybody on the internet can reach this. So whoever isn't part of a home yet
// gets little: a few phones for each address, and not too many altogether.
package twine

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/coder/websocket"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/line"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

const (
	helloIn    = 10 * time.Second // after that whoever has connected isn't a phone
	maxMessage = 8 << 10          // half a second of plain sound
	maxNew     = 4                // phones without a home from one address
	maxNewHome = 16               // the same from a home network, where a whole class may be building phones
	maxNewAll  = 64               // from everywhere else together
	knock      = 3                // what the hello of a new phone costs, of 60 tokens for each address. One comes back each second
)

// Config of an exchange.
type Config struct {
	// Known says whether the server knows a phone with this key.
	Known func(key string) bool
	// Good says whether a new phone may use this secret.
	Good func(secret string) bool
	// Spend takes tokens from an address. It is false when there are none left. May be nil.
	Spend func(from string, n float64) bool
	// From is who a request counts for.
	From func(*http.Request) string
	// At is the address of this Ahoy that works everywhere. Phones remember it.
	At string
	// Near is where phones in the home network reach the same without the internet, as address:port. Whoever answers
	// there has the certificate of At. May be nil.
	Near func() string
	Log  *slog.Logger // may be nil
}

// Exchange is where the strings end. It implements http.Handler for the phones
// and line.Provider for the bridge. Until it runs it turns phones away, and they
// try again.
type Exchange struct {
	cfg  Config
	back time.Duration // backIn, shorter in tests

	entering sync.WaitGroup // calls of found that are under way
	mu       sync.Mutex
	found    func(line.Line) // while it runs
	phones   map[string]*phone
	waiting  map[string]int // connections that haven't said hello, by address
}

// New prepares an exchange.
func New(cfg Config) *Exchange {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Near == nil {
		cfg.Near = func() string { return "" }
	}
	if cfg.Spend == nil {
		cfg.Spend = func(string, float64) bool { return true }
	}
	return &Exchange{cfg: cfg, back: backIn, phones: map[string]*phone{}, waiting: map[string]int{}}
}

// Run implements line.Provider.
func (x *Exchange) Run(ctx context.Context, found func(line.Line)) error {
	x.mu.Lock()
	x.found = found
	x.mu.Unlock()
	<-ctx.Done()
	x.mu.Lock()
	x.found = nil
	all := slices.Collect(maps.Values(x.phones))
	x.mu.Unlock()
	x.entering.Wait()
	for _, p := range all {
		_ = p.Close()
	}
	return ctx.Err()
}

// Tell passes on how a phone is doing, for a light on it. State is one of
// protocol.LineNew, LineReady and LineWait.
func (x *Exchange) Tell(id, state string) {
	x.mu.Lock()
	p := x.phones[id]
	x.mu.Unlock()
	if p != nil {
		p.mu.Lock()
		p.show(state)
		p.mu.Unlock()
	}
}

// ID is what the line of a phone with this secret is called. It says nothing about the secret.
func ID(secret string) string { return "made-" + hex.EncodeToString(store.Hash("line " + secret)[:8]) }

// ServeHTTP is one phone, for as long as its string holds.
func (x *Exchange) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	from := x.cfg.From(r)
	if !x.wait(from, 1) {
		http.Error(w, "Too many phones are knocking from this address.", http.StatusTooManyRequests)
		return
	}
	waits := true
	enter := func() {
		if waits {
			waits = false
			x.wait(from, -1)
		}
	}
	defer enter()
	// Accept refuses a page from another site. Some libraries for small chips say that they are a file, and no page can.
	if r.Header.Get("Origin") == "file://" {
		r.Header.Del("Origin")
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	defer c.CloseNow() //nolint:errcheck // it may be closed already
	c.SetReadLimit(maxMessage)
	hello, why := listen(r.Context(), c)
	var p *phone
	s := newString(c, hello.Sound == protocol.SoundPCM)
	if why == "" {
		p, why = x.admit(hello, from, s)
	}
	enter()
	if why != "" {
		x.cfg.Log.Debug("turned a homemade phone away", "from", from, "why", why)
		refuse(r.Context(), c, why)
		return
	}
	s.run(r.Context(), p.tooMuch, p.hear, p.mouthful)
	p.gone(s)
}

// wait counts who is at the door.
func (x *Exchange) wait(from string, n int) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	if n > 0 && x.waiting[from] >= 2*most(from) {
		return false
	}
	if x.waiting[from] += n; x.waiting[from] <= 0 {
		delete(x.waiting, from)
	}
	return true
}

func most(from string) int {
	if atHome(from) {
		return maxNewHome
	}
	return maxNew
}

func atHome(from string) bool {
	ip, err := netip.ParseAddr(from)
	return err == nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

// listen waits for the hello. It gives a sentence when there is none.
func listen(ctx context.Context, c *websocket.Conn) (m protocol.LineUp, why string) {
	ctx, done := context.WithTimeout(ctx, helloIn)
	defer done()
	kind, b, err := c.Read(ctx)
	switch {
	case err != nil:
		return m, "Say hello first."
	case kind != websocket.MessageText || json.Unmarshal(b, &m) != nil || m.Type != protocol.LineHello:
		return m, "The first message must be a hello, as text."
	case m.Sound != "" && m.Sound != protocol.SoundUlaw && m.Sound != protocol.SoundPCM:
		return m, "The sound must be ulaw or pcm."
	case m.Kind != "" && m.Kind != protocol.KindHandset && m.Kind != protocol.KindSpeaker:
		return m, "The kind must be handset or speaker."
	}
	return m, ""
}

func refuse(ctx context.Context, c *websocket.Conn, why string) {
	ctx, done := context.WithTimeout(ctx, writeIn)
	defer done()
	b, _ := json.Marshal(protocol.LineDown{Type: protocol.LineError, Say: why}) //nolint:errchkjson // plain strings
	_ = c.Write(ctx, websocket.MessageText, b)
	_ = c.Close(websocket.StatusPolicyViolation, "")
}

const tooMany = "Too many new phones are waiting. Try again in a few minutes."

// admit finds the phone that says hello, or makes room for a new one. It gives a
// sentence when that can't be.
func (x *Exchange) admit(m protocol.LineUp, from string, s *str) (*phone, string) {
	if !x.cfg.Good(m.Secret) {
		return nil, "The secret must be 32 random letters and digits. This makes one: python3 -c \"import secrets; print(secrets.token_hex(16))\""
	}
	known := x.cfg.Known(protocol.LineSecret + m.Secret) // before the lock: it reads the database
	if !known && !x.cfg.Spend(from, knock) {
		return nil, tooMany
	}
	id := ID(m.Secret)
	x.mu.Lock()
	if x.found == nil {
		x.mu.Unlock()
		return nil, "Ahoy is only just starting. Try again in a few seconds."
	}
	old := x.phones[id]
	if old != nil && old.back(m, s) {
		x.mu.Unlock()
		return old, ""
	}
	instead, room := x.room(old, from, known)
	if !room {
		x.mu.Unlock()
		return nil, tooMany
	}
	p := newPhone(x, id, m, from, known)
	x.phones[id] = p
	if instead != nil {
		delete(x.phones, instead.id) // now, or the next one takes the same place
	}
	found := x.found
	x.entering.Add(1)
	defer x.entering.Done()
	x.mu.Unlock()
	for _, o := range []*phone{old, instead} {
		if o != nil {
			_ = o.Close()
		}
	}
	level := slog.LevelInfo
	if !known {
		level = slog.LevelDebug // anybody can knock, and nobody should be able to fill the log
	}
	x.cfg.Log.Log(context.Background(), level, "a homemade phone is here", "line", id, "name", p.name, "from", from, "app", clean(m.App, 40))
	found(p.line())
	if !p.back(m, s) {
		return nil, "Another connection with this secret was quicker."
	}
	return p, ""
}

// room says whether one more phone can come from this address, and which other one has to go for it. A phone that belongs
// to somebody always has room. Of the others the oldest goes that isn't there any more, if we need its place.
func (x *Exchange) room(old *phone, from string, known bool) (instead *phone, room bool) { // hold mu
	if known {
		return nil, true
	}
	here, all := 0, 0
	var away, awayHere *phone
	older := func(p, than *phone) bool { return than == nil || p.came.Before(than.came) }
	for _, p := range x.phones {
		if p == old || p.settled() {
			continue
		}
		mine, far, gone := p.from == from, !atHome(p.from), p.away()
		if mine {
			here++
		}
		if far {
			all++
		}
		if gone && mine && older(p, awayHere) {
			awayHere = p
		}
		if gone && far && older(p, away) {
			away = p
		}
	}
	switch {
	case here >= most(from):
		return awayHere, awayHere != nil
	case all >= maxNewAll && !atHome(from):
		return away, away != nil
	}
	return nil, true
}

// forget is for a phone that has closed.
func (x *Exchange) forget(p *phone) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.phones[p.id] == p {
		delete(x.phones, p.id)
	}
}

// clean makes a name out of what somebody typed.
func clean(s string, n int) string {
	r := []rune(strings.Join(strings.FieldsFunc(s, func(c rune) bool { return unicode.IsSpace(c) || !unicode.IsPrint(c) }), " "))
	return strings.TrimSpace(string(r[:min(len(r), n)]))
}
