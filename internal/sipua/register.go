package sipua

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"github.com/emiago/sipgo/sip"
)

// RegState is what the settings page shows.
type RegState struct {
	OK      bool
	Code    int // last SIP status, 0 = no answer
	Err     error
	Expires time.Duration
	Contact string
}

// Register keeps the account registered until ctx ends, then unregisters.
// onState runs on this goroutine at every change and refresh.
func (e *Endpoint) Register(ctx context.Context, a *Account, onState func(RegState)) {
	if a.Expires == 0 {
		a.Expires = 3 * time.Minute // Twilio answers 423 and gets its 10 minutes
	}
	if onState == nil {
		onState = func(RegState) {}
	}
	callID, cseq := sip.GenerateTagN(24), uint32(rand.IntN(1000)+1)
	fails, answers, silent := 0, false, false
	for {
		others, patience := e.Settle(ctx, a, silent), 35*time.Second
		if others {
			patience = 10 * time.Second
		}
		rctx, cancel := context.WithTimeout(ctx, patience)
		exp, code, moved, err := e.registerOnce(rctx, a, callID, &cseq, a.Expires)
		cancel()
		if err == nil && moved { // we sit behind NAT: register again under the visible address
			rctx, cancel = context.WithTimeout(ctx, patience)
			exp, code, _, err = e.registerOnce(rctx, a, callID, &cseq, a.Expires)
			cancel()
		}
		if ctx.Err() != nil {
			break
		}
		c := a.contact(e)
		onState(RegState{OK: err == nil, Code: code, Err: err, Expires: exp, Contact: c.String()})
		silent = err != nil && (code == 0 || code >= 500 && code < 600)
		var wait time.Duration
		switch {
		case err == nil:
			fails = 0
			// refresh with room for a full transaction timeout; short expiries at half time
			wait = max(exp-40*time.Second, exp/2)
			wait -= time.Duration(rand.Int64N(int64(wait/10) + 1))
		case errors.Is(err, ErrBadCredentials) || code == 403 || code == 404:
			wait = 10 * time.Minute // wrong settings: never hammer, fail2ban is watching
		case silent && others:
			wait = time.Second
		default:
			fails++
			wait = min(5*time.Second<<min(fails-1, 6), 5*time.Minute)
			wait += time.Duration(rand.Int64N(int64(wait / 4)))
		}
		if !e.holdRegistration(ctx, a, wait, err == nil, &answers) {
			break
		}
	}
	bye, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	e.registerOnce(bye, a, callID, &cseq, 0)
}

// holdRegistration waits, pinging every 25 s: that keeps the NAT mapping open (home
// routers drop one after 30 s and more) and notices a restarted PBX or a dead TCP/TLS
// connection early. Some providers never answer a ping, and some block an address that
// signs in too often: there, silence means nothing, unless the connection is a new
// one. answers remembers whether this server has ever answered one. false = ctx ended.
func (e *Endpoint) holdRegistration(ctx context.Context, a *Account, wait time.Duration, ping bool, answers *bool) bool {
	end := time.NewTimer(wait)
	defer end.Stop()
	t := time.NewTicker(e.pingEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-end.C:
			return true
		case <-t.C:
			if !ping {
				continue
			}
			pctx, cancel := context.WithTimeout(ctx, e.pingWait)
			moved, err := e.Ping(pctx, a)
			silent := err != nil && pctx.Err() != nil && !*answers
			cancel()
			*answers = *answers || err == nil
			if (moved || err != nil && !silent) && ctx.Err() == nil {
				return true // re-register now
			}
		}
	}
}

