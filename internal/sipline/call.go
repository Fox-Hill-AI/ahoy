package sipline

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/emiago/sipgo/sip"
	"github.com/pion/rtp"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/sipua"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/internal/voices"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// call stands between one call on the other phone system and one Ahoy call. It
// passes the sound on as it comes, and answers for the far telephone.
//
// Everything it is told goes through the inbox and is dealt with in order by one
// goroutine, because the server speaks while it holds its lock.
type call struct {
	t      *Trunk
	log    *slog.Logger
	inbox  inbox
	up     func(protocol.Up)
	ctx    context.Context
	cancel context.CancelFunc
	user   string // for the relay

	// Only the goroutine of the call uses these.
	sip      *sipua.Call
	over     <-chan struct{}
	leg      *media.Leg
	answered bool // the caller on the other phone system was told that somebody picked up
	why      string

	sound   *sipua.Media // set before the first sound can arrive
	live    atomic.Pointer[media.Leg]
	playing atomic.Bool
}

// What the call hears about besides protocol.Down.
type (
	progress struct{ code int }
	dialed   struct {
		call *sipua.Call
		err  error
	}
	path struct { // the way to the Ahoy phone
		round int
		state string
	}
	pickedUp struct {
		round int
		err   error
	}
)

func (t *Trunk) newCall(log *slog.Logger) *call {
	c := &call{t: t, log: log, inbox: inbox{bell: make(chan struct{}, 1)}, user: "line-" + rand.Text()[:10]}
	c.ctx, c.cancel = context.WithCancel(t.ctx)
	return c
}

func (c *call) send(m protocol.Down) { c.inbox.put(m) }

// Dial calls a number over a line. See server.Trunk.
func (t *Trunk) Dial(set store.Line, number string, up func(protocol.Up)) func(protocol.Down) {
	c := t.newCall(t.cfg.Log.With("line", set.Name))
	c.up = up
	t.mu.Lock()
	l := t.lines[set.ID]
	t.mu.Unlock()
	if len(number) >= 7 { // short ones are extensions, or 911
		number = set.Prefix + number
	}
	t.calls.Go(func() {
		ep, acct := l.connection()
		if ep == nil {
			c.up(protocol.Up{Type: protocol.HangUp, State: protocol.WhyNoLine, LineReply: protocol.LineReply{Problem: "offline"}})
			c.end()
			return
		}
		t.calls.Go(func() {
			sc, err := ep.Dial(c.ctx, acct, number, sipua.DialOptions{CallerID: set.CallerID, OnMedia: c.hook, OnProgress: func(code int, _ bool) {
				if code == 180 || code == 183 {
					c.inbox.put(progress{code})
				}
			}})
			if !c.inbox.put(dialed{sc, err}) && sc != nil {
				sc.Hangup() // they picked up in the moment we gave up
			}
		})
		c.run()
	})
	return c.send
}

