package main

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/caddyserver/certmagic"
	"go.uber.org/zap"
)

// protocols are what a client may ask for on the https port: the website, and
// the relay.
var protocols = []string{"http/1.1", "stun.turn"}

// ownCertificate gets a free certificate for name from Let's Encrypt and renews
// it. Everything happens on port 443. It returns at once; start does the work
// once the port is open.
func ownCertificate(log *slog.Logger, dir, name, directory string) (conf *tls.Config, start func(context.Context)) {
	var m *certmagic.Config
	cache := certmagic.NewCache(certmagic.CacheOptions{
		GetConfigForCert: func(certmagic.Certificate) (*certmagic.Config, error) { return m, nil },
		Logger:           zap.NewNop(),
	})
	m = certmagic.New(cache, certmagic.Config{
		Storage: &certmagic.FileStorage{Path: filepath.Join(dir, "certificates")},
		Logger:  zap.NewNop(),
		OnEvent: func(_ context.Context, what string, data map[string]any) error {
			switch what {
			case "cert_obtained":
				log.Info("this server has a certificate", "name", name)
			case "cert_failed":
				log.Error("no certificate yet. Port 443 of this name must reach this computer. Trying again soon", "name", name, "error", data["error"])
			}
			return nil
		},
	})
	m.Issuers = []certmagic.Issuer{certmagic.NewACMEIssuer(m, certmagic.ACMEIssuer{CA: directory, Agreed: true, DisableHTTPChallenge: true, Logger: zap.NewNop()})}
	conf = m.TLSConfig()
	conf.MinVersion = tls.VersionTLS12
	conf.NextProtos = append(protocols, conf.NextProtos...) // certmagic adds its own for the check by Let's Encrypt
	return conf, func(ctx context.Context) {
		if err := m.ManageAsync(ctx, []string{name}); err != nil {
			log.Error("no certificate", "name", name, "error", err)
		}
	}
}

// givenCertificate reads certificate files, and reads them again when they change.
func givenCertificate(cert, key string) (*tls.Config, error) {
	var (
		mu     sync.Mutex
		now    *tls.Certificate
		stamp  time.Time
		looked time.Time
	)
	load := func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		mu.Lock()
		defer mu.Unlock()
		if time.Since(looked) < time.Minute {
			return now, nil
		}
		looked = time.Now()
		info, err := os.Stat(cert)
		if err != nil || info.ModTime().Equal(stamp) {
			return now, nil
		}
		c, err := tls.LoadX509KeyPair(cert, key)
		if err != nil {
			if now == nil {
				return nil, err
			}
			return now, nil // half written: keep the old one, look again in a minute
		}
		now, stamp = &c, info.ModTime()
		return now, nil
	}
	if c, err := load(nil); err != nil {
		return nil, err
	} else if c == nil {
		return nil, errors.New("can't read the certificate " + cert)
	}
	return &tls.Config{GetCertificate: load, MinVersion: tls.VersionTLS12, NextProtos: protocols}, nil
}

// toHTTPS sends visitors of the plain address on to the secure one, when port 80
// can be had. Ahoy works without it.
func toHTTPS(ctx context.Context, log *slog.Logger, at string) {
	ln, err := net.Listen("tcp", ":80")
	if err != nil {
		log.Debug("no redirect from port 80", "error", err)
		return
	}
	h := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, at+r.URL.EscapedPath(), http.StatusMovedPermanently)
	})}
	go func() { _ = h.Serve(ln) }()
	<-ctx.Done()
	_ = h.Close()
}
