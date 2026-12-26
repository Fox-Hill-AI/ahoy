// Package push wakes browsers that are closed. It sends RFC 8030 pushes with
// RFC 8291 encryption and RFC 8292 (VAPID) authorization. The push service of
// the browser's maker carries them, and can't read them.
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var b64 = base64.RawURLEncoding

// Subscription is PushSubscription.toJSON().
type Subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// MaxPayload is the largest plaintext that fits one 4096-byte push body.
const MaxPayload = 4096 - 86 - 16 - 1

// ErrGone means the subscription is dead (404/410): delete it.
var ErrGone = errors.New("push: subscription gone")

// StatusError is any other non-2xx answer; RetryAfter is set for 429/503.
type StatusError struct {
	Code       int
	RetryAfter string
	Body       string
}

func (e *StatusError) Error() string { return fmt.Sprintf("push: %d %s", e.Code, e.Body) }

// Encrypt builds the aes128gcm body for one push message.
func Encrypt(plain []byte, s *Subscription) ([]byte, error) {
	eph, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	rand.Read(salt) // never fails since Go 1.24
	return encrypt(plain, s, eph, salt)
}

func encrypt(plain []byte, s *Subscription, eph *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(plain) > MaxPayload {
		return nil, fmt.Errorf("push: payload %d > %d bytes", len(plain), MaxPayload)
	}
	uaRaw, err := b64.DecodeString(strings.TrimRight(s.Keys.P256dh, "="))
	if err != nil {
		return nil, fmt.Errorf("push: p256dh: %w", err)
	}
	auth, err := b64.DecodeString(strings.TrimRight(s.Keys.Auth, "="))
	if err != nil || len(auth) != 16 {
		return nil, errors.New("push: bad auth secret")
	}
	ua, err := ecdh.P256().NewPublicKey(uaRaw) // rejects points off the curve
	if err != nil {
		return nil, fmt.Errorf("push: p256dh: %w", err)
	}
	secret, err := eph.ECDH(ua)
	if err != nil {
		return nil, err
	}
	as := eph.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, secret, auth, "WebPush: info\x00"+string(uaRaw)+string(as), 32)
	if err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := append([]byte{}, salt...)
	out = binary.BigEndian.AppendUint32(out, 4096)
	out = append(out, byte(len(as)))
	out = append(out, as...)
	return gcm.Seal(out, nonce, append(bytes.Clone(plain), 2), nil), nil // 2 = last record
}

// Sender holds the server's VAPID identity. Safe for concurrent use.
type Sender struct {
	key    *ecdsa.PrivateKey
	pub    string // applicationServerKey for pushManager.subscribe
	sub    string // "https://..." or "mailto:..."
	Client *http.Client

	mu   sync.Mutex
	toks map[string]token
}

type token struct {
	auth string
	exp  time.Time
}

// NewKey returns a fresh private key, base64url, to store once per server.
func NewKey() (string, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", err
	}
	raw, err := k.Bytes()
	return b64.EncodeToString(raw), err
}

// New loads a key made by NewKey. subject must be a mailto: or https: URL.
func New(privB64, subject string) (*Sender, error) {
	if !strings.HasPrefix(subject, "mailto:") && !strings.HasPrefix(subject, "https://") {
		return nil, errors.New("push: subject must be mailto: or https:")
	}
	raw, err := b64.DecodeString(privB64)
	if err != nil {
		return nil, err
	}
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, err
	}
	pub, err := k.PublicKey.Bytes()
	if err != nil {
		return nil, err
	}
	return &Sender{key: k, pub: b64.EncodeToString(pub), sub: subject,
		Client: &http.Client{Timeout: 10 * time.Second, Transport: outside(), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, toks: map[string]token{}}, nil
}

// outside reaches only public addresses on the usual https port. A browser says
// where its pushes go, so a stolen phone could otherwise make this server knock
// on doors inside the home.
func outside() *http.Transport {
	d := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		a, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		if ip := a.Addr().Unmap(); a.Port() != 443 || !ip.IsGlobalUnicast() || ip.IsPrivate() || shared.Contains(ip) {
			return fmt.Errorf("push: %s is not a public https address", address)
		}
		return nil
	}}
	return &http.Transport{DialContext: d.DialContext, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 5 * time.Second, IdleConnTimeout: time.Minute, MaxIdleConns: 10}
}

var shared = netip.MustParsePrefix("100.64.0.0/10") // carrier NAT, and Tailscale

// PublicKey is the applicationServerKey the web app passes to subscribe().
func (s *Sender) PublicKey() string { return s.pub }

// authorization returns a cached VAPID header; Apple asks for one JWT per hour at most.
func (s *Sender) authorization(endpoint string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", errors.New("push: endpoint must be https")
	}
	aud := u.Scheme + "://" + u.Host
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.toks[aud]; ok && now.Before(t.exp.Add(-2*time.Hour)) {
		return t.auth, nil
	}
	exp := now.Add(12 * time.Hour)
	claims, err := json.Marshal(map[string]any{"aud": aud, "exp": exp.Unix(), "sub": s.sub})
	if err != nil {
		return "", err
	}
	msg := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	h := sha256.Sum256([]byte(msg))
	r, sv, err := ecdsa.Sign(rand.Reader, s.key, h[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	sv.FillBytes(sig[32:])
	if len(s.toks) > 100 { // there are only a handful of real push services
		clear(s.toks)
	}
	t := token{"vapid t=" + msg + "." + b64.EncodeToString(sig) + ", k=" + s.pub, exp}
	s.toks[aud] = t
	return t.auth, nil
}

// Send posts one push. topic (max 32 base64url characters) replaces an undelivered push with the same topic.
func (s *Sender) Send(ctx context.Context, sub *Subscription, payload []byte, ttl time.Duration, topic string) error {
	body, err := Encrypt(payload, sub)
	if err != nil {
		return err
	}
	auth, err := s.authorization(sub.Endpoint, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(ttl.Seconds())))
	req.Header.Set("Urgency", "high")
	if topic != "" {
		req.Header.Set("Topic", topic)
	}
	res, err := s.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
	switch {
	case res.StatusCode/100 == 2:
		return nil
	case res.StatusCode == 404 || res.StatusCode == 410:
		return ErrGone
	}
	return &StatusError{res.StatusCode, res.Header.Get("Retry-After"), strings.TrimSpace(string(b))}
}
