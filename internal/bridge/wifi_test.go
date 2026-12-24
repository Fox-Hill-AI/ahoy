package bridge

import (
	"context"
	"log/slog"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line/simline"
)

// TestTheHomeWifi: a telephone says how the box is doing with the home Wi-Fi, and only while that is out of reach does
// the pound key open the box's own.
func TestTheHomeWifi(t *testing.T) {
	h := newHome(t)
	june := h.child("June")
	p := simline.New("kitchen")
	h.plug(p)
	h.adopt(p, june)
	h.unplug()

	was := newsAgain
	newsAgain = 500 * time.Millisecond
	t.Cleanup(func() { h.unplug(); newsAgain = was })

	var mu sync.Mutex
	is, opened, welcome, elsewhere := WifiLost, 0, (*Welcome)(nil), false
	set := func(w Wifi) { mu.Lock(); is = w; mu.Unlock() }
	times := func() int { mu.Lock(); defer mu.Unlock(); return opened }
	plug := func(p *simline.Phone) *Bridge {
		ctx, cancel := context.WithCancel(context.Background())
		b, err := New(ctx, Config{Server: h.url, Dir: h.dir, Name: "Kitchen phone", App: "test", Media: media.Config{Loopback: true},
			Log:      slog.New(slog.NewTextHandler(h.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
			Wifi:     func() Wifi { mu.Lock(); defer mu.Unlock(); return is },
			OpenWifi: func() { mu.Lock(); defer mu.Unlock(); opened++; is = WifiJoin },
			MayOpen:  func(bool) bool { mu.Lock(); defer mu.Unlock(); return is == WifiLost || elsewhere },
			Ashore:   netip.MustParseAddr("4.3.2.1"),
			Welcome:  func() *Welcome { mu.Lock(); defer mu.Unlock(); return welcome }})
		if err != nil {
			t.Fatal(err)
		}
		h.stop, h.done = cancel, make(chan struct{})
		go func() {
			defer close(h.done)
			if err := b.Run(ctx, simline.Phones{p}); err != nil {
				t.Errorf("the bridge stopped: %v", err)
			}
		}()
		return b
	}
	ringing := func(p *simline.Phone) bool { _, on := p.Bell(); return on }

	// June's phone, while the router is off.
	b := plug(p)
	time.Sleep(time.Second)
	if ringing(p) {
		t.Error("it rings for a family that didn't ask")
	}
	p.Forget()
	p.Lift()
	hears(t, p, "that the Wi-Fi is gone", words("wifi-lost"))
	p.Dial("#")
	hears(t, p, "what to do", words("wifi-join"))
	hears(t, p, "the address in numbers", addressWords(netip.MustParseAddr("4.3.2.1")))
	hears(t, p, "that it is time to hang up", words("wifi-news"))
	p.Dial("#")
	p.Dial("1")
	p.Hang()
	set(WifiOn)
	b.Hello()
	within(t, 5*time.Second, "it to ring", func() bool { return ringing(p) })
	p.Forget()
	p.Lift()
	hears(t, p, "that it works", words("wifi-on"))
	hearsTone(t, p, "the dial tone", 350, 440)
	p.Hang()
	p.Forget()
	p.Lift() // from now on it's an ordinary phone
	hearsTone(t, p, "the dial tone at once", 350, 440)
	p.Dial("#")
	hearsTone(t, p, "the dial tone still", 350, 440)
	p.Hang()
	if n := times(); n != 1 {
		t.Errorf("the pound key opened the box's own Wi-Fi %d times", n)
	}
	h.unplug()

	// A new box.
	mu.Lock()
	is, welcome = WifiWait, &Welcome{Named: true, Addr: netip.MustParseAddr("192.168.1.20")}
	mu.Unlock()
	hall := simline.New("hall")
	b = plug(hall)
	time.Sleep(time.Second)
	if ringing(hall) {
		t.Error("it rings before there is something to say")
	}
	for _, c := range []struct {
		is   Wifi
		says []string
	}{{WifiJoin, []string{"works", "wifi-join", "or-numbers", "wifi-news"}}, {WifiPassword, []string{"wifi-password", "wifi-again", "wifi-news"}}, {WifiAway, []string{"wifi-away", "wifi-again"}}, {WifiNo, []string{"wifi-no", "wifi-again"}}, {WifiOn, []string{"wifi-on", "wifi-you-too", "go-to"}}, {"", []string{"hello", "go-to"}}} {
		set(c.is)
		b.Hello()
		within(t, 5*time.Second, "it to ring for "+string(c.is), func() bool { return ringing(hall) })
		hall.Forget()
		hall.Lift()
		for _, w := range c.says {
			hears(t, hall, w, words(w))
		}
		hall.Dial("#")
		hall.Hang()
	}
	if n := times(); n != 1 {
		t.Errorf("a new box needs no pound key, and it opened its own Wi-Fi %d times", n-1)
	}

	// Somebody lays the handset on the table to type the password. The news waits until it is back in its place.
	set(WifiJoin)
	b.Hello()
	within(t, 5*time.Second, "it to ring", func() bool { return ringing(hall) })
	hall.BreakBell("busy") // the adapter has given up on the handset, and we don't see it any more
	set(WifiPassword)
	b.Hello()
	hall.Lift()
	hall.Hang()
	b.Hello()
	time.Sleep(time.Second)
	hall.BreakBell("")
	within(t, 5*time.Second, "it to ring again", func() bool { return ringing(hall) })
	hall.Forget()
	hall.Lift()
	hears(t, hall, "what happened", words("wifi-password"))
	hall.Hang()

	// The wrong Wi-Fi, for example one for guests, where nobody can open the box's page.
	mu.Lock()
	is, elsewhere = WifiOn, true
	mu.Unlock()
	b.Hello()
	within(t, 5*time.Second, "it to ring", func() bool { return ringing(hall) })
	hall.Forget()
	hall.Lift()
	hears(t, hall, "where the page is", words("or-numbers"))
	hears(t, hall, "the way back", words("wifi-other"))
	hall.Dial("#")
	hears(t, hall, "that it is open again", words("wifi-join"))
	if n := times(); n != 2 {
		t.Errorf("the pound key opened the box's own Wi-Fi %d times", n-1)
	}
	hall.Hang()
}
