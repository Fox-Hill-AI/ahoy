// Package outside gives a box at home an address that every phone in the world can open, such as
// https://ahoy.tail1234.ts.net, without a word to the router.
//
// It is Tailscale Funnel, built in: a free account at Tailscale, and nothing to install on any phone. Tailscale passes
// the connections on as they are. The certificate and its key are here in the box, so nobody on the way can read what
// goes through. Only connections go in: this box offers nothing else to the family's other Tailscale devices.
package outside

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/envknob"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tsnet"
	"tailscale.com/types/key"
)

// Step is how far the box is on its way to an address.
type Step string

// The steps, in their usual order.
const (
	Off      Step = "off"      // nobody has asked for an address
	Starting Step = "starting" // connecting to Tailscale
	SignIn   Step = "sign-in"  // a grown-up must open State.URL and sign in there
	Approve  Step = "approve"  // the owner of the Tailscale account must let the box in
	TurnOn   Step = "turn-on"  // a grown-up must open State.URL and allow the address
	Naming   Step = "naming"   // the name and its certificate are on their way, up to ten minutes
	Ready    Step = "ready"    // phones anywhere can open State.Name
)

// State is what a page can show about the address.
type State struct {
	Step Step
	URL  string    // a page at Tailscale that a grown-up must open now. When Ready, one that renews the sign-in
	Name string    // the address without https://, as soon as it is known
	Why  string    // what is wrong right now, for the log and for people who help
	Ends time.Time // when the sign-in runs out, zero when it doesn't
	Down bool      // was Ready, and can't be reached from outside at the moment
}

// Config of a way in.
type Config struct {
	Dir  string // where the sign-in is kept
	Host string // the first part of the name. It ends up in public lists, so it must not say whose box this is
	Log  *slog.Logger
	// Changed is told about every new state, one at a time.
	Changed func(State)
	// Open gets the connections from outside, when the name is known: whoever reads from them gets what the phone said
	// before it was encrypted. Open is called again with another listener after a break, or when the name has changed.
	// With cert somebody else can answer under this name too, for example at home.
	Open func(name string, on net.Listener, cert Certificate)

	// Pretend swaps the parts that need the real internet, for tests.
	Pretend Pretend
}

// Certificate finds the certificate of a name, as tls.Config wants it.
type Certificate = func(*tls.ClientHelloInfo) (*tls.Certificate, error)

// Protocols are what the connections from outside can speak: web pages, and the relay for calls.
func Protocols() []string { return []string{"http/1.1", "stun.turn"} }

// Pretend is a small Tailscale of a test. See package harbor.
type Pretend struct {
	Control string        // the address of another control server
	Second  time.Duration // how long a second is
	Cert    func(ctx context.Context, lc *local.Client, name string) (Certificate, error)
	Allow   func(ctx context.Context, lc *local.Client) (url string, err error)
	Look    func(ctx context.Context, name string) error
}

// Way is one way in.
type Way struct {
	cfg   Config
	log   *slog.Logger
	mu    sync.Mutex
	now   State
	again int // how often somebody has signed in again
	renew chan struct{}
}

// New prepares a way in. Nothing happens before Run.
func New(cfg Config) *Way {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Changed == nil {
		cfg.Changed = func(State) {}
	}
	if cfg.Pretend.Second == 0 {
		cfg.Pretend.Second = time.Second
	}
	if cfg.Pretend.Cert == nil {
		cfg.Pretend.Cert = realCertificate
	}
	if cfg.Pretend.Allow == nil {
		cfg.Pretend.Allow = askToAllow
	}
	if cfg.Pretend.Look == nil {
		cfg.Pretend.Look = lookFromOutside
	}
	return &Way{cfg: cfg, log: cfg.Log, now: State{Step: Off}, renew: make(chan struct{}, 1)}
}

// Known says whether somebody has signed this box in before, so that it can go on by itself after a restart.
func Known(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, tailnetFile))
	return err == nil
}

