package sipua

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
)

// CallError is a call that was refused or failed, with the SIP status.
type CallError struct {
	Code   int
	Reason string
	Local  bool // Ahoy assigned the code without receiving it from the other system
}

func (e *CallError) Error() string { return fmt.Sprintf("sip call: %d %s", e.Code, e.Reason) }

func refusal(res *sip.Response) *CallError {
	return &CallError{Code: res.StatusCode, Reason: res.Reason}
}

func localFailure(code int, reason string) *CallError {
	return &CallError{Code: code, Reason: reason, Local: true}
}

// Call is one SIP call in either direction.
type Call struct {
	e        *Endpoint
	acct     *Account // nil for a call that came in
	Incoming bool
	From, To string // user parts
	FromName string
	Invite   *sip.Request // incoming only: the original request, read only
	Media    *Media

	mu        sync.Mutex
	onHold    func(bool)
	ending    bool
	d         dialog
	timer     sessionTimer
	refreshed chan struct{}
	busyOffer bool // our re-INVITE is running
	answered  bool
	held      bool   // the peer holds us
	want      string // the direction we ask for; "sendonly" while we hold the peer
	tx        sip.ServerTransaction
	offer     *SDP
	contact   sip.Uri
	acks      map[uint32]chan *sip.Request

	Refreshes atomic.Int32 // session-timer re-INVITEs we sent, for the log

	done  chan struct{}
	once  sync.Once
	cause error
	final chan struct{} // incoming: a final response went out (or the caller gave up)
	fonce sync.Once
}

func (c *Call) key() string { return c.d.key() }

// Done closes when the call is over; Err then says why (nil = normal hang-up).
func (c *Call) Done() <-chan struct{} { return c.done }
func (c *Call) Err() error            { <-c.done; return c.cause }

func (c *Call) finish(err error) {
	c.once.Do(func() {
		c.cause = err
		c.e.drop(c)
		if c.Media != nil {
			c.Media.Close()
		}
		close(c.done)
	})
	c.fonce.Do(func() { close(c.final) })
}

func newCall(e *Endpoint, a *Account) *Call {
	return &Call{e: e, acct: a, want: "sendrecv", done: make(chan struct{}), final: make(chan struct{}),
		refreshed: make(chan struct{}, 1), acks: map[uint32]chan *sip.Request{}}
}

// ---------------------------------------------------------------- outgoing

// DialOptions of an outgoing call.
type DialOptions struct {
	CallerID string // user part of From when the platform lets us choose; default the account's user
	// OnProgress reports 180/183. early = the other side already sends audio
	// (ringback or an announcement); otherwise play our own ringback.
	OnProgress func(code int, early bool)
	// OnMedia runs before the INVITE goes out: hook OnRTP/OnDTMF here so early media is not missed.
	OnMedia func(*Media)
}

// Dial calls user (an extension or an E.164 number) through the account and returns
// when it is answered. Cancelling ctx before that sends CANCEL.
func (e *Endpoint) Dial(ctx context.Context, a *Account, user string, o DialOptions) (*Call, error) {
	uri := a.registrarURI()
	uri.User = user
	return e.dial(ctx, a, uri, o)
}

func (e *Endpoint) dial(ctx context.Context, a *Account, uri sip.Uri, o DialOptions) (*Call, error) {
	c := newCall(e, a)
	c.From, c.To = a.User, uri.User
	m, err := NewMedia(e.ip, e.cfg.AdvertiseIP, e.cfg.RTPMin, e.cfg.RTPMax, a.SRTP)
	if err != nil {
		return nil, err
	}
	c.Media = m
	if o.OnMedia != nil {
		o.OnMedia(m)
	}
	local := a.aor()
	if o.CallerID != "" {
		local.User, c.From = o.CallerID, o.CallerID
	}
	remote := uri
	remote.UriParams = nil
	if a.Domain != "" {
		remote.Host, remote.Port = a.Domain, 0
		uri.Host, uri.Port = a.Domain, 0
	}
	c.contact = a.contact(e)
	dest := a.Proxy
	if dest == "" && a.Domain != "" {
		dest = a.Server
	}
	c.d = dialog{callID: sip.GenerateTagN(24), localTag: e.tag(), local: local, remote: remote,
		localName: a.Display, localSeq: 0, target: uri, transport: a.transport(), dest: dest}
	e.put(c)
	if err := c.invite(ctx, a, o); err != nil {
		c.finish(err)
		return nil, err
	}
	return c, nil
}