func (e *Endpoint) registerOnce(ctx context.Context, a *Account, callID string, cseq *uint32, want time.Duration) (exp time.Duration, code int, moved bool, err error) {
	var challenge *sip.Response
	stale := false
	for try := 0; try < 4; try++ {
		*cseq++
		r := sip.NewRequest(sip.REGISTER, a.registrarURI())
		from := &sip.FromHeader{DisplayName: a.Display, Address: a.aor()}
		from.Params.Add("tag", sip.GenerateTagN(12))
		r.AppendHeader(from)
		r.AppendHeader(&sip.ToHeader{Address: a.aor()})
		id := sip.CallIDHeader(callID)
		r.AppendHeader(&id)
		r.AppendHeader(&sip.CSeqHeader{SeqNo: *cseq, MethodName: sip.REGISTER})
		mf := sip.MaxForwardsHeader(70)
		r.AppendHeader(&mf)
		ch := &sip.ContactHeader{Address: a.contact(e)}
		ex := sip.ExpiresHeader(want / time.Second)
		ch.Params.Add("expires", ex.Value()) // our own binding only: "Contact: *" would also drop the family's other phones
		r.AppendHeader(ch)
		a.mu.Lock()
		if a.bound != "" && a.bound != ch.Address.String() { // or a call would come to the old address, too
			r.AppendHeader(sip.NewHeader("Contact", "<"+a.bound+">;expires=0"))
		}
		a.mu.Unlock()
		r.AppendHeader(&ex)
		r.AppendHeader(sip.NewHeader("Allow", allow))
		r.SetTransport(a.transport())
		if a.Proxy != "" {
			r.SetDestination(a.Proxy)
		}
		if challenge != nil {
			chal, aerr := addAuth(r, challenge, a.authUser(), a.Password)
			if aerr != nil {
				return 0, challenge.StatusCode, false, aerr
			}
			stale = chal.Stale
		}
		res, rerr := e.roundTrip(ctx, r)
		if rerr != nil {
			return 0, 0, false, fmt.Errorf("%w: %w", errTimeout, rerr)
		}
		a.learn(res)
		switch {
		case res.StatusCode == 401 || res.StatusCode == 407:
			if challenge != nil && !stale {
				if c, _, perr := pickChallenge(res); perr != nil || !c.Stale {
					return 0, res.StatusCode, false, ErrBadCredentials
				}
			}
			challenge = res
			continue
		case res.StatusCode == 423: // Interval Too Brief
			if h := res.GetHeader("Min-Expires"); h != nil {
				if s, cerr := strconv.Atoi(strings.TrimSpace(h.Value())); cerr == nil && s < 86400 {
					want = time.Duration(s) * time.Second
					a.Expires = want
					continue
				}
			}
		case res.IsSuccess():
			a.mu.Lock()
			a.port, a.bound = r.Via().Port, ch.Address.String()
			a.mu.Unlock()
			here := a.contact(e)
			moved = here.String() != ch.Address.String()
			return grantedExpiry(res, ch.Address, want), res.StatusCode, moved, nil
		}
		a.mu.Lock()
		a.bound = "" // perhaps it doesn't like two addresses in one message
		a.mu.Unlock()
		return 0, res.StatusCode, false, fmt.Errorf("sip: registration refused: %d %s", res.StatusCode, res.Reason)
	}
	return 0, 401, false, ErrBadCredentials
}

// grantedExpiry reads what the server really gave us: the expires parameter on OUR
// contact (a 200 lists every phone on the extension), else the Expires header.
func grantedExpiry(res *sip.Response, mine sip.Uri, asked time.Duration) time.Duration {
	secs := -1
	for _, h := range res.GetHeaders("Contact") {
		for part := range strings.SplitSeq(h.Value(), ",") {
			if !strings.Contains(part, mine.User+"@") {
				continue
			}
			if _, x, ok := strings.Cut(strings.ToLower(part), "expires="); ok {
				// An address we had before may still be in the list, with less time left.
				if n, err := strconv.Atoi(strings.TrimRight(strings.SplitN(x, ";", 2)[0], " >\"")); err == nil {
					secs = max(secs, n)
				}
			}
		}
	}
	if h := res.GetHeader("Expires"); h != nil && secs < 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(h.Value())); err == nil {
			secs = n
		}
	}
	if secs <= 0 {
		return asked
	}
	return time.Duration(secs) * time.Second
}
