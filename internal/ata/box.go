// Package ata turns an old home phone on a ready-made SIP phone adapter into a few simple events.
//
// The adapter (an "analog telephone adapter", ATA) makes everything the old phone needs: the power on the wire, the
// voltage that moves the bell, and the reading of tone and rotary dials. This package is the small SIP server the
// adapter talks to. The adapter calls it the moment somebody lifts the handset, so our own dial tone and prompts are
// the first thing a child hears. Nothing in here knows Ahoy's rules.
package ata

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
	"github.com/icholy/digest"

	"github.com/Fox-Hill-AI/ahoy/line"
)

const (
	realm = "ahoy"
	allow = "INVITE, ACK, BYE, CANCEL, OPTIONS, INFO, UPDATE"
)

// Config says where the adapters are.
type Config struct {
	// Listen is our address on the adapter's cable, for example 10.77.0.1:5060.
	Listen netip.AddrPort
	// Store keeps the adapters and their passwords.
	Store *Store
	// MediaLow and MediaHigh bound the UDP ports for sound. The default is 16384 to 16483.
	MediaLow, MediaHigh uint16
	// Settings is the web address where adapters get their settings, for example "http://192.168.1.20/". If it is there, new
	// adapters on our network are told about it when they ask around.
	Settings string
	// Welcome tells whether an adapter that we don't know yet may become ours, by its 12 small hex digits. Without it only
	// the very first one may: somebody may have another adapter at home for another phone service.
	Welcome func(mac string) bool
	// Check is how often a silent adapter is asked for a sign of life. The default is 10 seconds.
	Check time.Duration
	Log   *slog.Logger
}

// Box is the SIP server for all adapters.
type Box struct {
	cfg     Config
	log     *slog.Logger
	ip      netip.Addr
	conn    *net.UDPConn
	ctx     context.Context
	stop    context.CancelFunc
	ua      *sipgo.UserAgent
	server  *sipgo.Server
	client  *sipgo.Client
	dialogs *sipgo.DialogUA
	secret  [32]byte
	wg      sync.WaitGroup

	mu    sync.Mutex
	lines map[string]*phone // by SIP user name
	found func(line.Line)
	late  map[string]*sipgo.DialogClientSession // rings we gave up, by Call-ID
	told  map[string]news                       // what we told new adapters, by Call-ID

	closing bool
	broken  chan error     // why the box can't go on
	hail    netip.AddrPort // where new adapters ask around
	silence time.Duration  // how long a call may be without sound before we ask about it
}

// New makes a line.Provider for the adapters at cfg.Listen.
func New(cfg Config) *Box {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.MediaLow == 0 {
		cfg.MediaLow, cfg.MediaHigh = 16384, 16482
	}
	if cfg.Check == 0 {
		cfg.Check = 10 * time.Second
	}
	return &Box{cfg: cfg, log: cfg.Log, ip: cfg.Listen.Addr(), lines: map[string]*phone{},
		late: map[string]*sipgo.DialogClientSession{}, told: map[string]news{}, broken: make(chan error, 1), silence: 20 * time.Second, hail: hailAddr}
}

// ErrMoved says that this computer has another address in the home network now. A new Box has to start there.
var ErrMoved = errors.New("the router has given this computer another address")

// Run serves the adapters until ctx ends. It calls found for every line whose adapter reports. If it ends with an error
// before that, such as ErrMoved, the phones are dead until somebody starts it again.
func (b *Box) Run(ctx context.Context, found func(line.Line)) error {
	if b.cfg.Store == nil {
		return errors.New("ata: no store")
	}
	b.found = found
	if err := b.open(); err != nil {
		return err
	}
	defer b.close()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-b.broken:
		return err
	}
}

func (b *Box) fail(err error) {
	select {
	case b.broken <- err:
	default:
	}
}

