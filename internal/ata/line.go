package ata

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"

	"github.com/Fox-Hill-AI/ahoy/line"
)

// phone is one socket on an adapter. It is a line.Line.
type phone struct {
	box  *Box
	id   string
	user string

	events chan line.Event
	audio  chan []byte
	news   chan struct{}
	gone   chan struct{} // closed by Close

	eventMu sync.Mutex
	waiting []line.Event

	mu      sync.Mutex
	closed  bool
	contact sip.Uri
	from    netip.AddrPort
	expires time.Time
	ready   bool
	misses  int
	heard   time.Time // the last sign of life
	call    *call
	ring    *ring
	left    *call // is over for us, but the adapter may not know yet
}

// call is one lifted handset, from lift to hang.
type call struct {
	id     string // Call-ID
	peer   string // the adapter's tag
	media  *stream
	server *sipgo.DialogServerSession // the adapter called us
	client *sipgo.DialogClientSession // we rang
	sdp    int
	asked  time.Time // when we last asked whether the adapter still has this call
}

// bye says goodbye to the adapter. Without an error, the adapter has confirmed it.
func (k *call) bye(ctx context.Context) error {
	if k.server == nil {
		return k.client.Bye(ctx)
	}
	for k.server.LoadState() == 0 { // our answer to its call isn't out yet, and the library falls over without it
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
	return k.server.Bye(ctx)
}

// ask finds out whether the adapter still has this call.
func (k *call) ask(ctx context.Context) (code int) {
	var res *sip.Response
	var err error
	if k.server != nil {
		res, err = k.server.Do(ctx, sip.NewRequest(sip.UPDATE, k.server.InviteRequest.Contact().Address))
	} else {
		to := k.client.InviteRequest.Recipient
		if c := k.client.InviteResponse.Contact(); c != nil {
			to = c.Address
		}
		res, err = k.client.Do(ctx, sip.NewRequest(sip.UPDATE, to))
	}
	if err != nil || res == nil {
		return 0
	}
	return res.StatusCode
}

// ring is one attempt to ring the bell.
type ring struct {
	cancel  context.CancelCauseFunc
	stopped bool         // nobody wants it any more
	rang    bool         // the adapter said that the bell rings
	next    *line.Caller // rings after this one, which is still being stopped
}

func newPhone(b *Box, p *Port) *phone {
	l := &phone{box: b, id: p.ID, user: p.User, events: make(chan line.Event), audio: make(chan []byte, 10),
		news: make(chan struct{}, 1), gone: make(chan struct{})}
	b.wg.Go(l.pump)
	return l
}

// pump hands over the events in order, however long the reader takes, so nothing in here ever has to wait for it.
func (l *phone) pump() {
	defer close(l.events)
	for {
		l.eventMu.Lock()
		var e line.Event
		some := len(l.waiting) > 0
		if some {
			e = l.waiting[0]
			l.waiting = l.waiting[1:]
		}
		l.eventMu.Unlock()
		if !some {
			select {
			case <-l.news:
			case <-l.gone:
				return
			}
			continue
		}
		select {
		case l.events <- e:
		case <-l.gone:
			return
		}
	}
}

func (l *phone) emit(e line.Event) {
	l.eventMu.Lock()
	l.waiting = append(l.waiting, e)
	l.eventMu.Unlock()
	select {
	case l.news <- struct{}{}:
	default:
	}
}

// hear passes on one frame from the handset. If nobody takes them in time, the oldest goes.
func (l *phone) hear(b []byte) {
	for {
		select {
		case l.audio <- b:
			return
		default:
		}
		select {
		case <-l.audio:
		default:
		}
	}
}

func (l *phone) ID() string                { return l.id }
func (l *phone) Events() <-chan line.Event { return l.events }
func (l *phone) Audio() <-chan []byte      { return l.audio }
func (l *phone) Play(mulaw []byte)         { l.with(func(s *stream) { s.play(mulaw) }) }
func (l *phone) Talk(frame []byte)         { l.with(func(s *stream) { s.talk(frame) }) }
func (l *phone) Flush()                    { l.with(func(s *stream) { s.flush() }) }

func (l *phone) Queued() (d time.Duration) {
	l.with(func(s *stream) { d = s.queued() })
	return d
}

// Close hangs up and forgets the line. It is found again when the adapter reports the next time.
func (l *phone) Close() error {
	l.mu.Lock()
	was := l.closed
	l.closed = true
	l.mu.Unlock()
	if was {
		return nil
	}
	l.StopRing()
	ctx, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	l.drop(ctx, l.current())
	for ctx.Err() == nil && l.ringing() { // the bell must not go on without us
		time.Sleep(10 * time.Millisecond)
	}
	l.box.forget(l)
	close(l.gone)
	return nil
}

// Release ends the call of a handset that is still up, and the next thing the line says is that it was hung up. It is
// for when nobody is there any more: an answering machine that took the call stops recording, and a handset that lies
// next to its phone goes quiet.
func (l *phone) Release() {
	k := l.current()
	l.box.wg.Go(func() {
		ctx, stop := context.WithTimeout(l.box.ctx, 4*time.Second)
		defer stop()
		l.drop(ctx, k)
	})
}

func (l *phone) current() *call { l.mu.Lock(); defer l.mu.Unlock(); return l.call }

func (l *phone) ringing() bool { l.mu.Lock(); defer l.mu.Unlock(); return l.ring != nil }

func (l *phone) with(f func(*stream)) {
	if c := l.current(); c != nil {
		f(c.media)
	}
}

// Ring rings the bell until StopRing, or until somebody lifts the handset.
func (l *phone) Ring(c line.Caller) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.closed:
	case !l.ready:
		l.emit(line.Event{Kind: line.RingFailed, Why: "lost"})
	case l.call == nil && l.ring != nil && l.ring.stopped && l.ring.next == nil:
		l.ring.next = &c
	case l.call != nil || l.ring != nil:
		l.emit(line.Event{Kind: line.RingFailed, Why: "busy"})
	default:
		l.startRing(c)
	}
}