func (c *Call) invite(ctx context.Context, a *Account, o DialOptions) error {
	offer := c.Media.Offer("sendrecv", false).Marshal()
	se, challenge := c.e.cfg.SessionExpires, (*sip.Response)(nil)
	authTries := 0
	for {
		c.mu.Lock()
		r := c.d.request(sip.INVITE, c.contact, 0)
		seq := c.d.localSeq
		c.mu.Unlock()
		r.AppendHeader(sip.NewHeader("Allow", allow))
		r.AppendHeader(sip.NewHeader("Supported", "timer")) // no 100rel: nobody may then demand PRACK from us
		r.AppendHeader(seHeader(se, ""))
		r.AppendHeader(sip.NewHeader("Min-SE", strconv.Itoa(int(minSE/time.Second))))
		r.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
		if challenge != nil {
			if _, err := addAuth(r, challenge, a.authUser(), a.Password); err != nil {
				return err
			}
		}
		r.SetBody(offer)
		res, err := c.inviteTx(ctx, r, seq, o)
		if err != nil {
			return err
		}
		switch {
		case res.IsSuccess():
			return nil
		case (res.StatusCode == 401 || res.StatusCode == 407) && authTries < 2:
			if authTries == 1 {
				if ch, _, perr := pickChallenge(res); perr != nil || !ch.Stale {
					return ErrBadCredentials
				}
			}
			authTries++
			challenge = res
		case res.StatusCode == 422: // Session Interval Too Small
			h := res.GetHeader("Min-SE")
			if h == nil {
				return refusal(res)
			}
			n, _ := strconv.Atoi(strings.TrimSpace(strings.SplitN(h.Value(), ";", 2)[0]))
			if d := time.Duration(n) * time.Second; d > se {
				se = d
				continue
			}
			return refusal(res)
		default:
			return refusal(res)
		}
	}
}

func (c *Call) inviteTx(ctx context.Context, r *sip.Request, seq uint32, o DialOptions) (*sip.Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// The transaction must outlive ctx: after CANCEL we still wait for its 487.
	tx, err := c.e.cli.TransactionRequest(context.WithoutCancel(ctx), r, c.e.prepare)
	if err != nil {
		return nil, err
	}
	provisional, cancelled, cancelSent := false, false, false
	stop := ctx.Done()
	var giveUp <-chan time.Time
	cancelNow := func() {
		cancelSent = true
		cr := sip.NewRequest(sip.CANCEL, r.Recipient) // same branch, same CSeq number, no body
		cr.AppendHeader(sip.HeaderClone(r.Via()))
		sip.CopyHeaders("Route", r, cr)
		cr.AppendHeader(sip.HeaderClone(r.From()))
		cr.AppendHeader(sip.HeaderClone(r.To()))
		cr.AppendHeader(sip.HeaderClone(r.CallID()))
		cr.AppendHeader(&sip.CSeqHeader{SeqNo: seq, MethodName: sip.CANCEL})
		mf := sip.MaxForwardsHeader(70)
		cr.AppendHeader(&mf)
		cr.SetTransport(r.Transport())
		cr.SetDestination(r.Destination())
		r.Laddr.Copy(&cr.Laddr)
		cr.SetBody(nil)
		go func() {
			cctx, done := context.WithTimeout(context.Background(), 5*time.Second)
			defer done()
			c.e.cli.Do(cctx, cr, func(*sipgo.Client, *sip.Request) error { return nil })
		}()
	}
	for {
		select {
		case <-stop:
			stop, cancelled = nil, true
			giveUp = time.After(10 * time.Second)
			if provisional { // RFC 3261 9.1: never CANCEL before the first 1xx
				cancelNow()
			}
		case <-giveUp:
			tx.Terminate()
			return nil, ctx.Err()
		case <-tx.Done():
			if cancelled {
				return nil, ctx.Err()
			}
			return nil, localFailure(408, "no answer from server")
		case res := <-tx.Responses():
			if !complete(res) {
				continue
			}
			if res.IsProvisional() {
				provisional = true
				if cancelled && !cancelSent {
					cancelNow()
				}
				if res.StatusCode > 100 && !cancelled {
					early := false
					if len(res.Body()) > 0 {
						if s, perr := ParseSDP(res.Body()); perr == nil && c.Media.ApplyAnswer(s) == nil {
							early = true
						}
					}
					if o.OnProgress != nil {
						o.OnProgress(res.StatusCode, early)
					}
				}
				continue
			}
			if !res.IsSuccess() { // sipgo has already sent the ACK
				if cancelled {
					return nil, ctx.Err()
				}
				return res, nil
			}
			return res, c.established(res, seq, tx, cancelled, ctx)
		}
	}
}

