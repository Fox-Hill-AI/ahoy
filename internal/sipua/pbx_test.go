package sipua

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pion/rtp"
)

const fixture = "../../test/asterisk/asterisk-fixture.sh"

// pbx holds the fixture's KEY=VALUE output (AHOY_AST_SIP, AHOY_AST_TLS, AHOY_AST_CA).
var pbx = map[string]string{}

func ast(args ...string) string {
	b, _ := exec.Command(fixture, args...).CombinedOutput()
	return string(b)
}

// startPBX (re)starts the fixture and records its addresses and pid; the pid changes on a restart.
func startPBX() error {
	out, err := exec.Command(fixture, "start").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	for l := range strings.Lines(string(out)) {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			pbx[k] = v
		}
	}
	return nil
}

func TestMain(m *testing.M) {
	if _, err := os.Stat("/usr/sbin/asterisk"); err != nil {
		fmt.Println("skipped: these tests call a real phone system, so they need the package asterisk")
		os.Exit(0)
	}
	if err := startPBX(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	code := m.Run()
	if os.Getenv("KEEP") == "" {
		ast("stop")
	}
	os.Exit(code)
}

func acct(n string) *Account {
	return &Account{Server: pbx["AHOY_AST_SIP"], User: n, Password: "secret" + n, Display: "Ahoy " + n}
}

func newEP(t *testing.T, cfg Config) *Endpoint {
	t.Helper()
	if cfg.Listen == "" {
		cfg.Listen = "127.0.0.1:0"
	}
	cfg.Name = "Ahoy-test"
	if !testing.Verbose() {
		cfg.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	e, err := NewEndpoint(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}

func register(t *testing.T, e *Endpoint, a *Account) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan RegState, 10)
	gone := make(chan struct{})
	go func() { e.Register(ctx, a, func(s RegState) { ch <- s }); close(gone) }()
	t.Cleanup(func() { cancel(); <-gone })
	select {
	case s := <-ch:
		if !s.OK {
			t.Fatalf("register: %+v", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("register timed out")
	}
}

// ear records received payload.
type ear struct {
	mu sync.Mutex
	b  []byte
}

func (r *ear) hook(m *Media) {
	m.OnRTP(func(p *rtp.Packet) { r.mu.Lock(); r.b = append(r.b, p.Payload...); r.mu.Unlock() })
}
func (r *ear) last(n int) []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]byte(nil), r.b[max(0, len(r.b)-n):]...)
}
func (r *ear) size() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.b) }
func (r *ear) reset()    { r.mu.Lock(); r.b = nil; r.mu.Unlock() }

func play(c *Call, hz float64) (stop func()) {
	q := make(chan struct{})
	next := Tone(hz, 8000)
	go func() {
		t := time.NewTicker(20 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-q:
				return
			case <-c.Done():
				return
			case <-t.C:
				c.Media.WritePayload(next())
			}
		}
	}()
	return func() { close(q) }
}

func wantTone(t *testing.T, r *ear, hz float64) {
	t.Helper()
	b := r.last(4000)
	if g := Goertzel(b, hz); len(b) < 4000 || g < 0.9 {
		t.Fatalf("tone %v Hz: %d bytes, share %.3f", hz, len(b), g)
	} else {
		t.Logf("tone %v Hz: share %.4f of %d bytes", hz, g, len(b))
	}
}

func ctxT(t *testing.T, d time.Duration) context.Context {
	c, f := context.WithTimeout(context.Background(), d)
	t.Cleanup(f)
	return c
}

func dial(t *testing.T, e *Endpoint, a *Account, to string) (*Call, *ear) {
	t.Helper()
	r := &ear{}
	c, err := e.Dial(ctxT(t, 10*time.Second), a, to, DialOptions{OnMedia: r.hook})
	if err != nil {
		t.Fatal(err)
	}
	return c, r
}

func waitDone(t *testing.T, c *Call, d time.Duration) error {
	t.Helper()
	select {
	case <-c.Done():
		return c.Err()
	case <-time.After(d):
		t.Fatal("call did not end")
		return nil
	}
}

func channels() string { return strings.TrimSpace(ast("cli", "core show channels count")) }