// request starts a request to the adapter. It is called with l.mu held.
func (l *phone) request(m sip.RequestMethod) *sip.Request {
	return sip.NewRequest(m, *l.contact.Clone())
}

// startRing is called with l.mu held.
func (l *phone) startRing(c line.Caller) {
	ctx, cancel := context.WithCancelCause(l.box.ctx)
	r := &ring{cancel: cancel}
	l.ring = r
	req := l.request(sip.INVITE)
	l.box.wg.Go(func() { l.ringOut(ctx, r, req, c) })
}

// StopRing stops the bell. It does nothing if the handset is already up.
func (l *phone) StopRing() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ring != nil {
		l.ring.stopped = true
		l.ring.next = nil
		l.ring.cancel(nil)
	}
}

// dropRing forgets ring r at once, though its goodbye may still take a while. It is called with l.mu held.
func (l *phone) dropRing(r *ring, why string) {
	if r == nil || l.ring != r {
		return
	}
	l.ring = nil
	if !r.stopped || r.next != nil {
		l.emit(line.Event{Kind: line.RingFailed, Why: why})
	}
	r.cancel(nil)
}

func (l *phone) ringOut(ctx context.Context, r *ring, req *sip.Request, c line.Caller) {
	defer r.cancel(nil)
	err := l.tryRing(ctx, r, req, c)
	l.mu.Lock()
	mine := l.ring == r
	if mine {
		l.ring = nil
		if r.next != nil && l.ready && !l.closed && l.call == nil {
			l.startRing(*r.next)
		} else if r.next != nil {
			l.emit(line.Event{Kind: line.RingFailed, Why: "busy"})
		}
	}
	stopped := r.stopped
	l.mu.Unlock()
	if err == nil || !mine || stopped {
		return
	}
	why := "failed"
	var res *sipgo.ErrDialogResponse
	if errors.As(err, &res) && (res.Res.StatusCode == sip.StatusBusyHere || res.Res.StatusCode == sip.StatusGlobalBusyEverywhere) {
		why = "busy" // we have no call, so the handset is up without us, or lies beside the phone
	}
	l.box.log.Info("ringing failed", "line", l.id, "err", err)
	l.emit(line.Event{Kind: line.RingFailed, Why: why})
}