// Forget makes the box new to Tailscale again. Not while Run runs.
func Forget(dir string) error { return os.RemoveAll(dir) }

// tailnetFile holds the account this box belongs to. Once phones know the address, nobody may take the box to another
// account, because the address would be another one too.
const tailnetFile = "account"

// Now is the state.
func (w *Way) Now() State {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.now
}

// Renew asks for a page where a grown-up can sign in again, before the sign-in runs out or to show who they are.
// State.URL will have it, and Renewed counts it when it is done.
func (w *Way) Renew() {
	select {
	case w.renew <- struct{}{}:
	default:
	}
}

// Renewed is how often the person who had signed the box in did it again since the start.
func (w *Way) Renewed() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.again
}

func (w *Way) set(change func(*State)) {
	w.mu.Lock()
	was := w.now
	change(&w.now)
	now := w.now
	w.mu.Unlock()
	if now != was {
		if now.Step != was.Step {
			w.log.Info("the way in from outside", "is", now.Step, "name", now.Name)
		}
		w.cfg.Changed(now)
	}
}

// Run keeps the way open until ctx ends.
func (w *Way) Run(ctx context.Context) error {
	envknob.SetNoLogsNoSupport() // a family's box sends no logs to anybody
	defer w.set(func(s *State) { *s = State{Step: Off} })
	for wait := w.cfg.Pretend.Second; ; wait = min(2*wait, 60*w.cfg.Pretend.Second) {
		w.set(func(s *State) { s.Step, s.URL = Starting, "" })
		err := w.stay(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		w.log.Warn("no way in from outside, trying again", "error", err)
		w.set(func(s *State) { s.Why = err.Error() })
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// visit is one connection to Tailscale, from start to end.
type visit struct {
	*Way
	node    *tsnet.Server
	lc      *local.Client
	name    string // open under this name
	account string // the box belongs to it already
	asked   time.Time
	page    time.Time // when there was one to sign in last
	url     string
	seen    bool // the outside has worked
	looked  time.Time
	fails   int
	renews  bool // somebody is signing in again
	key     key.NodePublic
	user    tailcfg.UserID
}

func (w *Way) stay(ctx context.Context) error {
	if err := os.MkdirAll(w.cfg.Dir, 0o700); err != nil {
		return err
	}
	v := &visit{Way: w}
	if b, err := os.ReadFile(filepath.Join(w.cfg.Dir, tailnetFile)); err == nil {
		v.account = strings.TrimSpace(string(b))
	}
	quiet := func(string, ...any) {}
	v.node = &tsnet.Server{Dir: w.cfg.Dir, Hostname: w.cfg.Host, ControlURL: w.cfg.Pretend.Control, Logf: quiet, UserLogf: quiet}
	defer v.node.Close()
	var err error
	if v.lc, err = v.node.LocalClient(); err != nil { // starts it
		return err
	}
	for {
		st, err := v.lc.StatusWithoutPeers(ctx)
		if err != nil {
			return err
		}
		if err := v.step(ctx, st); err != nil {
			return err
		}
		wait := w.cfg.Pretend.Second
		if v.seen && !v.renews {
			wait *= 5
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-w.renew:
			if v.name == "" || st.Self == nil {
				continue // there is a page already
			}
			if !v.renews {
				v.renews, v.key, v.user = true, st.Self.PublicKey, st.Self.UserID
			}
			if err := v.lc.StartLoginInteractive(ctx); err != nil {
				w.log.Warn("can't ask for a new sign-in", "error", err)
			}
		case <-time.After(wait):
		}
	}
}

// often is true when it is time to ask for the same thing again.
func (v *visit) often(every time.Duration) bool {
	if time.Since(v.asked) < every*v.cfg.Pretend.Second {
		return false
	}
	v.asked = time.Now()
	return true
}

func (v *visit) step(ctx context.Context, st *ipnstate.Status) error {
	switch st.BackendState {
	case ipn.NeedsLogin.String():
		// There is no page for a moment right after somebody has signed in, too. If we asked then, Tailscale would begin
		// another sign-in that nobody finishes. So we only ask again when there hasn't been a page for a while.
		if st.AuthURL != "" {
			v.page = time.Now()
		} else if time.Since(v.page) >= 30*v.cfg.Pretend.Second && v.often(30) {
			if err := v.lc.StartLoginInteractive(ctx); err != nil {
				return err
			}
		}
		v.set(func(s *State) {
			s.URL, s.Why = st.AuthURL, ""
			if !v.renews { // while somebody signs in again, all goes on
				s.Step = SignIn
			}
		})
	case ipn.NeedsMachineAuth.String():
		v.set(func(s *State) { s.Step, s.URL, s.Why = Approve, "https://login.tailscale.com/admin/machines", "" })
	case ipn.Stopped.String():
		_, err := v.lc.EditPrefs(ctx, &ipn.MaskedPrefs{Prefs: ipn.Prefs{WantRunning: true}, WantRunningSet: true})
		return err
	case ipn.Running.String():
		return v.running(ctx, st)
	}
	return nil // starting
}

func (v *visit) running(ctx context.Context, st *ipnstate.Status) error {
	if st.Self == nil {
		return nil
	}
	var ends time.Time
	if st.Self.KeyExpiry != nil {
		ends = *st.Self.KeyExpiry
	}
	url := ""
	switch {
	case !v.renews:
	case st.Self.PublicKey != v.key:
		v.renews = false
		if st.Self.UserID != v.user { // somebody else of the same account: all goes on, but it proves nothing
			v.log.Warn("another person has signed the box in again")
			break
		}
		v.mu.Lock()
		v.again++
		v.mu.Unlock()
	default:
		url = st.AuthURL
	}
	if v.name == "" || len(st.CertDomains) > 0 && st.CertDomains[0] != v.name {
		if !st.Self.HasCap(nodecap.HTTPS) || !st.Self.HasCap(nodecap.Funnel) || len(st.CertDomains) == 0 {
			if v.often(10) {
				u, err := v.cfg.Pretend.Allow(ctx, v.lc)
				if err != nil {
					v.set(func(s *State) { s.Why = err.Error() })
					return nil
				}
				v.url = u
			}
			v.set(func(s *State) { s.Step, s.URL, s.Ends, s.Why = TurnOn, v.url, ends, "" })
			return nil
		}
		if err := v.open(ctx, st.CertDomains[0]); err != nil {
			v.set(func(s *State) { s.Step, s.URL, s.Name, s.Why = Naming, "", st.CertDomains[0], err.Error() })
			return nil
		}
	}
	every := 10 * v.cfg.Pretend.Second
	if v.seen && v.fails == 0 {
		every = 5 * 60 * v.cfg.Pretend.Second
	}
	why := v.Now().Why
	if time.Since(v.looked) >= every {
		v.looked = time.Now()
		why = ""
		if err := v.cfg.Pretend.Look(ctx, v.name); err != nil {
			why = err.Error()
			v.fails++
		} else {
			v.seen, v.fails = true, 0
			v.belong(ctx, st)
		}
	}
	v.set(func(s *State) {
		s.Step, s.URL, s.Name, s.Ends, s.Why, s.Down = Naming, url, v.name, ends, why, v.seen && v.fails > 2
		if v.seen {
			s.Step = Ready
		}
	})
	return nil
}

// open starts to take connections under this name.
func (v *visit) open(ctx context.Context, name string) error {
	v.set(func(s *State) { s.Step, s.URL, s.Name, s.Why = Naming, "", name, "" })
	soon, done := context.WithTimeout(ctx, 3*time.Minute)
	defer done()
	get, err := v.cfg.Pretend.Cert(soon, v.lc, name)
	if err != nil {
		return err
	}
	ln, err := v.node.ListenFunnel("tcp", ":443", tsnet.FunnelTLSConfig(&tls.Config{GetCertificate: get, MinVersion: tls.VersionTLS12, NextProtos: Protocols()}))
	if err != nil {
		return err
	}
	v.name = name
	v.cfg.Open(name, visitors{ln}, get)
	return nil
}

// belong ties the box to this account, now that phones may know its address.
func (v *visit) belong(ctx context.Context, st *ipnstate.Status) {
	if v.account != "" || st.CurrentTailnet == nil || st.CurrentTailnet.StableID == "" {
		return
	}
	id := string(st.CurrentTailnet.StableID)
	if _, err := v.lc.EditPrefs(ctx, &ipn.MaskedPrefs{Prefs: ipn.Prefs{Tailnet: "required:" + id}, TailnetSet: true}); err != nil {
		v.log.Warn("can't tie the box to its account", "error", err)
		return
	}
	if err := os.WriteFile(filepath.Join(v.cfg.Dir, tailnetFile), []byte(id+"\n"), 0o600); err != nil {
		v.log.Warn("can't save which account the box belongs to", "error", err)
		return
	}
	v.account = id
}

/* ---------- the parts that need the real internet ---------- */

// realCertificate waits for the certificate, which Tailscale helps the box to get from Let's Encrypt.
func realCertificate(ctx context.Context, lc *local.Client, name string) (Certificate, error) {
	if _, _, err := lc.CertPair(ctx, name); err != nil {
		return nil, fmt.Errorf("no certificate yet: %w", err)
	}
	return lc.GetCertificate, nil
}

// askToAllow finds the page where the owner of the account allows an address that everybody can open.
func askToAllow(ctx context.Context, lc *local.Client) (string, error) {
	r, err := lc.QueryFeature(ctx, "funnel")
	if err != nil {
		return "", err
	}
	return r.URL, nil // empty when it is allowed already, and we only haven't heard yet
}

// lookFromOutside opens our own address the way a phone on another network does.
func lookFromOutside(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	// A home router remembers for a while that it couldn't find a name, and would then tell the family's phones so.
	// So it isn't asked before a big public one knows the name.
	var d net.Dialer
	ask := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return d.DialContext(ctx, network, "1.1.1.1:53")
	}}
	ips, err := ask.LookupNetIP(ctx, "ip4", name)
	if err != nil {
		var no *net.DNSError
		if errors.As(err, &no) && no.IsNotFound {
			return errors.New("the name isn't known everywhere yet")
		}
		if ips, err = net.DefaultResolver.LookupNetIP(ctx, "ip4", name); err != nil {
			return err
		}
	}
	t := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return d.DialContext(ctx, network, netip.AddrPortFrom(ips[0].Unmap(), 443).String())
	}}
	defer t.CloseIdleConnections()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+name+"/healthz", nil)
	if err != nil {
		return err
	}
	res, err := (&http.Client{Transport: t}).Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if b, _ := io.ReadAll(io.LimitReader(res.Body, 100)); res.StatusCode != http.StatusOK || string(b) != "ok\n" {
		return fmt.Errorf("somebody else answers at this address: %s", res.Status)
	}
	return nil
}

/* ---------- connections ---------- */

// visitors tells who really is at the other end: Tailscale hands their address over next to the connection.
type visitors struct{ net.Listener }

func (l visitors) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	if t, ok := c.(*tls.Conn); ok {
		if f, ok := t.NetConn().(*ipn.FunnelConn); ok && f.Src.IsValid() {
			return visitor{c, net.TCPAddrFromAddrPort(f.Src)}, nil
		}
	}
	return c, nil
}

type visitor struct {
	net.Conn
	from net.Addr
}

func (v visitor) RemoteAddr() net.Addr { return v.from }
