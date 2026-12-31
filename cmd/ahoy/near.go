package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/outside"
)

// The address of a box leads through the internet, even for a phone that sits right next to it. A homemade phone sends
// its sound along that way, and people would hear the detour. So the box also answers on the home network, with the
// same certificate: the phone can check that it really is its own Ahoy, in whatever network it is.

const nearPort = "443"

// shore is where the box answers phones at home.
type shore struct {
	at   netip.Addr
	name string
	door *door // of the server that runs now
}

func (b *box) shore() (shore, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return shore{b.us.Addr(), b.kept.Name, b.door}, b.us.IsValid() && b.kept.Name != "" && b.door != nil && b.cert != nil
}

func (b *box) near(ctx context.Context, s shore) error {
	port := cmp.Or(b.quay, nearPort)
	cert := func(h *tls.ClientHelloInfo) (*tls.Certificate, error) { // it may have been renewed
		b.mu.Lock()
		get := b.cert
		b.mu.Unlock()
		return get(h)
	}
	var ln net.Listener
	for level := slog.LevelWarn; ln == nil; level = slog.LevelDebug { // once is enough
		var err error
		if ln, err = net.Listen("tcp", net.JoinHostPort(s.at.String(), port)); err != nil {
			b.log.Log(ctx, level, "homemade phones at home take the way through the internet, because this port isn't free", "port", port, "error", err)
			if pause(ctx, time.Minute); ctx.Err() != nil {
				return nil
			}
		}
	}
	tell := func(at string) { b.mu.Lock(); b.nearby = at; b.mu.Unlock() }
	tell(ln.Addr().String())
	defer tell("")
	s.door.open(tls.NewListener(ln, &tls.Config{GetCertificate: cert, MinVersion: tls.VersionTLS12, NextProtos: outside.Protocols()}))
	<-ctx.Done()
	return ln.Close()
}

func (b *box) isNearby() string { b.mu.Lock(); defer b.mu.Unlock(); return b.nearby }

// madeHere lets homemade phones on the home network tie their string to the box's own page, at an address that needs no
// certificate. That is easy for whoever builds one.
func (b *box) madeHere(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		c := b.now
		b.mu.Unlock()
		// A page from elsewhere could pretend that its name leads here. Browsers always say which page asks, and chips don't.
		host, _, _ := strings.Cut(r.Host, ":")
		if r.URL.Path == linePath && c != nil && (r.Header.Get("Origin") == "" || b.isUs(host)) {
			c.made.x.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