func (l *line) connection() (*sipua.Endpoint, *sipua.Account) {
	if l == nil {
		return nil, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ep, l.acct
}

// incoming is a call from the other phone system.
func (l *line) incoming(sc *sipua.Call) {
	if l.transport == "tls" && !sc.Secure() {
		l.log.Warn("refused a call: this line is set to be encrypted, but the phone system wants to send the sound in the open")
		sc.Reject(488, "Encryption Required")
		return
	}
	c := l.t.newCall(l.log)
	c.sip, c.over = sc, sc.Done()
	c.hook(sc.Media)
	number, name := caller(sc.Invite)
	up, err := l.t.cfg.Server.FromLine(l.id, number, name, c.send)
	if err != nil {
		c.why = protocol.WhyNoAnswer
		if strings.Contains(err.Error(), protocol.WhyBusy) {
			c.why = protocol.WhyBusy
		}
		c.end()
		return
	}
	c.up = up
	_ = sc.Ring()
	l.t.calls.Go(c.run)
}

// hook connects the sound of the other phone system to the Ahoy phone.
func (c *call) hook(m *sipua.Media) {
	c.sound = m
	m.OnRTP(func(p *rtp.Packet) {
		if leg := c.live.Load(); leg != nil {
			if p.PayloadType == sipua.PCMA {
				p = media.FromA(p)
			}
			_ = leg.Out.Pass(p)
		}
	})
}

// voice sends what the Ahoy phone says to the other phone system.
func (c *call) voice(p *rtp.Packet) {
	if c.playing.Load() {
		return
	}
	if c.sound.Codec() == sipua.PCMA {
		p = media.ToA(p)
	}
	_ = c.sound.Forward(p)
}

// play lets an ordinary telephone hear the fun sounds, too.
func (c *call) play(name string) {
	b := voices.Fun(name)
	if len(b) == 0 || !c.playing.CompareAndSwap(false, true) {
		return
	}
	c.t.calls.Go(func() {
		defer c.playing.Store(false)
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		for ; len(b) >= media.Frame; b = b[media.Frame:] {
			p := &rtp.Packet{Payload: b[:media.Frame]}
			if c.sound.Codec() == sipua.PCMA {
				p = media.ToA(p)
			}
			_ = c.sound.WritePayload(p.Payload)
			select {
			case <-c.ctx.Done():
				return
			case <-tick.C:
			}
		}
	})
}

func (c *call) run() {
	defer c.end()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.over:
			c.up(protocol.Up{Type: protocol.HangUp})
			return
		case <-c.inbox.bell:
			for _, m := range c.inbox.take() {
				if !c.on(m) {
					return
				}
			}
		}
	}
}

// on deals with one message. It returns false when the call is over.
func (c *call) on(m any) bool {
	switch m := m.(type) {
	case protocol.Down:
		switch m.Type {
		case protocol.Join:
			c.join(m)
		case protocol.Signal:
			if c.leg != nil {
				if err := c.leg.Signal(m.Signal); err != nil {
					c.log.Debug("a phone sent something odd", "error", err)
				}
			}
		case protocol.Sound:
			c.play(m.Sound)
		case protocol.Stop:
			c.why = m.Why
			return false
		}
	case progress:
		c.up(protocol.Up{Type: protocol.Media, State: "ringing", LineReply: protocol.LineReply{Code: m.code}})
	case dialed:
		if m.err != nil {
			reply := lineReply(m.err)
			c.log.Debug("the call didn't go through", "code", reply.Code, "problem", reply.Problem)
			c.up(protocol.Up{Type: protocol.HangUp, State: whyFrom(m.err), LineReply: reply})
			return false
		}
		c.sip, c.over, c.answered = m.call, m.call.Done(), true
		c.up(protocol.Up{Type: protocol.Answer})
	case path:
		if c.leg == nil || m.round != c.leg.Round() {
			return true
		}
		if m.state == "connected" && !c.answered {
			// Pick up only now that the sound works, so that the first hello isn't
			// lost and nobody pays for a call without sound.
			c.answered = true
			sc := c.sip
			c.t.calls.Go(func() { c.inbox.put(pickedUp{m.round, sc.Answer()}) })
			return true
		}
		c.up(protocol.Up{Type: protocol.Media, State: m.state, Round: m.round})
	case pickedUp:
		if m.err != nil {
			c.log.Debug("could not answer the caller", "error", m.err)
			c.up(protocol.Up{Type: protocol.HangUp, State: protocol.WhyLost})
			return false
		}
		c.up(protocol.Up{Type: protocol.Media, State: "connected", Round: m.round})
	}
	return true
}

// join looks for the way to the Ahoy phone, again when the old one broke.
func (c *call) join(m protocol.Down) {
	if c.leg != nil {
		c.leg.Close()
		c.leg = nil
	}
	if c.t.cfg.ICE != nil {
		m.ICE = c.t.cfg.ICE(c.user) // the ones for phones elsewhere don't work from here
	}
	leg, err := c.t.cfg.Media.Join(m, media.Hooks{
		Signal: func(s protocol.SignalData) { c.up(protocol.Up{Type: protocol.Signal, Signal: &s}) },
		Sound:  c.voice,
		State:  func(s string) { c.inbox.put(path{m.Round, s}) },
	})
	if err != nil {
		c.log.Warn("no sound", "error", err)
		c.up(protocol.Up{Type: protocol.Media, State: "failed", Round: m.Round})
		return
	}
	c.leg = leg
	c.live.Store(leg)
}

