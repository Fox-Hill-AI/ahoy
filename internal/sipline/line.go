// Package sipline connects Ahoy to other phone systems. To them Ahoy is a
// telephone: an extension of a PBX, or the customer of a phone company. To the
// Ahoy server a line is one more phone, which happens to reach the whole world.
package sipline

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/emiago/sipgo/sip"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/sipua"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// Server is what lines need from the Ahoy server.
type Server interface {
	// LineChanged says that State has something new.
	LineChanged()
	// FromLine rings the people a line belongs to.
	FromLine(lineID, number, name string, send func(protocol.Down)) (up func(protocol.Up), err error)
}

// Config of the lines of one server.
type Config struct {
	Server Server
	Media  *media.Engine
	// ICE gives the ways a phone somewhere else can reach this program.
	ICE func(user string) []protocol.ICEServer
	// Roots are the certificate authorities to trust. Nil means the system's.
	Roots   *x509.CertPool
	Version string
	Log     *slog.Logger
}

// Trunk holds every line of a server. It is a server.Trunk.
type Trunk struct {
	cfg Config
	ctx context.Context
	end context.CancelFunc

	// mu is taken while the server holds its own lock, so nobody who holds it
	// may call the server.
	mu    sync.Mutex
	lines map[string]*line
	calls sync.WaitGroup
}

// New makes a trunk without lines.
func New(cfg Config) *Trunk {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	t := &Trunk{cfg: cfg, lines: map[string]*line{}}
	t.ctx, t.end = context.WithCancel(context.Background())
	return t
}

// Close hangs up and signs out everywhere.
func (t *Trunk) Close() {
	t.end()
	t.mu.Lock()
	all := t.lines
	t.lines = map[string]*line{}
	t.mu.Unlock()
	for _, l := range all {
		<-l.done
	}
	t.calls.Wait()
}

// login is the part of a line's settings that makes a new connection necessary.
type login struct {
	server, transport, user, authUser, password string
	register                                    bool
}

func loginOf(l store.Line) login {
	return login{l.Server, l.Transport, l.User, l.AuthUser, l.Password, l.Register}
}

// Lines starts, changes and ends connections until they match the list.
func (t *Trunk) Lines(list []store.Line) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ctx.Err() != nil {
		return
	}
	for id, l := range t.lines {
		if !slices.ContainsFunc(list, func(s store.Line) bool { return s.ID == id }) {
			l.stop()
			delete(t.lines, id)
		}
	}
	for _, s := range list {
		old := t.lines[s.ID]
		if old != nil && !old.again && old.login == loginOf(s) {
			continue
		}
		l := &line{t: t, id: s.ID, login: loginOf(s), log: t.cfg.Log.With("line", s.Name), state: "connecting", done: make(chan struct{})}
		var after chan struct{}
		if old != nil {
			old.stop()
			after = old.done
		}
		ctx, cancel := context.WithCancel(t.ctx)
		l.stop = cancel
		t.lines[s.ID] = l
		go l.run(ctx, after)
	}
}

// Retry makes the next Lines sign in anew, even with the same settings. A phone
// company that said no may say yes now, and by itself a line asks only rarely.
func (t *Trunk) Retry(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if l := t.lines[id]; l != nil {
		l.again = true
	}
}