func (l *phone) tryRing(ctx context.Context, r *ring, req *sip.Request, c line.Caller) error {
	s, err := openStream(l.box.ip, l.box.cfg.MediaLow, l.box.cfg.MediaHigh)
	if err != nil {
		return err
	}
	used := false
	defer func() {
		if !used {
			s.close()
		}
	}()
	from := &sip.FromHeader{DisplayName: plain(c.Name), Address: sip.Uri{Scheme: "sip", User: number(c.Number), Host: l.box.ip.String()}}
	from.Params.Add("tag", sip.GenerateTagN(16))
	hs := []sip.Header{from, sip.NewHeader("Content-Type", "application/sdp"), sip.NewHeader("Allow", allow)}
	if c.Pattern >= 1 && c.Pattern <= 5 {
		hs = append(hs, sip.NewHeader("Alert-Info", fmt.Sprintf("<http://127.0.0.1>;info=Bellcore-dr%d", c.Pattern)))
	}
	for _, h := range hs {
		req.AppendHeader(h)
	}
	req.SetBody(makeSDP(s.local(), 101, 1))
	d, err := l.box.dialogs.WriteInvite(ctx, req)
	if err != nil {
		return err
	}
	// A live adapter answers in milliseconds. Don't leave a caller waiting for one that is gone.
	// If it does answer later, it is told to stop then.
	alive := time.AfterFunc(3*time.Second, func() { l.mu.Lock(); l.dropRing(r, "lost"); l.mu.Unlock() })
	err = waitAnswer(ctx, d, sipgo.AnswerOptions{OnResponse: func(res *sip.Response) error {
		alive.Stop()
		if res.StatusCode == sip.StatusRinging || res.StatusCode == sip.StatusSessionInProgress {
			l.mu.Lock()
			first := l.ring == r && !r.rang && !r.stopped
			r.rang = r.rang || first
			l.mu.Unlock()
			if first {
				l.emit(line.Event{Kind: line.Ringing})
			}
		}
		return nil
	}})
	alive.Stop()
	res := d.InviteResponse
	if err != nil && (res == nil || !res.IsSuccess()) {
		if res == nil || res.IsProvisional() {
			l.box.expectLate(d) // the handset may have gone up in the moment we stopped ringing
		}
		return err
	}
	// The handset is up. This can also happen in the moment we stop ringing: then it counts as a normal lift.
	if d.ID == "" {
		if d.ID, err = sip.DialogIDFromResponse(res); err != nil {
			return err
		}
	}
	if err := d.Ack(l.box.ctx); err != nil {
		return err
	}
	m, err := parseSDP(res.Body())
	if err != nil {
		d.Bye(l.box.ctx)
		return err
	}
	tag, _ := res.To().Params.Get("tag")
	k := &call{id: string(*d.InviteRequest.CallID()), peer: tag, media: s, client: d}
	l.mu.Lock()
	kind := line.Answer
	if l.ring != r || r.stopped {
		kind = line.Lift
	}
	if l.call != nil || l.closed { // the adapter called us at the same time
		l.mu.Unlock()
		d.Bye(l.box.ctx)
		return nil
	}
	waiting := l.ring == r && r.next != nil
	if l.ring == r {
		l.ring = nil
	}
	used = true
	l.begin(k, m, kind, "")
	if waiting {
		l.emit(line.Event{Kind: line.RingFailed, Why: "busy"})
	}
	return nil
}

// waitAnswer is d.WaitAnswer. That one falls over (sipgo 1.7.5) if everything is shut down while it waits for the answer
// to a CANCEL.
func waitAnswer(ctx context.Context, d *sipgo.DialogClientSession, o sipgo.AnswerOptions) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("waiting for the adapter: %v", r)
		}
	}()
	return d.WaitAnswer(ctx, o)
}

// begin starts a call. It is called with l.mu held and gives it back.
func (l *phone) begin(k *call, m media, kind line.Kind, digits string) {
	k.media.audio = l.hear
	k.media.digit = func(d byte) { l.emit(line.Event{Kind: line.Digit, Digit: d}) }
	k.media.flash = func() { l.emit(line.Event{Kind: line.Flash}) }
	k.media.aim(m)
	l.call = k
	for len(l.audio) > 0 { // nothing from the last call may reach this one
		select {
		case <-l.audio:
		default:
		}
	}
	l.emit(line.Event{Kind: kind})
	if kind == line.Lift {
		for _, d := range []byte(digits) {
			l.emit(line.Event{Kind: line.Digit, Digit: d})
		}
	}
	l.mu.Unlock()
	k.media.start()
}