func (b *Box) open() error {
	conn, err := listenUDP(b.cfg.Listen)
	if err != nil {
		return err
	}
	rand.Read(b.secret[:])
	b.ctx, b.stop = context.WithCancel(context.Background())
	b.conn = conn
	at := conn.LocalAddr().(*net.UDPAddr)
	quiet := slog.New(slog.DiscardHandler)
	fail := func(err error) error { b.stop(); conn.Close(); return err }
	if b.ua, err = sipgo.NewUA(sipgo.WithUserAgent("Ahoy"), sipgo.WithUserAgentHostname(b.ip.String()),
		sipgo.WithUserAgentTransportLayerOptions(sip.WithTransportLayerLogger(quiet)),
		sipgo.WithUserAgentTransactionLayerOptions(sip.WithTransactionLayerLogger(quiet),
			sip.WithTransactionLayerUnhandledResponseHandler(b.onLate))); err != nil {
		return fail(err)
	}
	if b.server, err = sipgo.NewServer(b.ua, sipgo.WithServerLogger(quiet)); err != nil {
		return fail(err)
	}
	if b.client, err = sipgo.NewClient(b.ua, sipgo.WithClientHostname(b.ip.String()), sipgo.WithClientPort(at.Port),
		sipgo.WithClientConnectionAddr(at.String()), sipgo.WithClientLogger(quiet)); err != nil {
		return fail(err)
	}
	b.dialogs = &sipgo.DialogUA{Client: b.client, RewriteContact: true, ContactHDR: sip.ContactHeader{
		Address: sip.Uri{Scheme: "sip", User: "ahoy", Host: b.ip.String(), Port: at.Port}}}
	ok := func(req *sip.Request, tx sip.ServerTransaction) { b.reply(req, tx, 200, "OK") }
	b.server.OnRegister(whole(b.onRegister))
	b.server.OnInvite(whole(b.onInvite))
	b.server.OnAck(whole(b.onAck))
	b.server.OnBye(whole(b.onBye))
	b.server.OnInfo(whole(b.onInfo))
	b.server.OnUpdate(whole(b.onUpdate))
	b.server.OnOptions(whole(ok))
	b.server.OnNotify(whole(ok))
	b.server.OnCancel(whole(func(req *sip.Request, tx sip.ServerTransaction) { // the library handles those that fit a call
		b.reply(req, tx, sip.StatusCallTransactionDoesNotExists, "Call/Transaction Does Not Exist")
	}))
	b.server.OnNoRoute(whole(func(req *sip.Request, tx sip.ServerTransaction) {
		b.reply(req, tx, sip.StatusMethodNotAllowed, "Method Not Allowed", sip.NewHeader("Allow", allow))
	}))
	b.wg.Go(func() {
		err := b.server.ServeUDP(conn)
		if b.ctx.Err() == nil {
			b.fail(fmt.Errorf("the phones can't reach this computer any more: %w", cmp.Or(err, errors.New("the network has gone"))))
		}
	})
	b.wg.Go(b.watch)
	if b.cfg.Settings != "" { // we are on the home network
		b.wg.Go(func() { b.hearHails(b.ctx) })
		b.wg.Go(func() { b.stay(15*time.Second, net.InterfaceAddrs) })
	}
	return nil
}

// whole drops requests without the headers that every request has to have. The library lets them through, and reading a
// header that isn't there would end the program.
func whole(f sipgo.RequestHandler) sipgo.RequestHandler {
	return func(req *sip.Request, tx sip.ServerTransaction) {
		if complete(req) {
			f(req, tx)
		}
	}
}

func complete(req *sip.Request) bool {
	return req.Via() != nil && req.From() != nil && req.To() != nil && req.CallID() != nil && req.CSeq() != nil
}

func (b *Box) close() {
	b.mu.Lock()
	b.closing = true
	b.mu.Unlock()
	var wg sync.WaitGroup
	for _, l := range b.all() {
		wg.Go(func() { l.Close() })
	}
	wg.Wait()
	b.stop()
	b.server.Close()
	b.ua.Close()
	b.conn.Close()
	done := make(chan struct{})
	go func() { b.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second): // a request to an adapter that is gone runs out by itself
	}
}

// expectLate remembers a ring that we gave up before the adapter had the last word.
func (b *Box) expectLate(d *sipgo.DialogClientSession) {
	id := string(*d.InviteRequest.CallID())
	b.mu.Lock()
	defer b.mu.Unlock()
	b.late[id] = d
	time.AfterFunc(time.Minute, func() { b.mu.Lock(); delete(b.late, id); b.mu.Unlock() })
}