// established handles the 200 to our INVITE.
func (c *Call) established(res *sip.Response, seq uint32, tx sip.ClientTransaction, cancelled bool, ctx context.Context) error {
	c.mu.Lock()
	c.d.remoteTag, _ = res.To().Params.Get("tag")
	if ct := res.Contact(); ct != nil {
		c.d.target = *ct.Address.Clone()
	}
	c.d.routes = routeSet(res, true)
	if len(c.d.routes) == 0 && c.d.dest == "" {
		c.d.dest = res.Source()
	}
	c.answered = true
	c.mu.Unlock()
	ack := func() { c.sendAck(seq) }
	ack()
	tx.OnRetransmission(func(r *sip.Response) { // our ACK got lost
		if r.IsSuccess() {
			go ack()
		}
	})
	fail := func(err error) error {
		c.bye("")
		return err
	}
	if cancelled { // answered in the same instant we gave up
		return fail(ctx.Err())
	}
	if len(res.Body()) > 0 {
		s, err := ParseSDP(res.Body())
		if err == nil {
			err = c.Media.ApplyAnswer(s)
		}
		if err != nil {
			return fail(localFailure(488, err.Error()))
		}
	} else if c.Media.Remote() == "" {
		return fail(localFailure(488, "no SDP in answer"))
	}
	d, who := parseSE(res)
	c.startTimer(sessionTimer{interval: d, weDo: who != "uas"})
	return nil
}

func (c *Call) sendAck(seq uint32) {
	c.mu.Lock()
	r := c.d.request(sip.ACK, c.contact, seq)
	c.mu.Unlock()
	if err := c.e.cli.WriteRequest(r, c.e.prepare); err != nil {
		c.e.cfg.Log.Warn("sip: ACK not sent", "err", err)
	}
}

// ---------------------------------------------------------------- incoming

func (e *Endpoint) onInvite(r *sip.Request, tx sip.ServerTransaction) {
	reply := func(code int, reason string, h ...sip.Header) {
		res := sip.NewResponseFromRequest(r, code, reason, nil)
		for _, x := range h {
			res.AppendHeader(x)
		}
		tx.Respond(res)
	}
	if tag, _ := r.To().Params.Get("tag"); tag != "" {
		if c := e.find(r); c != nil {
			c.onReinvite(r, tx)
		} else {
			reply(481, "Call/Transaction Does Not Exist")
		}
		return
	}
	for _, h := range r.GetHeaders("Require") {
		if v := strings.TrimSpace(h.Value()); v != "" && !strings.EqualFold(v, "timer") {
			reply(420, "Bad Extension", sip.NewHeader("Unsupported", v))
			return
		}
	}
	if e.cfg.OnCall == nil {
		reply(480, "Temporarily Unavailable")
		return
	}
	if e.cfg.Admit != nil && !e.cfg.Admit(r, tx) {
		return // Admit has answered (401, 404, ...)
	}
	if r.Contact() == nil {
		reply(400, "Bad Request")
		return
	}
	if d, _ := parseSE(r); d > 0 && d < minSE && hasToken(r, "Supported", "timer") {
		reply(422, "Session Interval Too Small", sip.NewHeader("Min-SE", "90"))
		return
	}
	var offer *SDP
	if len(r.Body()) > 0 {
		s, err := ParseSDP(r.Body())
		if err != nil {
			reply(488, "Not Acceptable Here")
			return
		}
		offer = &s
	}
	if e.twice(r) {
		reply(482, "Loop Detected")
		return
	}
	if e.busy() {
		reply(486, "Busy Here")
		return
	}
	m, err := NewMedia(e.ip, e.cfg.AdvertiseIP, e.cfg.RTPMin, e.cfg.RTPMax, false)
	if err != nil {
		reply(500, "No Media Port")
		return
	}
	c := newCall(e, nil)
	c.Incoming, c.Media, c.tx, c.Invite, c.offer = true, m, tx, r.Clone(), offer
	c.From, c.FromName, c.To = r.From().Address.User, r.From().DisplayName, r.To().Address.User
	from := r.From()
	rtag, _ := from.Params.Get("tag")
	local := r.To().Address
	c.contact = sip.Uri{Scheme: "sip", User: r.Recipient.User, Host: e.ip, Port: e.port}
	if r.Recipient.Host != "" { // the address the server reaches us at (our registered contact)
		c.contact.Host, c.contact.Port = r.Recipient.Host, r.Recipient.Port
	}
	if t := strings.ToLower(r.Transport()); t != "udp" {
		c.contact.UriParams = sip.NewParams()
		c.contact.UriParams.Add("transport", t)
	}
	c.d = dialog{callID: r.CallID().Value(), localTag: e.tag(), remoteTag: rtag, local: local,
		remote: from.Address, localName: r.To().DisplayName, localSeq: uint32(time.Now().Unix() & 0xffff),
		remoteSeq: r.CSeq().SeqNo, target: *r.Contact().Address.Clone(), routes: routeSet(r, false),
		transport: r.Transport(), dest: r.Source()}
	e.put(c)
	if !tx.OnCancel(func(*sip.Request) { go c.finish(localFailure(487, "caller hung up")) }) {
		c.finish(localFailure(487, "caller hung up"))
		return
	}
	go e.cfg.OnCall(c)
	// sipgo ends the transaction when this handler returns, so stay until it is decided.
	select {
	case <-c.final:
	case <-tx.Done():
		c.finish(localFailure(487, "caller hung up"))
	}
}

