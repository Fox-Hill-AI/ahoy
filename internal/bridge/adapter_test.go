package bridge

import (
	"bytes"
	"context"
	"log/slog"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/pion/rtp"

	"github.com/Fox-Hill-AI/ahoy/internal/ata"
	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/sipua"
	"github.com/Fox-Hill-AI/ahoy/line/simline"
)

// adapter plays the phone adapter in front of an old telephone: it signs in to
// the box, calls it when the handset goes up, and rings when the box calls.
type adapter struct {
	t    *testing.T
	ep   *sipua.Endpoint
	acct *sipua.Account
	ring chan *sipua.Call
	stop func()

	mu   sync.Mutex
	ear  []byte
	call *sipua.Call
}

func (a *adapter) up(c *sipua.Call, hum []byte) {
	a.mu.Lock()
	a.call, a.ear = c, nil
	a.mu.Unlock()
	go func() {
		for i := 0; ; i = (i + media.Frame) % len(hum) {
			select {
			case <-c.Done():
				return
			case <-time.After(20 * time.Millisecond):
				_ = c.Media.WritePayload(hum[i : i+media.Frame])
			}
		}
	}()
}

func (a *adapter) hook(m *sipua.Media) {
	m.OnRTP(func(p *rtp.Packet) { a.mu.Lock(); a.ear = append(a.ear, p.Payload...); a.mu.Unlock() })
}

func (a *adapter) hears(what string, hz ...float64) {
	a.t.Helper()
	within(a.t, 12*time.Second, what, func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		b, sum := a.ear[max(0, len(a.ear)-1600):], 0.0
		for _, f := range hz {
			sum += media.Share(b, f)
		}
		return len(b) == 1600 && sum > .85
	})
}

func (a *adapter) lift(hum []byte) {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := a.ep.Dial(ctx, a.acct, "0000", sipua.DialOptions{OnMedia: a.hook})
	if err != nil {
		a.t.Fatal(err)
	}
	a.up(c, hum)
}

// A whole chain: telephone adapter, box, server, and another telephone. Only the
// adapter's electricity is missing.
func TestThroughAPhoneAdapter(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	june, theo := h.child("June"), h.child("Theo")

	store, err := ata.OpenStore("")
	if err != nil {
		t.Fatal(err)
	}
	made, err := store.Adapter("00:0b:82:00:00:01", 1)
	if err != nil {
		t.Fatal(err)
	}
	at := netip.MustParseAddrPort("127.0.0.1:25160")
	var signs []Sign
	var mu sync.Mutex
	saw := func(s Sign) func() bool {
		return func() bool { mu.Lock(); defer mu.Unlock(); return len(signs) > 0 && signs[len(signs)-1] == s }
	}
	log := slog.New(slog.NewTextHandler(h.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	ctx, cancel := context.WithCancel(context.Background())
	b, err := New(ctx, Config{Server: h.url, Dir: t.TempDir(), Name: "Kitchen phone", App: "test", Media: media.Config{Loopback: true}, Log: log,
		Show: func(s Sign) { mu.Lock(); signs = append(signs, s); mu.Unlock() }})
	if err != nil {
		t.Fatal(err)
	}
	ran := make(chan struct{})
	go func() { _ = b.Run(ctx, ata.New(ata.Config{Listen: at, Store: store, Log: log})); close(ran) }()
	defer func() { cancel(); <-ran }()

	a := &adapter{t: t, ring: make(chan *sipua.Call, 1), acct: &sipua.Account{Server: at.String(), User: made.Ports[0].User, Password: made.Ports[0].Password}}
	if a.ep, err = sipua.NewEndpoint(sipua.Config{Listen: "127.0.0.1:0", Name: "Adapter", Log: slog.New(slog.DiscardHandler),
		OnCall: func(c *sipua.Call) { a.hook(c.Media); _ = c.Ring(); a.ring <- c }}); err != nil {
		t.Fatal(err)
	}
	defer a.ep.Close()
	here := make(chan bool, 9)
	regCtx, unplug := context.WithCancel(ctx)
	off := make(chan struct{})
	go func() { a.ep.Register(regCtx, a.acct, func(s sipua.RegState) { here <- s.OK }); close(off) }()
	if !<-here {
		t.Fatal("the box doesn't accept its adapter")
	}

	// New: it reads out numbers, and a captain types them.
	a.lift(high)
	code := ""
	within(t, 5*time.Second, "the numbers", func() bool {
		if m := numbers.FindStringSubmatch(h.log.String()); m != nil {
			code = m[2] + m[3]
		}
		return code != ""
	})
	if !saw(Starting)() {
		t.Error("the light doesn't say that the box waits")
	}
	h.do("POST", "pair/look", map[string]any{"code": code}, &struct{}{})
	h.do("POST", "pair/decide", map[string]any{"code": code, "person": june}, nil)
	a.hears("the dial tone", 350, 440)
	within(t, 2*time.Second, "the light to be ready", saw(Ready))

	// June calls Theo with one key.
	other := simline.New("hall")
	h.plug(other)
	h.adopt(other, theo)
	other.Say(low)
	if err := a.call.Media.SendDTMF(h.key(june, theo)); err != nil {
		t.Fatal(err)
	}
	within(t, 6*time.Second, "Theo's bell", func() bool { c, on := other.Bell(); return on && c.Name == "June" })
	other.Lift()
	a.hears("Theo", 600)
	hearsTone(t, other, "June", 1000)
	other.Hang()
	a.call.Hangup()

	// Theo calls June.
	other.Lift()
	other.Dial(h.key(theo, june))
	var c *sipua.Call
	select {
	case c = <-a.ring:
	case <-time.After(6 * time.Second):
		t.Fatal("June's telephone doesn't ring")
	}
	if !bytes.Contains([]byte(c.FromName), []byte("Theo")) {
		t.Errorf("the telephone shows %q", c.FromName)
	}
	within(t, 2*time.Second, "the light to blink", saw(Ringing))
	if err := c.Answer(); err != nil {
		t.Fatal(err)
	}
	a.up(c, high)
	hearsTone(t, other, "June", 1000)
	a.hears("Theo", 600)
	other.Hang()
	a.call.Hangup()
	within(t, 2*time.Second, "the light to be ready again", saw(Ready))

	// The adapter loses its power.
	unplug()
	<-off
	within(t, 5*time.Second, "the light to show trouble", saw(Trouble))
}