// onLate gets the answers that nobody waits for any more. If the handset went up while we stopped the ring, the
// adapter waits for a word from us, and the phone would be dead and busy until then. So the call is confirmed and
// ended: the hand hears that it is over, and the next lift works.
func (b *Box) onLate(res *sip.Response) {
	if res.CSeq() != nil && res.CSeq().MethodName == sip.NOTIFY {
		b.hailed(res)
		return
	}
	id := res.CallID()
	if id == nil || !res.IsSuccess() || res.CSeq() == nil || res.CSeq().MethodName != sip.INVITE {
		return
	}
	b.mu.Lock()
	d := b.late[string(*id)]
	delete(b.late, string(*id))
	b.mu.Unlock()
	if d == nil {
		return
	}
	b.wg.Go(func() {
		ctx, stop := context.WithTimeout(b.ctx, 4*time.Second)
		defer stop()
		d.InviteResponse = res
		var err error
		if d.ID, err = sip.DialogIDFromResponse(res); err == nil {
			if err = d.Ack(ctx); err == nil {
				err = d.Bye(ctx)
			}
		}
		b.log.Info("the handset went up just as the ringing ended", "err", err)
	})
}

func (b *Box) forget(l *phone) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.lines[l.user] == l {
		delete(b.lines, l.user)
	}
}

func (b *Box) all() []*phone {
	b.mu.Lock()
	defer b.mu.Unlock()
	ls := make([]*phone, 0, len(b.lines))
	for _, l := range b.lines {
		ls = append(ls, l)
	}
	return ls
}

// Online tells whether the adapter with these 12 small hex digits is there right now.
func (b *Box) Online(mac string) bool { return b.Where(mac).IsValid() }

// Where gives the address from which the adapter with these 12 small hex digits reports, or no valid one if it isn't there
// right now. Only an adapter that knows its password can report.
func (b *Box) Where(mac string) (at netip.Addr) {
	for _, l := range b.all() {
		l.mu.Lock()
		if l.ready && strings.HasPrefix(l.user, mac+"-") {
			at = l.from.Addr().Unmap()
		}
		l.mu.Unlock()
	}
	return at
}

// stay ends the box when this computer has moved to another address: the adapters would look for us there. While it has
// none at all, the network is only out, and we wait.
func (b *Box) stay(every time.Duration, addrs func() ([]net.Addr, error)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for moved := 0; moved < 3; {
		select {
		case <-b.ctx.Done():
			return
		case <-t.C:
		}
		as, err := addrs()
		if err != nil {
			continue
		}
		here, elsewhere := false, false
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok {
				ip, _ := netip.AddrFromSlice(n.IP)
				here = here || ip.Unmap() == b.ip
				elsewhere = elsewhere || ip.Unmap().Is4() && ip.Unmap().IsPrivate()
			}
		}
		if moved++; here || !elsewhere {
			moved = 0
		}
	}
	b.fail(ErrMoved)
}

func (b *Box) watch() {
	t := time.NewTicker(b.cfg.Check)
	defer t.Stop()
	for {
		select {
		case <-b.ctx.Done():
			return
		case <-t.C:
			for _, l := range b.all() {
				b.wg.Go(func() { l.check(b.ctx) })
			}
		}
	}
}

func (b *Box) reply(req *sip.Request, tx sip.ServerTransaction, code int, why string, hs ...sip.Header) {
	res := sip.NewResponseFromRequest(req, code, why, nil)
	for _, h := range hs {
		res.AppendHeader(h)
	}
	if err := tx.Respond(res); err != nil {
		b.log.Debug("reply failed", "err", err)
	}
}

// nonce is a time stamp only we can sign, so nothing has to be remembered for strangers.
func (b *Box) nonce(at time.Time) string {
	var t [8]byte
	binary.BigEndian.PutUint64(t[:], uint64(at.Unix()))
	m := hmac.New(sha256.New, b.secret[:])
	m.Write(t[:])
	return base64.RawURLEncoding.EncodeToString(append(t[:], m.Sum(nil)[:16]...))
}

func (b *Box) fresh(nonce string) (ours, fresh bool) {
	raw, err := base64.RawURLEncoding.DecodeString(nonce)
	if err != nil || len(raw) != 24 {
		return false, false
	}
	at := time.Unix(int64(binary.BigEndian.Uint64(raw[:8])), 0)
	ours = subtle.ConstantTimeCompare([]byte(b.nonce(at)), []byte(nonce)) == 1
	return ours, ours && time.Since(at) < 5*time.Minute
}