func (c *Call) respond(code int, reason string, body []byte, h ...sip.Header) error {
	res := sip.NewResponseFromRequest(c.Invite, code, reason, body)
	if code > 100 {
		if to := res.To(); to != nil {
			to.Params.Remove("tag")
			to.Params.Add("tag", c.d.localTag)
		}
		res.AppendHeader(&sip.ContactHeader{Address: c.contact})
	}
	for _, x := range h {
		res.AppendHeader(x)
	}
	if body != nil {
		res.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
	}
	return c.tx.Respond(res)
}

// Secure says whether a caller's platform encrypts the sound.
func (c *Call) Secure() bool { return c.offer != nil && strings.HasPrefix(c.offer.Proto, "RTP/SAVP") }

// Ring sends 180. The caller's platform plays its own ringback.
func (c *Call) Ring() error { return c.respond(180, "Ringing", nil) }

// Reject refuses a ringing call: 486 busy, 603 declined, 480 nobody there, 404 unknown.
func (c *Call) Reject(code int, reason string) {
	c.mu.Lock()
	open := !c.answered
	c.answered = true
	c.mu.Unlock()
	if open {
		c.respond(code, reason, nil)
		c.finish(localFailure(code, reason))
	}
}

// Answer picks up. It returns when the caller's ACK is in.
func (c *Call) Answer() error {
	c.mu.Lock()
	if c.answered {
		c.mu.Unlock()
		return errors.New("sip call: already decided")
	}
	select {
	case <-c.done:
		c.mu.Unlock()
		return c.cause
	default:
	}
	c.answered = true
	c.mu.Unlock()
	var body []byte
	if c.offer != nil {
		ans, err := c.Media.Answer(*c.offer, "sendrecv")
		if err != nil {
			c.respond(488, "Not Acceptable Here", nil)
			c.finish(localFailure(488, err.Error()))
			return err
		}
		body = ans.Marshal()
	} else {
		body = c.Media.Offer("sendrecv", false).Marshal() // delayed offer: the answer comes in the ACK
	}
	hs := []sip.Header{sip.NewHeader("Allow", allow), sip.NewHeader("Supported", "timer")}
	var st sessionTimer
	if d, who := parseSE(c.Invite); d > 0 {
		theyCan := hasToken(c.Invite, "Supported", "timer")
		if who == "" {
			who = "uas"
			if theyCan {
				who = "uac"
			}
		}
		st = sessionTimer{interval: d, weDo: who == "uas"}
		hs = append(hs, seHeader(d, who))
		if theyCan {
			hs = append(hs, sip.NewHeader("Require", "timer"))
		}
	}
	seq := c.Invite.CSeq().SeqNo
	ackCh := c.expectAck(seq)
	send := func() error { return c.respond(200, "OK", body, hs...) }
	if err := send(); err != nil {
		c.finish(err)
		return err
	}
	ack, err := c.awaitAck(ackCh, seq, send)
	if err != nil {
		go c.Hangup()
		return err
	}
	c.fonce.Do(func() { close(c.final) })
	if c.offer == nil {
		s, perr := ParseSDP(ack.Body())
		if perr == nil {
			perr = c.Media.ApplyAnswer(s)
		}
		if perr != nil {
			go c.Hangup()
			return perr
		}
	}
	c.startTimer(st)
	return nil
}