// liftNumber is what the adapter dials by itself when the handset goes up.
const liftNumber = "0000"

// dialed is the number an adapter in "dial first" mode has already collected.
func dialed(req *sip.Request) string {
	n := strings.ReplaceAll(req.Recipient.User, "%23", "#")
	if n == liftNumber || strings.Trim(n, "0123456789*#") != "" {
		return ""
	}
	return n
}

// finish ends call k if it is still the current one.
func (l *phone) finish(k *call) bool {
	l.mu.Lock()
	if l.call != k || k == nil {
		l.mu.Unlock()
		return false
	}
	l.call = nil
	l.emit(line.Event{Kind: line.Hang})
	l.mu.Unlock()
	k.media.close()
	return true
}

// lifted handles a call from the adapter: it is set to call us the moment the handset goes up.
func (l *phone) lifted(req *sip.Request, tx sip.ServerTransaction) {
	refuse := func(code int, why string) { tx.Respond(sip.NewResponseFromRequest(req, code, why, nil)) }
	m, err := parseSDP(req.Body())
	if err != nil {
		l.box.log.Warn("the adapter's settings don't fit", "line", l.id, "err", err)
		refuse(sip.StatusNotAcceptableHere, "Not Acceptable Here")
		return
	}
	d, err := l.box.dialogs.ReadInvite(req, tx)
	if err != nil {
		refuse(sip.StatusBadRequest, "Bad Request")
		return
	}
	s, err := openStream(l.box.ip, l.box.cfg.MediaLow, l.box.cfg.MediaHigh)
	if err != nil {
		l.box.log.Error("no port for sound", "err", err)
		refuse(sip.StatusServiceUnavailable, "Service Unavailable")
		return
	}
	tag, _ := req.From().Params.Get("tag")
	k := &call{id: string(*req.CallID()), peer: tag, media: s, server: d, sdp: 1}

	l.mu.Lock()
	for l.call != nil { // a new call means that the old one is over, its goodbye got lost
		old := l.call
		l.mu.Unlock()
		l.finish(old)
		l.mu.Lock()
	}
	if l.closed {
		l.mu.Unlock()
		s.close()
		refuse(sip.StatusServiceUnavailable, "Service Unavailable")
		return
	}
	r := l.ring
	kind := line.Lift
	failed := false
	if r != nil {
		if r.rang && !r.stopped {
			kind = line.Answer
		}
		failed = r.next != nil || kind == line.Lift && !r.stopped
		r.cancel(nil)
		l.ring = nil
	}
	l.left = nil
	l.begin(k, m, kind, dialed(req))
	if failed {
		l.emit(line.Event{Kind: line.RingFailed, Why: "busy"})
	}
	// The handset may go down again before we have answered. The adapter is told so without us.
	if !tx.OnCancel(func(*sip.Request) { l.box.wg.Go(func() { l.finish(k) }) }) {
		l.finish(k)
	}
	// This waits for the adapter's confirmation, so it comes last.
	if err := d.RespondSDP(makeSDP(s.local(), m.event, 1)); err != nil {
		l.box.log.Debug("no confirmation from the adapter", "line", l.id, "err", err)
	}
}

// drop ends call k from our side.
func (l *phone) drop(ctx context.Context, k *call) {
	if k == nil {
		return
	}
	err := k.bye(ctx)
	if l.finish(k) && err != nil {
		l.mu.Lock()
		l.left = k // the adapter hasn't heard it, and the phone would stay busy
		l.mu.Unlock()
	}
}

