package ata

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"time"
)

// Cable is the private link between the box and its adapter. Serve gives the adapter an address and all its settings,
// so nobody has to type anything into it.
type Cable struct {
	// Interface is the network port the adapter is plugged into, for example "eth0". Without it, Serve only offers the
	// settings at our address: this is for an adapter on the home network, where the router gives out the addresses and
	// a person has to tell the adapter where we are.
	Interface string
	Net       netip.Prefix   // our address and the size of the network, for example 10.77.0.1/24
	SIP       netip.AddrPort // where the Box is
	Store     *Store
	Phone     Phone
	Where     func(mac string) netip.Addr // Box.Where
	Zone      func() *time.Location       // the family's time zone, see Settings
	Log       *slog.Logger
	// Trouble is told when another network is on the cable, and called with "" when that is over. It may be nil.
	Trouble func(why string)

	other netip.Addr // whoever else gives out addresses on the cable
}

// Serve runs until ctx ends. It needs the right to use the ports 67, 80 and 443, and it takes them on this one
// interface only: a second DHCP server on the home network would break it. For the same reason it says nothing while
// somebody else gives out addresses there, and needs the right to look for that (CAP_NET_RAW). A port that isn't there
// yet, or goes away for a while, is waited for.
func (c *Cable) Serve(ctx context.Context) error {
	log := c.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	told := ""
	for {
		err := c.serve(ctx, log)
		var gone *net.OpError
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, e := net.InterfaceByName(c.Interface); c.Interface == "" || !errors.Is(err, errGone) && !(errors.As(err, &gone) && e != nil) {
			return err
		}
		if s := err.Error(); s != told {
			told = s
			log.Error("waiting for the network port", "err", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// Settings gives the adapters their settings. For an adapter on the home network it can also go in front of another web
// server at our address, with Before. Then Serve isn't needed.
func (c *Cable) Settings() *Settings {
	return &Settings{Store: c.Store, SIP: c.SIP, Host: c.Net.Addr().String(), From: c.Net.Masked(), Shared: c.Interface == "",
		Phone: c.Phone, Where: c.Where, Zone: c.Zone, Log: c.Log}
}

// errGone is in every error that only means "not now".
var errGone = errors.New("the network port has gone")

func (c *Cable) serve(ctx context.Context, log *slog.Logger) error {
	us := c.Net.Addr().String()
	cert, err := ownCertificate(c.Net.Addr())
	if err != nil {
		return err
	}
	web := &http.Server{
		Handler:     c.Settings(),
		TLSConfig:   &tls.Config{Certificates: []tls.Certificate{cert}},
		ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 10 * time.Second,
		MaxHeaderBytes: 8 << 10, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelDebug),
	}
	web.Protocols = new(http.Protocols)
	web.Protocols.SetHTTP1(true) // adapters know nothing newer
	defer web.Close()
	var lc net.ListenConfig
	if c.Interface != "" {
		lc.Control = onlyOn(c.Interface)
	}
	plain, err := lc.Listen(ctx, "tcp4", us+":80")
	if err != nil {
		return err
	}
	defer plain.Close()
	ends := make(chan error, 4)
	if c.Interface != "" {
		pc, err := lc.ListenPacket(ctx, "udp4", ":67")
		if err != nil {
			return err
		}
		defer pc.Close()
		safe, err := lc.Listen(ctx, "tcp4", us+":443")
		if err != nil {
			return err
		}
		defer safe.Close()
		t := &leases{net: c.Net, config: "http://" + us, by: map[[6]byte]lease{}, log: log}
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		go func() { ends <- guard(ctx, c.Interface, c.watch(t, log)) }()
		go func() { ends <- serveDHCP(pc, t, log) }()
		go func() { ends <- web.ServeTLS(safe, "", "") }() // a new V2 may ask this way first
	}
	go func() { ends <- web.Serve(plain) }()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-ends:
		return err
	}
}

// watch turns what the guard sees into who gets addresses.
func (c *Cable) watch(t *leases, log *slog.Logger) func(bool, netip.Addr) {
	return func(alone bool, other netip.Addr) {
		t.alone.Store(alone)
		if !alone && !other.IsValid() || other == c.other {
			return // still looking, or nothing new
		}
		c.other = other
		why := ""
		if other.IsValid() {
			why = "another network is on the adapter's cable"
			log.Error(why+": this port is only for the phone adapter, nothing is given out until that is unplugged", "port", c.Interface, "router", other)
		} else {
			log.Info("the other network is gone from the adapter's cable", "port", c.Interface)
		}
		if c.Trouble != nil {
			c.Trouble(why)
		}
	}
}

// ownCertificate is made new at each start. Nobody can check it, but the cable has only two ends.
func ownCertificate(ip netip.Addr) (tls.Certificate, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return tls.Certificate{}, err
	}
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 100))
	if err != nil {
		return tls.Certificate{}, err
	}
	// The box may not know the time yet, and the adapter never does, so this is valid nearly always.
	t := &x509.Certificate{SerialNumber: n, Subject: pkix.Name{CommonName: ip.String()}, IPAddresses: []net.IP{ip.AsSlice()},
		NotBefore: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2049, 1, 1, 0, 0, 0, 0, time.UTC),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}