func (c *Call) expectAck(seq uint32) chan *sip.Request {
	ch := make(chan *sip.Request, 1)
	c.mu.Lock()
	c.acks[seq] = ch
	c.mu.Unlock()
	return ch
}

// awaitAck repeats the 200 until the ACK arrives (RFC 3261 13.3.1.4): that is our
// job, not the transaction layer's, and lost ACKs are the classic "call drops after 32 s".
func (c *Call) awaitAck(ch chan *sip.Request, seq uint32, resend func() error) (*sip.Request, error) {
	defer func() { c.mu.Lock(); delete(c.acks, seq); c.mu.Unlock() }()
	end := time.After(64 * sip.T1)
	gap := sip.T1
	for {
		select {
		case a := <-ch:
			return a, nil
		case <-c.done:
			return nil, c.cause
		case <-end:
			return nil, errors.New("sip call: no ACK from the other side")
		case <-time.After(gap):
			resend()
			gap = min(2*gap, sip.T2)
		}
	}
}

func (c *Call) onAck(r *sip.Request) {
	c.mu.Lock()
	ch := c.acks[r.CSeq().SeqNo]
	c.mu.Unlock()
	if ch != nil {
		select {
		case ch <- r:
		default:
		}
	}
}

// ---------------------------------------------------------------- in-dialog

func (c *Call) seqOK(r *sip.Request, tx sip.ServerTransaction) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.CSeq().SeqNo < c.d.remoteSeq {
		tx.Respond(sip.NewResponseFromRequest(r, 500, "CSeq Out Of Order", nil))
		return false
	}
	c.d.remoteSeq = r.CSeq().SeqNo
	return true
}

func (c *Call) onBye(r *sip.Request, tx sip.ServerTransaction) {
	tx.Respond(sip.NewResponseFromRequest(r, 200, "OK", nil))
	c.finish(nil)
}

func (c *Call) onInfo(r *sip.Request, tx sip.ServerTransaction) {
	tx.Respond(sip.NewResponseFromRequest(r, 200, "OK", nil))
	if ct := r.ContentType(); ct == nil || !strings.HasPrefix(strings.ToLower(ct.Value()), "application/dtmf") {
		return
	}
	digit := strings.TrimSpace(string(r.Body())) // application/dtmf: just the digit
	for line := range strings.Lines(string(r.Body())) {
		if k, v, ok := strings.Cut(line, "="); ok && strings.EqualFold(strings.TrimSpace(k), "signal") {
			digit = strings.TrimSpace(v)
		}
	}
	if f := c.Media.onDTMF.Load(); f != nil && len(digit) == 1 {
		(*f)(digit[0])
	}
}

func (c *Call) refresh(r *sip.Request) {
	if ct := r.Contact(); ct != nil {
		c.mu.Lock()
		c.d.target = *ct.Address.Clone()
		c.mu.Unlock()
	}
	select {
	case c.refreshed <- struct{}{}:
	default:
	}
}

// OnHold sets what runs when the other side puts us on hold (true) or takes us back.
func (c *Call) OnHold(f func(held bool)) { c.mu.Lock(); c.onHold = f; c.mu.Unlock() }

func (c *Call) notifyHold(dir string) {
	held := !canRecv(dir) // from the peer's view: it does not listen to us
	c.mu.Lock()
	changed := held != c.held
	c.held = held
	f := c.onHold
	c.mu.Unlock()
	if changed && f != nil {
		f(held)
	}
}

func (c *Call) timerReply(r *sip.Request) (h []sip.Header) {
	if d, who := parseSE(r); d > 0 {
		if who == "" {
			who = "uac"
		}
		h = append(h, seHeader(d, who), sip.NewHeader("Require", "timer"))
	}
	return h
}