func noChannels(t *testing.T) {
	t.Helper()
	for range 40 {
		if strings.Contains(channels(), "0 active channels") {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("PBX still has a call: %s", channels())
}

func TestRegisterRefreshUnregister(t *testing.T) {
	e := newEP(t, Config{})
	a := acct("101")
	a.Expires = 6 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan RegState, 10)
	gone := make(chan struct{})
	go func() { e.Register(ctx, a, func(s RegState) { ch <- s }); close(gone) }()
	for i := range 3 {
		select {
		case s := <-ch:
			t.Logf("%d: %+v", i, s)
			if !s.OK {
				t.Fatal(s.Err)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("no refresh")
		}
	}
	out := ast("cli", "pjsip show contacts")
	if !strings.Contains(out, "Avail") { // the PBX's OPTIONS ping was answered by us
		t.Fatal(out)
	}
	t.Log(out)
	cancel()
	<-gone
	if out := ast("cli", "pjsip show contacts"); !strings.Contains(out, "No objects found") {
		t.Fatal("still registered: ", out)
	}
}

func TestRegisterWrongPasswordAndAuthUser(t *testing.T) {
	e := newEP(t, Config{})
	bad := acct("101")
	bad.Password = "nope"
	got := make(chan RegState, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go e.Register(ctx, bad, func(s RegState) { got <- s })
	if s := <-got; !errors.Is(s.Err, ErrBadCredentials) {
		t.Fatalf("%+v", s)
	}
	a := acct("102")
	a.AuthUser = "auth-102"
	register(t, e, a)
}

func TestOutboundEcho(t *testing.T) {
	e := newEP(t, Config{})
	t0 := time.Now()
	c, r := dial(t, e, acct("101"), "600")
	t.Logf("answered after %v, media to %s", time.Since(t0), c.Media.Remote())
	play(c, 1000)
	time.Sleep(1500 * time.Millisecond)
	wantTone(t, r, 1000)
	c.Hangup()
	if err := waitDone(t, c, time.Second); err != nil {
		t.Fatal(err)
	}
	noChannels(t)
}

func TestPBXToneAndRemoteHangup(t *testing.T) {
	e := newEP(t, Config{})
	c, r := dial(t, e, acct("101"), "607")
	time.Sleep(900 * time.Millisecond)
	wantTone(t, r, 440)
	if err := waitDone(t, c, 3*time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestInbound(t *testing.T) {
	calls := make(chan *Call, 1)
	e := newEP(t, Config{OnCall: func(c *Call) { calls <- c }})
	a := acct("101")
	register(t, e, a)
	ast("ring", "101", "600")
	c := <-calls
	if !a.Matches(c.Invite) {
		t.Fatalf("request URI %s is not our contact", c.Invite.Recipient.String())
	}
	t.Logf("from %q <%s>\n%s", c.FromName, c.From, c.Invite.Body())
	c.Ring()
	time.Sleep(300 * time.Millisecond)
	r := &ear{}
	r.hook(c.Media)
	if err := c.Answer(); err != nil {
		t.Fatal(err)
	}
	play(c, 700)
	time.Sleep(1500 * time.Millisecond)
	wantTone(t, r, 700)
	c.Hangup()
	noChannels(t)
}

func TestInboundCallerGivesUpAndReject(t *testing.T) {
	calls := make(chan *Call, 1)
	e := newEP(t, Config{OnCall: func(c *Call) { calls <- c }})
	register(t, e, acct("102auth"[:3]).withAuth("auth-102"))
	caller := newEP(t, Config{})
	ctx, cancel := context.WithCancel(context.Background())
	res := make(chan error, 1)
	codes := make(chan int, 10)
	go func() {
		_, err := caller.Dial(ctx, acct("101"), "102", DialOptions{OnProgress: func(c int, _ bool) { codes <- c }})
		res <- err
	}()
	c := <-calls
	if c.From != "101" {
		t.Fatal("caller id ", c.From)
	}
	c.Ring()
	if n := <-codes; n != 180 {
		t.Fatal(n)
	}
	cancel()
	if err := <-res; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var ce *CallError
	if err := waitDone(t, c, 2*time.Second); !errors.As(err, &ce) || ce.Code != 487 {
		t.Fatal(err)
	}
	noChannels(t)
	go func() { _, err := caller.Dial(context.Background(), acct("101"), "102", DialOptions{}); res <- err }()
	c = <-calls
	c.Reject(486, "Busy Here")
	if err := <-res; !errors.As(err, &ce) || ce.Code != 486 {
		t.Fatal(err)
	}
	noChannels(t)
}

func (a *Account) withAuth(u string) *Account { a.AuthUser = u; return a }

func TestRefusals(t *testing.T) {
	e := newEP(t, Config{})
	for to, code := range map[string]int{"603": 486, "608": 403, "999": 404} {
		_, err := e.Dial(ctxT(t, 5*time.Second), acct("101"), to, DialOptions{})
		var ce *CallError
		if !errors.As(err, &ce) || ce.Code != code {
			t.Errorf("%s: %v", to, err)
		}
	}
	bad := acct("101")
	bad.Password = "x"
	if _, err := e.Dial(ctxT(t, 5*time.Second), bad, "600", DialOptions{}); !errors.Is(err, ErrBadCredentials) {
		t.Error(err)
	}
}

func TestCancelRinging(t *testing.T) {
	e := newEP(t, Config{})
	ctx, cancel := context.WithCancel(context.Background())
	_, err := e.Dial(ctx, acct("101"), "604", DialOptions{OnProgress: func(code int, early bool) {
		t.Log("progress", code, early)
		time.AfterFunc(300*time.Millisecond, cancel)
	}})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	noChannels(t)
}

func TestEarlyMedia(t *testing.T) {
	e := newEP(t, Config{})
	r := &ear{}
	early := make(chan bool, 5)
	go func() {
		<-early
		time.Sleep(1200 * time.Millisecond)
		early <- Goertzel(r.last(4000), 620) > 0.9
	}()
	c, err := e.Dial(ctxT(t, 10*time.Second), acct("101"), "605", DialOptions{OnMedia: r.hook,
		OnProgress: func(code int, m bool) { t.Log("progress", code, m); early <- m }})
	if err != nil {
		t.Fatal(err)
	}
	if !<-early {
		t.Fatal("no 620 Hz before the answer")
	}
	time.Sleep(time.Second)
	wantTone(t, r, 440)
	c.Hangup()
}

func TestDTMF(t *testing.T) {
	e := newEP(t, Config{})
	var mu sync.Mutex
	got := ""
	c, err := e.Dial(ctxT(t, 10*time.Second), acct("101"), "602", DialOptions{OnMedia: func(m *Media) {
		m.OnDTMF(func(d byte) { mu.Lock(); got += string(d); mu.Unlock() })
	}})
	if err != nil {
		t.Fatal(err)
	}
	waitDone(t, c, 6*time.Second)
	if got != "159#" {
		t.Fatalf("received %q", got)
	}
	c, _ = dial(t, e, acct("101"), "606")
	stop := play(c, 300) // digits must win over running audio
	time.Sleep(200 * time.Millisecond)
	if err := c.SendDTMF(context.Background(), "4*70"); err != nil {
		t.Fatal(err)
	}
	waitDone(t, c, 5*time.Second)
	stop()
	if out := ast("cli", "dialplan show globals"); !strings.Contains(out, "LAST_DTMF=4*70") {
		t.Fatal(out)
	}
}

func TestHoldResume(t *testing.T) {
	e := newEP(t, Config{})
	c, r := dial(t, e, acct("101"), "600")
	play(c, 1000)
	time.Sleep(700 * time.Millisecond)
	wantTone(t, r, 1000)
	if err := c.Hold(ctxT(t, 5*time.Second), true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	r.reset()
	time.Sleep(700 * time.Millisecond)
	if n := r.size(); n != 0 {
		t.Fatalf("heard %d bytes on hold", n)
	}
	if err := c.Hold(ctxT(t, 5*time.Second), false); err != nil {
		t.Fatal(err)
	}
	r.reset()
	time.Sleep(900 * time.Millisecond)
	wantTone(t, r, 1000)
	c.Hangup()
	noChannels(t)
}

func TestPBXReinvitesDirectMedia(t *testing.T) {
	calls := make(chan *Call, 1)
	b := newEP(t, Config{OnCall: func(c *Call) { calls <- c }})
	register(t, b, acct("106"))
	a := newEP(t, Config{})
	res := make(chan *Call, 1)
	ra, rb := &ear{}, &ear{}
	go func() {
		c, err := a.Dial(context.Background(), acct("105"), "106", DialOptions{OnMedia: ra.hook})
		if err != nil {
			t.Error(err)
		}
		res <- c
	}()
	cb := <-calls
	rb.hook(cb.Media)
	if err := cb.Answer(); err != nil {
		t.Fatal(err)
	}
	ca := <-res
	play(ca, 500)
	play(cb, 900)
	time.Sleep(1500 * time.Millisecond)
	want := fmt.Sprintf("127.0.0.1:%d", cb.Media.Port())
	if got := ca.Media.Remote(); got != want {
		t.Fatalf("A sends to %s, want B directly at %s", got, want)
	}
	wantTone(t, ra, 900)
	wantTone(t, rb, 500)
	ca.Hangup()
	waitDone(t, cb, 2*time.Second)
	noChannels(t)
}

func TestTCP(t *testing.T) {
	calls := make(chan *Call, 1)
	e := newEP(t, Config{OnCall: func(c *Call) { calls <- c }})
	a := acct("101")
	a.Transport = "tcp"
	register(t, e, a)
	t.Log(ast("cli", "pjsip show contacts"))
	c, r := dial(t, e, a, "600")
	play(c, 1000)
	time.Sleep(900 * time.Millisecond)
	wantTone(t, r, 1000)
	c.Hangup()
	ast("ring", "101", "601")
	c = <-calls
	r = &ear{}
	r.hook(c.Media)
	if err := c.Answer(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(900 * time.Millisecond)
	wantTone(t, r, 440)
	c.Hangup()
	noChannels(t)
}

func TestTLSWithSRTP(t *testing.T) {
	pem, err := os.ReadFile(pbx["AHOY_AST_CA"])
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem)
	calls := make(chan *Call, 1)
	e := newEP(t, Config{OnCall: func(c *Call) { calls <- c }, TLS: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}})
	a := acct("103")
	a.Server, a.Transport, a.SRTP = pbx["AHOY_AST_TLS"], "tls", true
	register(t, e, a)
	c, r := dial(t, e, a, "600")
	play(c, 1000)
	time.Sleep(900 * time.Millisecond)
	wantTone(t, r, 1000)
	if err := c.Hold(ctxT(t, 5*time.Second), true); err != nil {
		t.Fatal(err)
	}
	if err := c.Hold(ctxT(t, 5*time.Second), false); err != nil {
		t.Fatal(err)
	}
	time.Sleep(900 * time.Millisecond)
	wantTone(t, r, 1000)
	t.Logf("rx %d tx %d dropped %d", c.Media.RxPackets.Load(), c.Media.TxPackets.Load(), c.Media.RxDropped.Load())
	c.Hangup()
	ast("ring", "103", "601")
	c = <-calls
	r = &ear{}
	r.hook(c.Media)
	if err := c.Answer(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(900 * time.Millisecond)
	wantTone(t, r, 440)
	c.Hangup()
	noChannels(t)
	plain := acct("103") // the PBX demands SRTP
	if _, err := e.Dial(ctxT(t, 5*time.Second), plain, "600", DialOptions{}); err == nil {
		t.Fatal("plain RTP accepted")
	} else {
		t.Log("plain RTP refused:", err)
	}
}

func TestSessionTimer(t *testing.T) {
	if testing.Short() {
		t.Skip("takes 170 s")
	}
	calls := make(chan *Call, 1)
	e := newEP(t, Config{SessionExpires: 90 * time.Second, OnCall: func(c *Call) { calls <- c }})
	out, r1 := dial(t, e, acct("101"), "600") // we refresh
	play(out, 1000)
	register(t, e, acct("104"))
	ast("ring", "104", "600") // endpoint 104 has timers=always, 90 s
	in := <-calls
	r2 := &ear{}
	r2.hook(in.Media)
	if err := in.Answer(); err != nil {
		t.Fatal(err)
	}
	play(in, 1000)
	t.Logf("outgoing %+v, incoming %+v (%s)", out.timer, in.timer, in.Invite.GetHeader("Session-Expires").String())
	time.Sleep(105 * time.Second) // longer than the interval
	for i, c := range []*Call{out, in} {
		select {
		case <-c.Done():
			t.Fatal(i, " dropped: ", c.Err())
		default:
		}
		t.Logf("call %d: we refreshed %d times", i, c.Refreshes.Load())
	}
	wantTone(t, r1, 1000)
	wantTone(t, r2, 1000)
	// Now the PBX freezes without a BYE: the call it promised to refresh must end by itself.
	pid := pbx["AHOY_AST_PID"]
	if err := exec.Command("kill", "-STOP", pid).Run(); err != nil {
		t.Fatal("PBX not frozen: ", err)
	}
	defer exec.Command("kill", "-CONT", pid).Run()
	t0 := time.Now()
	err := waitDone(t, in, 80*time.Second)
	t.Logf("frozen PBX noticed after %v: %v", time.Since(t0).Round(time.Second), err)
	err = waitDone(t, out, 60*time.Second)
	t.Logf("our own refreshes gave up after %v: %v", time.Since(t0).Round(time.Second), err)
}
