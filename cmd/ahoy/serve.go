package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"slices"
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
	t := terms{db: db, log: log, at: at, secure: secure, proxy: *proxy, relayHost: *relayHost, relayPort: *relayPort, turns: turns, emergency: *emergency}
	if *turnURL != "" {
		t.more = []protocol.ICEServer{{URLs: []string{*turnURL}, Username: *turnUser, Credential: *turnPass}}
	}
	c, err := found(t)
	if err != nil {
		return err
	}
	token, err := server.SetupToken(db)
	if err != nil {
		c.close()
		return err
	}
	log.Info("Ahoy is running", "version", version, "address", at, "data", *dir)
	if token != "" {
		fmt.Printf("\nWelcome aboard. Open this link to set up your home. It works until somebody uses it:\n\n  %s/#setup=%s\n\n", at, token)
	}
	if strings.HasPrefix(at, "http://") {
		log.Warn("This address is not secure (http), so browsers only allow a microphone on this computer itself. Use --domain, or see docs/install.md")
	}
	go getCertificate(ctx)
	return c.run(ctx, site)
}

// terms are what a server starts with.
type terms struct {
	db            *store.DB
	log           *slog.Logger
	at            string // how phones reach it, such as https://ahoy.example.com
	secure, proxy bool
	relayHost     string
	relayPort     int
	turns         net.Listener         // relay connections that come in over the https port
	more          []protocol.ICEServer // relays somewhere else
	emergency     string
	box           string // the secret of a box that runs its telephones in this same program
	copy          func(ctx context.Context, password string) (string, error)
	update        server.Updater // nil where the box can't update itself
	// near is our address in the home network. It is there when the address phones use leads through a tunnel that only
	// lets https in, so that the relay's own port works at home only.
	near func() netip.Addr
	// nearby is where phones at home reach the server directly, under the same name. May be nil.
	nearby func() string
}

// company is one running server with everything it needs.
type company struct {
	log     *slog.Logger
	s       *server.Server
	way     *ways
	lines   *sipline.Trunk
	made    *made
	handler http.Handler
}

func found(t terms) (*company, error) {
	way, err := findWays(t)
	if err != nil {
		return nil, err
	}
	c := &company{log: t.log, way: way}
	way.more = t.more
	wake, err := pusher(t.db, t.at)
	if err != nil {
		c.close()
		return nil, err
	}
	inside := store.NewSecret()
	c.s = server.New(server.Config{DB: t.db, Inside: inside, Web: web.App(), Version: version, Log: t.log, URL: t.at, Secure: t.secure, BehindProxy: t.proxy, ICE: way.servers, Relay: way.relays(), Push: wake, Box: t.box, Copy: t.copy, Update: t.update, Emergency: strings.FieldsFunc(t.emergency, func(r rune) bool { return r == ',' || r == ' ' })})
	conf := media.Config{Loopback: strings.Contains(t.at, "//localhost")}
	sound, err := media.NewEngine(conf)
	if err != nil {
		c.close()
		return nil, err
	}
	c.lines = sipline.New(sipline.Config{Server: c.s, Media: sound, ICE: way.local, Version: version, Log: t.log})
	c.s.SetTrunk(c.lines)
	c.made = newMade(t, inside, c.s, way, conf)
	c.handler = c.made.before(c.s.Handler())
	return c, nil
}

func (c *company) close() {
	if c.lines != nil {
		c.lines.Close()
	}
	c.way.close()
}

// run serves on every listener until ctx ends, and says goodbye to every phone.
func (c *company) run(ctx context.Context, on ...net.Listener) error {
	defer c.close()
	h := &http.Server{Handler: c.handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10, ErrorLog: slog.NewLogLogger(c.log.Handler(), slog.LevelDebug)}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan struct{})
	going, end := context.WithCancel(context.WithoutCancel(ctx))
	go func() { c.s.Run(going); close(done) }()
	inner := newDoor()
	go func() {
		defer end() // the server goes last, so that it hears about the calls that end here
		if err := c.made.run(ctx, inner); ctx.Err() == nil {
			c.log.Error("homemade phones don't work until Ahoy starts again", "error", err)
			<-ctx.Done()
		}
	}()
	failed := make(chan error, len(on)+1)
	for _, l := range append(slices.Clip(on), inner) {
		go func() { failed <- h.Serve(l) }()
	}
	var err error
	select {
	case err = <-failed:
		stop()
	case <-ctx.Done():
	}
	<-done // every phone heard goodbye
	c.lines.Close()
	bye, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return errors.Join(err, h.Shutdown(bye))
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