func (c *Call) onReinvite(r *sip.Request, tx sip.ServerTransaction) {
	c.mu.Lock()
	glare := c.busyOffer || !c.answered
	c.mu.Unlock()
	if glare {
		tx.Respond(sip.NewResponseFromRequest(r, 491, "Request Pending", nil))
		return
	}
	if !c.seqOK(r, tx) {
		return
	}
	var body []byte
	if len(r.Body()) > 0 {
		s, err := ParseSDP(r.Body())
		var ans SDP
		if err == nil {
			ans, err = c.Media.Answer(s, c.wantDir())
		}
		if err != nil {
			tx.Respond(sip.NewResponseFromRequest(r, 488, "Not Acceptable Here", nil))
			return
		}
		body = ans.Marshal()
		c.notifyHold(s.Dir)
	} else {
		body = c.Media.Current().Marshal()
	}
	c.refresh(r)
	seq := r.CSeq().SeqNo
	ch := c.expectAck(seq)
	send := func() error {
		res := sip.NewResponseFromRequest(r, 200, "OK", body)
		res.AppendHeader(&sip.ContactHeader{Address: c.contact})
		res.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
		res.AppendHeader(sip.NewHeader("Allow", allow))
		for _, h := range c.timerReply(r) {
			res.AppendHeader(h)
		}
		return tx.Respond(res)
	}
	if send() != nil {
		return
	}
	ack, err := c.awaitAck(ch, seq, send)
	if err == nil && len(r.Body()) == 0 && len(ack.Body()) > 0 {
		if s, perr := ParseSDP(ack.Body()); perr == nil {
			c.Media.ApplyAnswer(s)
		}
	}
}

func (c *Call) onUpdate(r *sip.Request, tx sip.ServerTransaction) {
	if !c.seqOK(r, tx) {
		return
	}
	var body []byte
	if len(r.Body()) > 0 {
		s, err := ParseSDP(r.Body())
		var ans SDP
		if err == nil {
			ans, err = c.Media.Answer(s, c.wantDir())
		}
		if err != nil {
			tx.Respond(sip.NewResponseFromRequest(r, 488, "Not Acceptable Here", nil))
			return
		}
		body = ans.Marshal()
		c.notifyHold(s.Dir)
	}
	c.refresh(r)
	res := sip.NewResponseFromRequest(r, 200, "OK", body)
	res.AppendHeader(&sip.ContactHeader{Address: c.contact})
	if body != nil {
		res.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
	}
	for _, h := range c.timerReply(r) {
		res.AppendHeader(h)
	}
	tx.Respond(res)
}

// Hold(true) stops audio both ways from our side; Hold(false) resumes.
func (c *Call) Hold(ctx context.Context, on bool) error {
	dir := "sendrecv"
	if on {
		dir = "sendonly" // the usual way: we may still play something, we do not listen
	}
	c.mu.Lock()
	c.want = dir
	c.mu.Unlock()
	return c.reinvite(ctx, func() SDP { return c.Media.Offer(dir, true) })
}

func (c *Call) wantDir() string { c.mu.Lock(); defer c.mu.Unlock(); return c.want }

func (c *Call) reinvite(ctx context.Context, sdp func() SDP) error {
	for try := 0; ; try++ {
		c.mu.Lock()
		if c.busyOffer {
			c.mu.Unlock()
			return errors.New("sip call: another change is running")
		}
		c.busyOffer = true
		r := c.d.request(sip.INVITE, c.contact, 0)
		seq := c.d.localSeq
		if t := c.timer; t.interval > 0 {
			who := "uas"
			if t.weDo {
				who = "uac"
			}
			r.AppendHeader(seHeader(t.interval, who))
		}
		c.mu.Unlock()
		r.AppendHeader(sip.NewHeader("Allow", allow))
		r.AppendHeader(sip.NewHeader("Supported", "timer"))
		r.AppendHeader(sip.NewHeader("Content-Type", "application/sdp"))
		r.SetBody(sdp().Marshal())
		res, err := c.withAuth(ctx, r)
		if err == nil && res.IsSuccess() {
			if ct := res.Contact(); ct != nil {
				c.mu.Lock()
				c.d.target = *ct.Address.Clone()
				c.mu.Unlock()
			}
			if h := r.CSeq(); h != nil {
				seq = h.SeqNo
			}
			c.sendAck(seq)
			var s SDP
			if s, err = ParseSDP(res.Body()); err == nil {
				err = c.Media.ApplyAnswer(s)
			}
		}
		c.mu.Lock()
		c.busyOffer = false
		c.mu.Unlock()
		switch {
		case err != nil:
			return err
		case res.IsSuccess():
			return nil
		case res.StatusCode == 491 && try < 3: // both sides changed at once
			wait := 1 * time.Second
			if !c.Incoming {
				wait = 2500 * time.Millisecond
			}
			select {
			case <-time.After(wait):
			case <-c.done:
				return errors.New("sip call: ended")
			case <-ctx.Done():
				return ctx.Err()
			}
		case res.StatusCode == 481 || res.StatusCode == 408:
			c.finish(refusal(res))
			return c.cause
		default:
			return refusal(res)
		}
	}
}