// login checks who sends a request. Without a good answer it asks for the password and returns nil.
func (b *Box) login(req *sip.Request, tx sip.ServerTransaction) *Port {
	stale := false
	if h := req.GetHeader("Authorization"); h != nil {
		c, err := digest.ParseCredentials(h.Value())
		if err == nil && c.Realm == realm {
			ours, fresh := b.fresh(c.Nonce)
			p := b.cfg.Store.port(c.Username)
			if ours && p != nil {
				want, err := digest.Digest(&digest.Challenge{Realm: realm, Nonce: c.Nonce, Algorithm: c.Algorithm, QOP: qops(c.QOP)},
					digest.Options{Method: req.Method.String(), URI: c.URI, Count: c.Nc, Cnonce: c.Cnonce, Username: p.User, Password: p.Password})
				if err == nil && subtle.ConstantTimeCompare([]byte(want.Response), []byte(c.Response)) == 1 {
					if fresh {
						return p
					}
					stale = true
				}
			}
			if !stale && fresh {
				b.log.Warn("wrong name or password from an adapter", "user", c.Username, "from", req.Source())
				b.reply(req, tx, sip.StatusForbidden, "Forbidden")
				return nil
			}
		}
	}
	ch := digest.Challenge{Realm: realm, Nonce: b.nonce(time.Now()), Algorithm: "MD5", QOP: []string{"auth"}, Stale: stale}
	b.reply(req, tx, sip.StatusUnauthorized, "Unauthorized", sip.NewHeader("WWW-Authenticate", ch.String()))
	return nil
}

func qops(q string) []string {
	if q == "" {
		return nil
	}
	return []string{q}
}

func (b *Box) onRegister(req *sip.Request, tx sip.ServerTransaction) {
	p := b.login(req, tx)
	if p == nil {
		return
	}
	exp := 60
	if h := req.GetHeader("Expires"); h != nil {
		if n, err := strconv.Atoi(strings.TrimSpace(h.Value())); err == nil {
			exp = n
		}
	}
	ct := req.Contact()
	if ct != nil {
		if v, ok := ct.Params.Get("expires"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				exp = n
			}
		}
	}
	if exp <= 0 { // the adapter signs off, for example before it restarts
		b.reply(req, tx, 200, "OK")
		b.mu.Lock()
		l := b.lines[p.User]
		b.mu.Unlock()
		if l != nil {
			l.setReady(false)
		}
		return
	}
	if ct == nil {
		b.reply(req, tx, 200, "OK")
		return
	}
	exp = max(30, min(exp, 3600))
	c := &sip.ContactHeader{Address: ct.Address, Params: sip.NewParams()}
	c.Params.Add("expires", strconv.Itoa(exp))
	b.reply(req, tx, 200, "OK", c, sip.NewHeader("Expires", strconv.Itoa(exp)))
	b.report(req, p, exp)
}

// report notes where an adapter is. The first time, its line is new.
func (b *Box) report(req *sip.Request, p *Port, exp int) *phone {
	src, err := netip.ParseAddrPort(req.Source())
	ct := req.Contact()
	if err != nil || ct == nil {
		return nil
	}
	l, isNew := b.line(p)
	if l == nil {
		return nil
	}
	l.mu.Lock()
	// The adapter's own name for itself, at the address it really has.
	l.contact = *ct.Address.Clone()
	l.contact.Host, l.contact.Port = src.Addr().Unmap().String(), int(src.Port())
	l.from = src
	if t := time.Now().Add(time.Duration(exp+15) * time.Second); t.After(l.expires) || !req.IsInvite() {
		l.expires = t
	}
	l.mu.Unlock()
	if isNew {
		b.log.Info("phone line found", "line", l.id, "at", src)
		b.found(l)
	}
	l.setReady(true)
	return l
}

func (b *Box) line(p *Port) (*phone, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if l := b.lines[p.User]; l != nil {
		return l, false
	}
	if b.closing {
		return nil, false
	}
	l := newPhone(b, p)
	b.lines[p.User] = l
	return l, true
}

func (b *Box) onInvite(req *sip.Request, tx sip.ServerTransaction) {
	if t, ok := req.To().Params.Get("tag"); ok && t != "" {
		b.reinvite(req, tx)
		return
	}
	p := b.login(req, tx)
	if p == nil {
		return
	}
	// After a restart this can be the first we hear from the adapter, which counts as its report.
	l := b.report(req, p, 90)
	if l == nil {
		b.reply(req, tx, sip.StatusBadRequest, "Bad Request")
		return
	}
	l.lifted(req, tx)
}

