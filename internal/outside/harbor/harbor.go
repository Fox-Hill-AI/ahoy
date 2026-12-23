// Package harbor is a small Tailscale for tests, in one process: Tailscale's own test server, and one computer that
// stands for their public entrance.
package harbor

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/net/netns"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/logger"

	"github.com/Fox-Hill-AI/ahoy/internal/outside"
)

// Name is the address the first box called ahoy gets here.
const Name = "ahoy.tail-scale.ts.net"

// FunnelPage is where this Tailscale sends people to allow the address.
const FunnelPage = "https://login.tailscale.com/f/funnel?node=x"

// From is where visitors from outside seem to be.
const From = "203.0.113.7:1234"

// Harbor is one small Tailscale, with one box in it.
type Harbor struct {
	t     *testing.T
	ctl   *testcontrol.Server
	edge  *tsnet.Server
	certs atomic.Int32
	lc    atomic.Pointer[local.Client]
	// Open says whether the outside works.
	Open atomic.Bool
}

// New starts one, which ends with the test.
func New(t *testing.T) *Harbor {
	netns.SetEnabled(false)
	h := &Harbor{t: t}
	h.Open.Store(true)
	h.ctl = &testcontrol.Server{
		DERPMap:        integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1"),
		DNSConfig:      &tailcfg.DNSConfig{Proxied: true},
		MagicDNSDomain: "tail-scale.ts.net",
		TailnetID:      "home",
		// A new account allows nothing of what we need.
		DefaultNodeCapabilities: &tailcfg.NodeCapMap{},
		Logf:                    logger.Discard,
	}
	h.ctl.HTTPTestServer = httptest.NewUnstartedServer(h.ctl)
	h.ctl.HTTPTestServer.Start()
	t.Cleanup(h.ctl.HTTPTestServer.Close)
	h.edge = &tsnet.Server{Dir: filepath.Join(t.TempDir(), "edge"), ControlURL: h.ctl.HTTPTestServer.URL, Hostname: "edge", Logf: logger.Discard, UserLogf: logger.Discard}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	st, err := h.edge.Up(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.edge.Close() })
	h.ctl.SetUnsignedPeerAPIOnly(st.Self.PublicKey, true)
	h.ctl.RequireAuth = true // everybody after this has to sign in
	return h
}

// Pretend is what a box needs to use this Tailscale. The first certificate always fails.
func (h *Harbor) Pretend() outside.Pretend {
	return outside.Pretend{
		Control: h.ctl.HTTPTestServer.URL, Second: 20 * time.Millisecond,
		Cert: func(_ context.Context, lc *local.Client, name string) (func(*tls.ClientHelloInfo) (*tls.Certificate, error), error) {
			h.lc.Store(lc)
			if h.certs.Add(1) == 1 {
				return nil, errors.New("no certificate yet")
			}
			c := certificate(h.t, name)
			return func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return c, nil }, nil
		},
		Allow: func(_ context.Context, lc *local.Client) (string, error) {
			h.lc.Store(lc)
			return FunnelPage, nil
		},
		Look: func(ctx context.Context, name string) error {
			if !h.Open.Load() {
				return errors.New("nobody there")
			}
			got, err := h.Get(ctx, name, "/healthz")
			if err == nil && got != "ok\n" {
				err = fmt.Errorf("the box says %q", got)
			}
			return err
		},
	}
}

// SignIn does what a grown-up does on the page at Tailscale.
func (h *Harbor) SignIn(url string) {
	h.t.Helper()
	if !h.ctl.CompleteAuth(url) {
		h.t.Fatalf("Tailscale doesn't know the page %q", url)
	}
}

// Allow says yes to the address. The test server knows a box by its key, which is another one after each sign-in.
func (h *Harbor) Allow() {
	h.t.Helper()
	st, err := h.lc.Load().StatusWithoutPeers(h.t.Context())
	if err != nil {
		h.t.Fatal(err)
	}
	h.ctl.SetNodeCapMap(st.Self.PublicKey, tailcfg.NodeCapMap{
		nodecap.HTTPS:  nil,
		nodecap.Funnel: nil,
		"https://tailscale.com/cap/funnel-ports?ports=443,8443,10000": nil,
	})
}

// Dial connects to a box the way a phone somewhere else does, through Tailscale's public entrance.
func (h *Harbor) Dial(ctx context.Context, name string) (net.Conn, error) {
	st, err := h.lc.Load().StatusWithoutPeers(ctx)
	if err != nil {
		return nil, err
	}
	api, err := url.Parse(st.Self.PeerAPIURL[1])
	if err != nil {
		return nil, err
	}
	c, err := h.edge.Dial(ctx, "tcp", api.Host)
	if err != nil {
		return nil, err
	}
	r, _ := http.NewRequest(http.MethodPost, "/v0/ingress", nil)
	r.Host = api.Host
	r.Header.Set("Tailscale-Ingress-Src", From)
	r.Header.Set("Tailscale-Ingress-Target", name+":443")
	if err := r.Write(c); err != nil {
		c.Close()
		return nil, err
	}
	br := bufio.NewReader(c)
	res, err := http.ReadResponse(br, r)
	if err != nil {
		c.Close()
		return nil, err
	}
	if res.StatusCode != http.StatusSwitchingProtocols {
		c.Close()
		return nil, fmt.Errorf("the entrance says %s", res.Status)
	}
	return started{c, br}, nil
}

// Client is a browser somewhere else, for which every address is the box.
func (h *Harbor) Client(name string) *http.Client {
	return &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true, ServerName: name},
		DialContext:     func(ctx context.Context, _, _ string) (net.Conn, error) { return h.Dial(ctx, name) },
	}}
}

// Get reads one page of a box from outside.
func (h *Harbor) Get(ctx context.Context, name, path string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+name+path, nil)
	if err != nil {
		return "", err
	}
	c := h.Client(name)
	defer c.CloseIdleConnections()
	res, err := c.Do(r)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	got, err := io.ReadAll(res.Body)
	return string(got), err
}

// started is a connection of which somebody has read a little already.
type started struct {
	net.Conn
	r *bufio.Reader
}

func (c started) Read(b []byte) (int, error) { return c.r.Read(b) }

func certificate(t *testing.T, name string) *tls.Certificate {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: k}
}
