package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/caddyserver/certmagic"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/relay"
	"github.com/Fox-Hill-AI/ahoy/internal/server"
	"github.com/Fox-Hill-AI/ahoy/internal/sipline"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
	"github.com/Fox-Hill-AI/ahoy/web"
)

func serve(ctx context.Context, args []string) error {
	f := newFlags("serve", "Runs the server. Phones need a secure address (https) before they may use a microphone,\nso give it a name with --domain, or put it behind a web server you already have.")
	dir := f.data()
	domain := f.String("domain", "", "the `name` of this server, such as ahoy.example.com. Gets its own certificate; port 443 must reach this computer")
	listen := f.String("listen", "", "`address` to listen on (default :443 with a certificate, 127.0.0.1:8080 behind a proxy, otherwise :8080)")
	cert := f.String("cert", "", "your own certificate `file`, instead of --domain")
	key := f.String("key", "", "the `file` with its key")
	proxy := f.Bool("behind-proxy", false, "another web server on this computer handles https and passes requests on")
	public := f.String("url", "", "the `address` phones use, when Ahoy can't work it out")
	emergency := f.String("emergency", "911", "`numbers` that are emergency calls where you live, with commas. Ahoy refuses them and says to use another phone")
	relayPort := f.Int("relay-port", 3478, "UDP `port` that helps calls find a way between two networks. Forward it on your router too. 0 switches it off")
	relayHost := f.String("relay-host", "", "a `name` or address that leads to this port, when the one in --url leads somewhere else first, such as into a tunnel")
	turnURL := f.String("turn", "", "a relay of your own somewhere else, as a TURN `address` such as turn:relay.example.com:3478")
	turnUser := f.String("turn-user", "", "the `name` to use there")
	turnPass := f.String("turn-password", "", "the `password` to use there")
	acme := f.String("acme", certmagic.LetsEncryptProductionCA, "`address` of the certificate authority for --domain")
	debug := f.Bool("debug", false, "say more in the log")
	if err := f.parse(args); err != nil {
		return err
	}
	if f.NArg() > 0 {
		return fmt.Errorf("%q is not a setting", f.Arg(0))
	}
	secure := *domain != "" || *cert != ""
	switch {
	case (*cert == "") != (*key == ""):
		return errors.New("--cert and --key go together")
	case *domain != "" && *cert != "":
		return errors.New("choose --domain or --cert, not both")
	case secure && *proxy:
		return errors.New("behind a proxy, the proxy has the certificate: leave out --domain and --cert, and give --url")
	case *proxy && *public == "":
		return errors.New("--behind-proxy also needs --url, such as --url https://ahoy.example.com")
	}
	if *listen == "" {
		switch {
		case secure:
			*listen = ":443"
		case *proxy:
			*listen = "127.0.0.1:8080"
		default:
			*listen = ":8080"
		}
	}
	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	db, err := open(*dir, true)
	if err != nil {
		return err
	}
	defer db.Close()

	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	at, err := address(*public, *domain, ln.Addr().(*net.TCPAddr).Port, *cert != "")
	if err != nil {
		return err
	}
	if err := db.Do(func(tx *store.Tx) error { return tx.Set("url", []byte(at)) }); err != nil {
		return err
	}
	site := ln
	var turns net.Listener // relay connections that come in over the https port
	getCertificate := func(context.Context) {}
	if secure {
		var conf *tls.Config
		if *domain != "" {
			conf, getCertificate = ownCertificate(log, *dir, *domain, *acme)
			go toHTTPS(ctx, log, at)
		} else if conf, err = givenCertificate(*cert, *key); err != nil {
			return err
		}
		site, turns = relay.Split(ln, conf)
	}
	way, err := findWays(log, at, *relayHost, *relayPort, turns)
	if err != nil {
		return err
	}
	defer way.close()
	if *turnURL != "" {
		way.more = []protocol.ICEServer{{URLs: []string{*turnURL}, Username: *turnUser, Credential: *turnPass}}
	}
	wake, err := pusher(db, at)
	if err != nil {
		return err
	}

	s := server.New(server.Config{DB: db, Web: web.App(), Version: version, Log: log, URL: at, Secure: secure, BehindProxy: *proxy, ICE: way.servers, Relay: way.relays(), Push: wake, Emergency: strings.FieldsFunc(*emergency, func(r rune) bool { return r == ',' || r == ' ' })})
	sound, err := media.NewEngine(media.Config{Loopback: strings.Contains(at, "//localhost")})
	if err != nil {
		return err
	}
	lines := sipline.New(sipline.Config{Server: s, Media: sound, ICE: way.local, Version: version, Log: log})
	s.SetTrunk(lines)
	defer lines.Close()
	h := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelDebug)}

	token, err := server.SetupToken(db)
	if err != nil {
		return err
	}
	log.Info("Ahoy is running", "version", version, "address", at, "data", *dir)
	if token != "" {
		fmt.Printf("\nWelcome aboard. Open this link to set up your home. It works until somebody uses it:\n\n  %s/#setup=%s\n\n", at, token)
	}
	if strings.HasPrefix(at, "http://") {
		log.Warn("This address is not secure (http), so browsers only allow a microphone on this computer itself. Use --domain, or see docs/install.md")
	}

	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	failed := make(chan error, 1)
	go func() { failed <- h.Serve(site) }()
	go getCertificate(ctx)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	<-done // every phone heard goodbye
	lines.Close()
	bye, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return h.Shutdown(bye)
}

// address is how phones reach the server.
func address(public, domain string, port int, secure bool) (string, error) {
	if public != "" {
		u, err := url.Parse(public)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || strings.Trim(u.Path, "/") != "" {
			return "", fmt.Errorf("--url must look like https://ahoy.example.com, not %q", public)
		}
		return u.Scheme + "://" + u.Host, nil
	}
	scheme, host, usual := "http", "localhost", 80
	if domain != "" {
		host = domain
	}
	if domain != "" || secure {
		scheme, usual = "https", 443
	}
	if port != usual {
		host = net.JoinHostPort(host, fmt.Sprint(port))
	}
	return scheme + "://" + host, nil
}