// State says how a line is doing, in words for a captain.
func (t *Trunk) State(id string) (state, problem string) {
	t.mu.Lock()
	l := t.lines[id]
	t.mu.Unlock()
	if l == nil {
		return "connecting", ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.state, l.problem
}

// Now lists all lines, and which of them work.
func (t *Trunk) Now() (all, ready []string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, l := range t.lines {
		all = append(all, id)
		l.mu.Lock()
		if l.state == "ready" {
			ready = append(ready, id)
		}
		l.mu.Unlock()
	}
	slices.Sort(all)
	slices.Sort(ready)
	return all, ready
}

// line is one connection to another phone system.
type line struct {
	t    *Trunk
	id   string
	log  *slog.Logger
	stop context.CancelFunc
	done chan struct{}
	login
	again bool // Lines is to start it anew; the trunk's lock guards it

	mu             sync.Mutex
	ep             *sipua.Endpoint
	acct           *sipua.Account
	note           string   // something a captain should know although the line works
	from           []string // the provider's addresses, for a line without registration
	state, problem string
}

func (l *line) say(state, problem string) {
	l.mu.Lock()
	if state == "ready" && problem == "" {
		problem = l.note
	}
	changed := l.state != state || l.problem != problem
	l.state, l.problem = state, problem
	l.mu.Unlock()
	if changed {
		if state == "error" {
			l.log.Warn("the line doesn't work", "problem", problem)
		} else {
			l.log.Info("the line is " + state)
		}
		l.t.cfg.Server.LineChanged()
	}
}

const (
	sipPort = 5060
	look    = 30 * time.Second // how often to check that this computer still has the same address
)

func (l *line) run(ctx context.Context, after <-chan struct{}) {
	defer close(l.done)
	if after != nil {
		<-after // the old connection signs out first, or it would take the new one with it
	}
	for wait := time.Second; ctx.Err() == nil; wait = min(2*wait, time.Minute) {
		ip, err := l.localIP()
		if err == nil {
			err = l.serve(ctx, ip)
		}
		if err != nil {
			l.log.Debug("no connection", "error", err)
			l.say("error", "This server has no network connection right now.")
		} else {
			wait = time.Second
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

func (l *line) host() string {
	if h, _, err := net.SplitHostPort(l.server); err == nil {
		return h
	}
	return l.server
}

// localIP is the address of this computer that the phone system sees, or the
// first router if there is one in between.
func (l *line) localIP() (string, error) {
	ip, err := sipua.LocalIPFor(net.JoinHostPort(l.host(), "5060"))
	if err != nil { // the name may only have SRV records, which come later
		ip, err = sipua.LocalIPFor("192.0.2.1:5060")
	}
	return ip, err
}

// serve keeps one connection until ctx ends or this computer's address changes.
func (l *line) serve(ctx context.Context, ip string) error {
	acct := &sipua.Account{Server: l.server, Transport: l.transport, User: l.user, AuthUser: l.authUser, Password: l.password, SRTP: l.transport == "tls"}
	cfg := sipua.Config{Listen: net.JoinHostPort(ip, "0"), Name: "Ahoy/" + cmp.Or(l.t.cfg.Version, "dev"), Log: slog.New(slog.DiscardHandler),
		TLS: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: l.t.cfg.Roots}, OnCall: l.incoming}
	cfg.Admit = func(r *sip.Request, tx sip.ServerTransaction) bool {
		// Only a phone system that has our registration knows this address. The
		// programs that try every number on the internet don't, and learn nothing.
		host, _, _ := net.SplitHostPort(r.Source())
		if l.register && acct.Matches(r) || !l.register && l.isServer(host) {
			return true
		}
		_ = tx.Respond(sip.NewResponseFromRequest(r, 404, "Not Found", nil))
		return false
	}
	if !l.register {
		l.lookUp(ctx)
		cfg.Known = l.isServer
	}
	note := ""
	var ep *sipua.Endpoint
	var err error
	if !l.register { // a provider that sends calls to a fixed address sends them to the usual port
		cfg.Listen = net.JoinHostPort(ip, fmt.Sprint(sipPort))
		if ep, err = sipua.NewEndpoint(cfg); err != nil {
			note = "You can call out, but nobody can call in: another line or program on this computer already uses port 5060."
			cfg.Listen = net.JoinHostPort(ip, "0")
		}
	}
	if ep == nil {
		if ep, err = sipua.NewEndpoint(cfg); err != nil {
			return err
		}
	}
	l.mu.Lock()
	l.ep, l.acct, l.note = ep, acct, note
	l.mu.Unlock()

	ctx, cancel := context.WithCancel(ctx)
	kept := make(chan struct{})
	go func() {
		defer close(kept)
		if l.register {
			ep.Register(ctx, acct, func(s sipua.RegState) {
				if s.OK {
					l.say("ready", "")
				} else {
					l.say("error", l.words(ctx, s.Code, s.Err))
				}
			})
		} else {
			l.ping(ctx, ep, acct)
		}
	}()
	defer func() {
		cancel()
		<-kept
		l.mu.Lock()
		l.ep = nil
		l.mu.Unlock()
		ep.Close()
	}()
	tick := time.NewTicker(look)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			if now, err := l.localIP(); err == nil && now != ip {
				l.log.Info("this computer has a new address")
				l.say("connecting", "")
				return nil
			}
		}
	}
}

// ping watches a provider that wants no registration.
func (l *line) ping(ctx context.Context, ep *sipua.Endpoint, acct *sipua.Account) {
	silent := false
	for {
		l.lookUp(ctx)
		others := ep.Settle(ctx, acct, silent)
		c, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, err := ep.Ping(c, acct)
		cancel()
		silent = err != nil
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			l.say("ready", "")
		} else {
			l.say("error", l.words(ctx, 0, err))
		}
		wait := look
		if silent && others {
			wait = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// lookUp finds the provider's addresses. When that fails, the old ones stay.
func (l *line) lookUp(ctx context.Context) {
	var from []string
	for _, at := range sipua.Servers(ctx, l.server, l.transport) {
		host, _, _ := net.SplitHostPort(at)
		from = append(from, host)
	}
	if len(from) > 0 {
		l.mu.Lock()
		l.from = from
		l.mu.Unlock()
	}
}

// isServer says whether something came from the provider's address.
func (l *line) isServer(host string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Contains(l.from, host)
}

// words explains why signing in failed, so that a captain knows what to change.
func (l *line) words(ctx context.Context, code int, err error) string {
	host := l.host()
	var cert *tls.CertificateVerificationError
	switch {
	case errors.Is(err, sipua.ErrBadCredentials) || code == 401 || code == 403 || code == 407:
		return host + " said no. Check the user name and the password."
	case code == 404:
		return host + " doesn’t know the user name " + l.user + "."
	case code != 0:
		return fmt.Sprintf("%s refused with the answer %d. Your calling service can say what that means.", host, code)
	case errors.As(err, &cert) || strings.Contains(fmt.Sprint(err), "x509:"):
		return host + " has a certificate this server doesn’t trust."
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var dns *net.DNSError
	if _, e := net.DefaultResolver.LookupHost(ctx, host); errors.As(e, &dns) && dns.IsNotFound {
		service, proto := "sip", l.transport
		if proto == "tls" {
			service, proto = "sips", "tcp"
		}
		if _, srv, _ := net.DefaultResolver.LookupSRV(ctx, service, proto, host); len(srv) == 0 {
			return "There is no server called " + host + ". Check the spelling."
		}
	}
	return host + " doesn’t answer. Check the address, the port and the connection (" + strings.ToUpper(l.transport) + ")."
}