func (l *phone) setReady(ok bool) {
	l.mu.Lock()
	was, k, left := l.ready, l.call, l.left
	l.ready = ok
	if ok {
		l.misses, l.left, l.heard = 0, nil, time.Now()
		if left != nil { // end it there too, or the phone stays busy
			l.box.wg.Go(func() {
				ctx, stop := context.WithTimeout(l.box.ctx, 4*time.Second)
				defer stop()
				left.bye(ctx)
			})
		}
	} else if r := l.ring; r != nil {
		// Like StopRing: the bell may still be ringing behind a cut cable, so the next ring waits for the end of this one.
		if !r.stopped || r.next != nil {
			l.emit(line.Event{Kind: line.RingFailed, Why: "lost"})
		}
		r.stopped, r.next = true, nil
		r.cancel(nil)
	}
	l.mu.Unlock()
	if was == ok {
		return
	}
	if !ok {
		if l.finish(k) {
			l.mu.Lock()
			l.left = k
			l.mu.Unlock()
		}
		l.emit(line.Event{Kind: line.Lost})
		return
	}
	l.emit(line.Event{Kind: line.Ready})
}

// check asks the adapter for a sign of life. It is lost after two missing answers in a row.
func (l *phone) check(ctx context.Context) {
	l.mu.Lock()
	began, k := time.Now(), l.call
	over := began.After(l.expires)
	if l.contact.Host == "" {
		l.mu.Unlock()
		return
	}
	req := l.request(sip.OPTIONS)
	quiet, ask := time.Duration(0), false
	if k != nil {
		quiet = k.media.quietFor()
		if ask = quiet > l.box.silence && time.Since(k.asked) > l.box.silence; ask {
			k.asked = time.Now()
		}
	}
	l.mu.Unlock()
	if k != nil && quiet < l.box.silence/4 {
		return // the sound itself is the sign of life
	}
	if over {
		l.setReady(false)
		return
	}
	ctx, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	_, err := l.box.client.Do(ctx, req)
	if err == nil {
		l.setReady(true)
		if ask {
			// The adapter is there but sends no sound. It may have restarted and lost the call. Then nobody would ever
			// tell us that it is over, and the phone could not ring any more.
			if code := k.ask(ctx); code/100 != 2 && (code == 0 || code == 481 || code == 408 || quiet > 3*l.box.silence) {
				l.box.log.Info("the adapter has lost the call", "line", l.id, "code", code)
				b, stop := context.WithTimeout(l.box.ctx, 2*time.Second)
				defer stop()
				k.bye(b)
				l.finish(k)
			}
		}
		return
	}
	l.mu.Lock()
	if l.heard.After(began) { // it has come back while we waited
		l.mu.Unlock()
		return
	}
	l.misses++
	lost := l.misses >= 2
	l.mu.Unlock()
	if lost && l.box.ctx.Err() == nil {
		l.setReady(false)
	}
}

// plain keeps what a 1990s caller display can show.
func plain(s string) string {
	var b strings.Builder
	for _, r := range s {
		if f, ok := fold[r]; ok {
			b.WriteString(f)
		} else if r >= ' ' && r < 127 && r != '"' && r != '\\' {
			b.WriteRune(r)
		}
	}
	t := strings.Join(strings.Fields(b.String()), " ")
	if len(t) > 15 {
		t = strings.TrimSpace(t[:15])
	}
	return t
}

var fold = func() map[rune]string {
	m := map[rune]string{'ß': "ss", 'æ': "ae", 'Æ': "AE", 'œ': "oe", 'Œ': "OE", 'ø': "o", 'Ø': "O", 'ł': "l", 'Ł': "L", 'đ': "d", 'Đ': "D", '’': "'", '‘': "'"}
	for to, from := range map[string]string{"a": "àáâãäåāă", "c": "çćč", "d": "ď", "e": "èéêëēėęě", "g": "ğ", "i": "ìíîïīı", "n": "ñńň", "o": "òóôõöōő", "r": "ř", "s": "śšşș", "t": "ťț", "u": "ùúûüūůű", "y": "ýÿ", "z": "źżž"} {
		for _, r := range from {
			m[r] = to
			for _, u := range strings.ToUpper(string(r)) {
				if _, ok := m[u]; !ok && u != r {
					m[u] = strings.ToUpper(to)
				}
			}
		}
	}
	return m
}()

func number(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "ahoy"
	}
	return b.String()
}

func sameHost(a string, ip netip.Addr) bool {
	h, _, err := net.SplitHostPort(a)
	if err != nil {
		h = a
	}
	p, err := netip.ParseAddr(h)
	return err == nil && p.Unmap() == ip.Unmap()
}