// withAuth sends an in-dialog request; Twilio, Telnyx and some PBXs challenge those too.
func (c *Call) withAuth(ctx context.Context, r *sip.Request) (*sip.Response, error) {
	res, err := c.e.roundTrip(ctx, r)
	if err != nil || (res.StatusCode != 401 && res.StatusCode != 407) || c.acct == nil {
		return res, err
	}
	if _, err := addAuth(r, res, c.acct.authUser(), c.acct.Password); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.d.localSeq++
	r.CSeq().SeqNo = c.d.localSeq
	c.mu.Unlock()
	return c.e.roundTrip(ctx, r)
}

// SendDTMF sends digits as RFC 4733 events, or as SIP INFO when the peer has none.
func (c *Call) SendDTMF(ctx context.Context, digits string) error {
	err := c.Media.SendDTMF(digits)
	if !errors.Is(err, ErrNoDTMF) {
		return err
	}
	for _, d := range digits {
		c.mu.Lock()
		r := c.d.request(sip.INFO, c.contact, 0)
		c.mu.Unlock()
		r.AppendHeader(sip.NewHeader("Content-Type", "application/dtmf-relay"))
		r.SetBody([]byte("Signal=" + string(d) + "\r\nDuration=160\r\n"))
		if _, err := c.withAuth(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

// Hangup ends the call whatever its state is.
func (c *Call) Hangup() {
	select {
	case <-c.done:
		return
	default:
	}
	c.mu.Lock()
	up, again := c.answered, c.ending
	c.ending = true
	c.mu.Unlock()
	if again {
		<-c.done
		return
	}
	if !up {
		if c.Incoming {
			c.Reject(480, "Temporarily Unavailable")
		}
		return // an unanswered outgoing call is ended by cancelling Dial's context
	}
	c.bye("")
	c.finish(nil)
}

func (c *Call) bye(reason string) {
	c.mu.Lock()
	r := c.d.request(sip.BYE, c.contact, 0)
	c.mu.Unlock()
	if reason != "" {
		r.AppendHeader(sip.NewHeader("Reason", reason))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := c.withAuth(ctx, r); err != nil {
		c.e.cfg.Log.Debug("sip: BYE", "err", err)
	}
}

// startTimer runs RFC 4028 for the call: we refresh at half time, or hang up when
// the side that promised to refresh went silent (it crashed or lost its network).
func (c *Call) startTimer(t sessionTimer) {
	if t.interval < minSE {
		return
	}
	c.mu.Lock()
	c.timer = t
	c.mu.Unlock()
	lost := func(why string) {
		c.bye("SIP ;cause=408 ;text=\"session timer expired\"")
		c.finish(localFailure(408, why))
	}
	go func() {
		last := time.Now() // last proof that the other side is there
		for {
			wait := t.interval / 2
			if !t.weDo {
				wait = t.interval - min(32*time.Second, t.interval/3)
			} else if time.Since(last) > wait {
				wait = 5 * time.Second // the previous refresh failed: try again soon
			}
			select {
			case <-c.done:
				return
			case <-c.refreshed:
				last = time.Now()
				continue
			case <-time.After(wait):
			}
			if !t.weDo {
				lost("the other side disappeared")
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := c.reinvite(ctx, c.Media.Current)
			cancel()
			c.Refreshes.Add(1)
			if err == nil {
				last = time.Now()
				continue
			}
			c.e.cfg.Log.Warn("sip: session refresh failed", "err", err)
			if time.Since(last) > t.interval-15*time.Second {
				lost("the other side disappeared")
				return
			}
		}
	}()
}