func (c *call) end() {
	c.cancel()
	for _, m := range c.inbox.close() {
		if d, ok := m.(dialed); ok && d.call != nil {
			c.sip, c.answered = d.call, true
		}
	}
	c.live.Store(nil)
	if c.leg != nil {
		c.leg.Close()
	}
	switch {
	case c.sip == nil:
	case c.answered:
		c.sip.Hangup()
	case c.why == protocol.WhyBusy || c.why == protocol.WhyDeclined:
		c.sip.Reject(486, "Busy Here")
	default:
		// Never 603: it would also stop the grown-ups' phones when a phone system
		// rings them together with Ahoy.
		c.sip.Reject(480, "Temporarily Unavailable")
	}
}

// The provider can put a phone number or an account name in the reason.
// Only relay its status number. Local errors get a fixed category instead.
func lineReply(err error) protocol.LineReply {
	var e *sipua.CallError
	switch {
	case errors.Is(err, sipua.ErrBadCredentials):
		return protocol.LineReply{Problem: "auth"}
	case errors.Is(err, context.DeadlineExceeded):
		return protocol.LineReply{Problem: "timeout"}
	case errors.As(err, &e):
		switch {
		case !e.Local && e.Code >= 300 && e.Code <= 699:
			return protocol.LineReply{Code: e.Code}
		case e.Local && e.Code == 408:
			return protocol.LineReply{Problem: "timeout"}
		case e.Local && e.Code == 488:
			return protocol.LineReply{Problem: "audio"}
		}
	}
	return protocol.LineReply{Problem: "connection"}
}

// whyFrom turns the answer of a phone system into one of our reasons.
func whyFrom(err error) string {
	var e *sipua.CallError
	if !errors.As(err, &e) {
		return protocol.WhyNoLine
	}
	switch e.Code {
	case 486, 600:
		return protocol.WhyBusy
	case 603, 607, 608:
		return protocol.WhyDeclined
	case 480, 487:
		return protocol.WhyNoAnswer
	case 404, 410, 484, 485, 604:
		return protocol.WhyNumber
	case 408:
		if !e.Local {
			return protocol.WhyNoAnswer
		}
	}
	return protocol.WhyNoLine
}

/* ---------- who is calling ---------- */

var userPart = regexp.MustCompile(`(?i)\b(?:sips?|tel):([^@;>\s]+)`)

// caller finds the number and name of whoever calls. The number a phone company
// vouches for counts more than the one the caller wrote down.
func caller(r *sip.Request) (number, name string) {
	from := r.From()
	number, name = from.Address.User, strings.Trim(from.DisplayName, `" `)
	if strings.EqualFold(number, "anonymous") {
		return "", "No number"
	}
	for _, h := range r.GetHeaders("P-Asserted-Identity") {
		if m := userPart.FindStringSubmatch(h.Value()); m != nil {
			if u, err := url.PathUnescape(m[1]); err == nil && strings.ContainsAny(u, "0123456789") {
				number = u
				break
			}
		}
	}
	for _, h := range []string{"From", "P-Asserted-Identity", "X-Twilio-VerStat"} {
		for _, v := range r.GetHeaders(h) {
			if strings.Contains(v.Value(), "TN-Validation-Failed") {
				return "", "Somebody with a false number"
			}
		}
	}
	return number, name
}

/* ---------- inbox ---------- */

// inbox takes messages from anybody without ever making them wait.
type inbox struct {
	bell   chan struct{} // has something when there may be messages
	mu     sync.Mutex
	list   []any
	closed bool
}

func (b *inbox) put(m any) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return false
	}
	b.list = append(b.list, m)
	select {
	case b.bell <- struct{}{}:
	default:
	}
	return true
}

func (b *inbox) take() []any {
	b.mu.Lock()
	defer b.mu.Unlock()
	l := b.list
	b.list = nil
	return l
}

// close refuses further messages and gives back those nobody has read.
func (b *inbox) close() []any {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	return b.list
}
