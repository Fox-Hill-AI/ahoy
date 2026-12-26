package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/Fox-Hill-AI/ahoy/line"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

var (
	errSignedOut = errors.New("this telephone isn't part of the home any more")
	errDeclined  = errors.New("a grown-up said no")
	errExpired   = errors.New("the code has run out")
)

// api talks to one Ahoy server.
type api struct {
	base   string // https://ahoy.example.com
	secret string // Config.Secret
	inside string // Config.Inside
	from   string // whom we speak for
	http   *http.Client
}

const boxHeader = "Ahoy-Box" // carries the secret

// as speaks for one telephone.
func (a *api) as(l line.Line) *api {
	own, ok := l.(line.Keyed)
	if !ok || a.inside == "" {
		return a
	}
	b := *a
	b.from = own.From()
	return &b
}

func (a *api) sign(h http.Header) {
	if a.secret != "" {
		h.Set(boxHeader, a.secret)
	}
	if a.from != "" {
		h.Set(forHeader, a.inside+" "+a.from)
	}
}

const forHeader = "Ahoy-For" // carries whom we speak for

// newAPI checks the address. A phone's key and the names of a family cross this
// connection, so a server that is not in the house must use https.
func newAPI(ctx context.Context, cfg Config) (*api, error) {
	server := cfg.Server
	if !strings.Contains(server, "://") {
		server = "https://" + server
	}
	u, err := url.Parse(server)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("the server's address must look like https://ahoy.example.com, not %q", server)
	}
	if u.Scheme == "http" && cfg.Dial == nil {
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", u.Hostname())
		if err != nil {
			return nil, err
		}
		for _, ip := range ips {
			if ip = ip.Unmap(); !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() && !tailnet.Contains(ip) {
				return nil, fmt.Errorf("%s is not in your home network, so its address must start with https", u.Hostname())
			}
		}
	}
	c := &http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if cfg.Dial != nil {
		c.Transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return cfg.Dial(ctx) }}
	}
	return &api{base: u.Scheme + "://" + u.Host, secret: cfg.Secret, inside: cfg.Inside, http: c}, nil
}

var tailnet = netip.MustParsePrefix("100.64.0.0/10") // encrypted already, on its way through a Tailscale network

// call sends one request. in is JSON, or a recording when it is []byte. out
// takes JSON, or everything when it is *[]byte.
func (a *api) call(ctx context.Context, method, path, key string, in, out any) error {
	body, kind := []byte(nil), "application/json"
	if b, ok := in.([]byte); ok {
		body, kind = b, "audio/wav"
	} else if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
	}
	r, err := http.NewRequestWithContext(ctx, method, a.base+"/api/v1/"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", kind)
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	a.sign(r.Header)
	w, err := a.http.Do(r)
	if err != nil {
		return err
	}
	defer w.Body.Close()
	b, err := io.ReadAll(io.LimitReader(w.Body, 8<<20))
	if err != nil {
		return err
	}
	switch {
	case w.StatusCode == http.StatusUnauthorized:
		return errSignedOut
	case w.StatusCode != http.StatusOK:
		var why struct{ Why, Say string }
		_ = json.Unmarshal(b, &why)
		switch why.Why {
		case "declined":
			return errDeclined
		case "expired":
			return errExpired
		}
		return fmt.Errorf("the server answered %s: %s", w.Status, why.Say)
	}
	if all, ok := out.(*[]byte); ok {
		*all = b
		return nil
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}

// link keeps one telephone connected to the server, whatever the network does.
type link struct {
	api  *api
	key  string
	tab  string
	app  string
	bare func() bool // whether the telephone has no keys now
	log  *slog.Logger
	news chan<- any // gets protocol.Down, linkUp, linkDown and linkGone, in order

	mu  sync.Mutex
	out chan protocol.Up // while connected
}

type (
	linkUp   struct{ from *link }
	linkDown struct{ from *link }
	linkGone struct{ from *link } // the key no longer works
	heard    struct {
		from *link
		m    protocol.Down
	}
)

const (
	writeIn  = 10 * time.Second
	pingEach = 25 * time.Second
)

// run stays until ctx ends or the server no longer knows the key.
func (l *link) run(ctx context.Context) {
	tell := func(x any) {
		select {
		case l.news <- x:
		case <-ctx.Done():
		}
	}
	wait := time.Second
	for ctx.Err() == nil {
		began := time.Now()
		err := l.stay(ctx, tell)
		if errors.Is(err, errSignedOut) {
			tell(linkGone{l})
			return
		}
		if ctx.Err() != nil {
			return
		}
		tell(linkDown{l})
		if time.Since(began) > time.Minute {
			wait = time.Second
		}
		l.log.Debug("not connected", "error", err, "next", wait)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait + rand.N(wait/2+1)):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

// hello comes first on every connection, and again when what it says has changed.
func (l *link) hello() protocol.Up {
	return protocol.Up{Type: protocol.Hello, App: l.app, NoKeys: l.bare(), Tab: l.tab}
}

func (l *link) stay(ctx context.Context, tell func(any)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	dial, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	head := http.Header{"Authorization": {"Bearer " + l.key}}
	l.api.sign(head)
	c, r, err := websocket.Dial(dial, "ws"+strings.TrimPrefix(l.api.base, "http")+"/api/v1/phone", &websocket.DialOptions{
		HTTPClient: &http.Client{Transport: l.api.http.Transport}, HTTPHeader: head, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		if r != nil && r.StatusCode == http.StatusUnauthorized {
			return errSignedOut
		}
		return err
	}
	defer c.CloseNow() //nolint:errcheck // it may be closed already
	c.SetReadLimit(1 << 20)
	out := make(chan protocol.Up, 64)
	out <- l.hello()
	l.mu.Lock()
	l.out = out
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.out = nil
		l.mu.Unlock()
	}()
	tell(linkUp{l})
	go func() {
		defer cancel()
		beat := time.NewTicker(pingEach) // a network that has gone away says nothing, so ask
		defer beat.Stop()
		soon := func(f func(context.Context) error) error {
			ctx, done := context.WithTimeout(ctx, writeIn)
			defer done()
			return f(ctx)
		}
		for {
			var err error
			select {
			case <-ctx.Done():
				return
			case m := <-out:
				var b []byte
				if b, err = json.Marshal(m); err == nil {
					err = soon(func(ctx context.Context) error { return c.Write(ctx, websocket.MessageText, b) })
				}
			case <-beat.C:
				err = soon(c.Ping)
			}
			if err != nil {
				return
			}
		}
	}()
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return err
		}
		var m protocol.Down
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		if m.Type == protocol.Unpaired {
			return errSignedOut
		}
		tell(heard{l, m})
	}
}

// send says one thing to the server, in order. It is false when the server is
// not there.
func (l *link) send(m protocol.Up) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.out == nil {
		return false
	}
	select {
	case l.out <- m:
		return true
	default:
		return false
	}
}