// find looks up the call a request belongs to, and checks that it comes from that adapter.
func (b *Box) find(req *sip.Request) (*phone, *call) {
	id := req.CallID()
	if id == nil {
		return nil, nil
	}
	tag, _ := req.From().Params.Get("tag")
	for _, l := range b.all() {
		l.mu.Lock()
		k, from := l.call, l.from
		l.mu.Unlock()
		if k != nil && k.id == string(*id) && k.peer == tag && sameHost(req.Source(), from.Addr()) {
			return l, k
		}
	}
	return nil, nil
}

// reinvite answers a change to a running call: a new address, hold, or only a sign of life.
func (b *Box) reinvite(req *sip.Request, tx sip.ServerTransaction) {
	l, k := b.find(req)
	if k == nil {
		b.reply(req, tx, sip.StatusCallTransactionDoesNotExists, "Call/Transaction Does Not Exist")
		return
	}
	if len(req.Body()) == 0 {
		if req.IsInvite() { // it asks for our offer
			l.mu.Lock()
			k.sdp++
			body := makeSDP(k.media.local(), 101, k.sdp)
			l.mu.Unlock()
			res := sip.NewSDPResponseFromRequest(req, body)
			res.AppendHeader(&b.dialogs.ContactHDR)
			tx.Respond(res)
			return
		}
		b.reply(req, tx, 200, "OK", &b.dialogs.ContactHDR)
		return
	}
	m, err := parseSDP(req.Body())
	if err != nil {
		b.reply(req, tx, sip.StatusNotAcceptableHere, "Not Acceptable Here")
		return
	}
	k.media.aim(m)
	l.mu.Lock()
	k.sdp++
	body := makeSDP(k.media.local(), m.event, k.sdp)
	l.mu.Unlock()
	res := sip.NewSDPResponseFromRequest(req, body)
	res.AppendHeader(&b.dialogs.ContactHDR)
	tx.Respond(res)
}

func (b *Box) onUpdate(req *sip.Request, tx sip.ServerTransaction) { b.reinvite(req, tx) }

func (b *Box) onAck(req *sip.Request, tx sip.ServerTransaction) {
	if _, k := b.find(req); k != nil && k.server != nil {
		k.server.ReadAck(req, tx)
	}
}

func (b *Box) onBye(req *sip.Request, tx sip.ServerTransaction) {
	l, k := b.find(req)
	if k == nil {
		b.reply(req, tx, sip.StatusCallTransactionDoesNotExists, "Call/Transaction Does Not Exist")
		return
	}
	var err error
	if k.server != nil {
		err = k.server.ReadBye(req, tx)
	} else {
		err = k.client.ReadBye(req, tx)
	}
	if err != nil {
		b.reply(req, tx, 200, "OK") // whatever is odd about it, the handset is down
	}
	l.finish(k)
}

// onInfo reads digits and hook taps from adapters that send them as messages.
func (b *Box) onInfo(req *sip.Request, tx sip.ServerTransaction) {
	l, k := b.find(req)
	if k == nil {
		b.reply(req, tx, sip.StatusCallTransactionDoesNotExists, "Call/Transaction Does Not Exist")
		return
	}
	b.reply(req, tx, 200, "OK")
	t := ""
	if h := req.ContentType(); h != nil {
		t = strings.ToLower(h.Value())
	}
	body := strings.TrimSpace(string(req.Body()))
	k.media.mu.Lock()
	inBand := k.media.to.event != 0
	k.media.mu.Unlock()
	switch {
	case strings.Contains(t, "hook-flash") || strings.Contains(t, "hookflash"):
		l.emit(line.Event{Kind: line.Flash})
	case strings.HasPrefix(t, "application/dtmf"):
		sig := body
		for _, s := range strings.Split(body, "\n") {
			if n, v, ok := strings.Cut(s, "="); ok && strings.EqualFold(strings.TrimSpace(n), "signal") {
				sig = strings.TrimSpace(v)
				break
			}
		}
		if n, err := strconv.Atoi(sig); err == nil && n >= 10 && n <= 16 {
			sig = map[int]string{10: "*", 11: "#", 16: "!"}[n]
		}
		switch {
		case sig == "!" || strings.EqualFold(sig, "flash"):
			l.emit(line.Event{Kind: line.Flash})
		case len(sig) == 1 && strings.Contains("0123456789*#", sig) && !inBand:
			l.emit(line.Event{Kind: line.Digit, Digit: sig[0]})
		}
	}
}
