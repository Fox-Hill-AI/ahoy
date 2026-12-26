package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
	"github.com/Fox-Hill-AI/ahoy/internal/outside/harbor"
	"github.com/Fox-Hill-AI/ahoy/line/simline"
)

// pier is a pretend deploy/card/mooring: a box with its phone adapter on the cable, and some Wi-Fi around it.
type pier struct {
	mu     sync.Mutex
	is     mooring.State
	nets   map[string]string // and their passwords
	opened int
}

func newPier() *pier {
	return &pier{is: mooring.State{Cable: mooring.Adapter, Wifi: mooring.Idle}, nets: map[string]string{"Harbor Street": "correct horse"}}
}

func (p *pier) State(context.Context) (mooring.State, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.is, nil
}

func (p *pier) Open(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.is.Wifi == mooring.None {
		return errors.New("there is no Wi-Fi")
	}
	p.opened++
	p.is.Wifi = mooring.Open
	p.is.Near = []mooring.Network{{Name: "Harbor Street", Bars: 4, Locked: true}, {Name: "Lighthouse Cafe", Bars: 2}, {Name: "Harbor Master", Bars: 1, Locked: true, Hard: true}}
	return nil
}

func (p *pier) Join(_ context.Context, name, password string) error {
	time.AfterFunc(300*time.Millisecond, func() {
		p.set(func(s *mooring.State) { s.Wifi, s.Tried, s.Why, s.Tries = mooring.Joining, name, "", s.Tries+1 })
		time.AfterFunc(1500*time.Millisecond, func() {
			p.set(func(s *mooring.State) {
				switch word, ok := p.nets[name]; {
				case !ok:
					s.Wifi, s.Why = mooring.Open, mooring.Away
				case word != password:
					s.Wifi, s.Why = mooring.Open, mooring.Password
				default:
					s.Wifi, s.Home = mooring.On, name
				}
			})
		})
	})
	return nil
}

func (p *pier) set(change func(*mooring.State)) { p.mu.Lock(); defer p.mu.Unlock(); change(&p.is) }
func (p *pier) times() int                      { p.mu.Lock(); defer p.mu.Unlock(); return p.opened }

// A family has no other way to tell the box its Wi-Fi than its own: so that opens by itself, and the home phone says so.
// Later, only somebody at the home phone can open it.
func TestTheHomePhoneLeadsToTheWifi(t *testing.T) {
	was := adriftFor
	adriftFor = 2 * time.Second
	t.Cleanup(func() { adriftFor = was })
	w, at, hall := harbor.New(t), newPier(), simline.New("hall")
	p := plugInAt(t, w, at, t.TempDir(), hall)
	picksUp := func(what string, words ...string) {
		t.Helper()
		within(t, 20*time.Second, "the phone to ring: "+what, func() bool { return bell(hall) })
		hall.Forget()
		hall.Lift()
		for _, word := range words {
			hears(t, hall, word)
		}
	}

	picksUp("a Wi-Fi is there", "works", "wifi-join")
	hall.Dial("#") // it is open
	hall.Hang()
	if n := at.times(); n != 1 {
		t.Errorf("our own Wi-Fi opened %d times", n)
	}
	_ = at.Join(t.Context(), "Harbor Street", "wrong horse")
	picksUp("a typo", "wifi-password", "wifi-again")
	hall.Hang()
	_ = at.Join(t.Context(), "Harbour Street", "correct horse")
	picksUp("another name", "wifi-away")
	hall.Hang()
	_ = at.Join(t.Context(), "Harbor Street", "correct horse")
	picksUp("it works", "wifi-on", "wifi-you-too", "go-to-numbers")
	hall.Hang()
	if s := p.state(); s.Cable != "adapter" || s.Wifi != "Harbor Street" || len(s.Phones) != 1 || s.Moved {
		t.Errorf("the page has %+v", s)
	}

	// A box that somebody gives to another family, or a new router: nobody lives in the box, so it opens again.
	at.set(func(s *mooring.State) { s.Wifi = mooring.Lost })
	within(t, 10*time.Second, "our own Wi-Fi", func() bool { return at.times() == 2 })
	at.set(func(s *mooring.State) { s.Wifi = mooring.On })

	// The family moves in.
	p.press("address", nil)
	s := p.until("the page at Tailscale", func(s gangway.State) bool { return s.URL != "" })
	w.SignIn(s.URL)
	p.until("the page to allow the address", func(s gangway.State) bool { return s.Step == "turn-on" && s.URL != "" })
	w.Allow()
	s = p.until("the link for the first captain", func(s gangway.State) bool { return s.Link != "" })
	mom := newCell(t, w)
	_, token, _ := strings.Cut(s.Link, "#setup=")
	mom.do("POST", "setup", map[string]any{"token": token, "name": "Mom", "home": "Harbor Street", "tz": "UTC"}, nil)
	p.until("the family", func(s gangway.State) bool { return s.Home })

	hall.Dial("#") // the handset is down, and the Wi-Fi is fine
	at.set(func(s *mooring.State) { s.Wifi = mooring.Lost })
	time.Sleep(adriftFor + 2*time.Second)
	if n := at.times(); n != 2 || bell(hall) {
		t.Errorf("somebody has switched the router off, and our own Wi-Fi opened %d times, the phone rings: %t", n-2, bell(hall))
	}
	hall.Forget()
	hall.Lift()
	hears(t, hall, "wifi-lost")
	hall.Dial("#")
	hears(t, hall, "wifi-join")
	within(t, 5*time.Second, "our own Wi-Fi", func() bool { return at.times() == 3 })
	hall.Hang()
	_ = at.Join(t.Context(), "Harbor Street", "correct horse")
	picksUp("it works again", "wifi-on")
	hall.Hang()
}

func TestWhenOurOwnWifiOpens(t *testing.T) {
	us, long := netip.MustParsePrefix("192.168.1.20/24"), time.Now().Add(-adriftFor-time.Second)
	for _, c := range []struct {
		what       string
		is         mooring.State
		home       bool
		b          *box
		open, news bool
	}{
		{"a new box", mooring.State{Wifi: mooring.Idle}, false, &box{}, true, false},
		{"a new box, and we don't know what is on the cable", mooring.State{Wifi: mooring.Idle, Cable: mooring.Looking}, false, &box{}, false, false},
		{"a new box in the router", mooring.State{Wifi: mooring.Idle, Cable: mooring.Router}, false, &box{}, false, false},
		{"a new box without a radio", mooring.State{Cable: mooring.Adapter}, false, &box{}, false, false},
		{"it is open", mooring.State{Wifi: mooring.Open, Cable: mooring.Adapter}, false, &box{bridge: &bridge.Bridge{}}, false, true},
		{"it is open, and no telephone can say it yet", mooring.State{Wifi: mooring.Open}, false, &box{}, false, false},
		{"it is about to close", mooring.State{Wifi: mooring.Open, Cable: mooring.Adapter, Ends: time.Minute}, false, &box{}, true, false},
		{"it is about to close, and a family has its Wi-Fi", mooring.State{Wifi: mooring.Open, Cable: mooring.Adapter, Ends: time.Minute}, true, &box{seen: true}, false, false},
		{"nobody lives here, and the Wi-Fi went a moment ago", mooring.State{Wifi: mooring.Lost, Cable: mooring.Adapter}, false, &box{seen: true}, false, false},
		{"nobody lives here, and it went long ago", mooring.State{Wifi: mooring.Lost, Cable: mooring.Adapter}, false, &box{seen: true, adrift: long}, true, false},
		{"a family without its Wi-Fi", mooring.State{Wifi: mooring.Lost, Cable: mooring.Adapter}, true, &box{seen: true, adrift: long}, false, false},
		{"a family whose box has forgotten the Wi-Fi", mooring.State{Wifi: mooring.Idle, Cable: mooring.Adapter}, true, &box{seen: true, adrift: long}, false, false},
		{"a family after a power cut", mooring.State{Wifi: mooring.On}, true, &box{us: us, seen: true, bridge: &bridge.Bridge{}}, false, false},
		{"a family that has asked for our own Wi-Fi", mooring.State{Wifi: mooring.Open, Tries: 2}, true, &box{seen: true, bridge: &bridge.Bridge{}}, false, false},
		{"a family with a typo", mooring.State{Wifi: mooring.Open, Tries: 2, Why: mooring.Password}, true, &box{seen: true, bridge: &bridge.Bridge{}}, false, true},
		{"a family with a new Wi-Fi", mooring.State{Wifi: mooring.On, Tries: 1}, true, &box{us: us, seen: true, bridge: &bridge.Bridge{}}, false, true},
	} {
		if open, news := c.b.moor(c.is, c.home); open != c.open || news != c.news {
			t.Errorf("%s: opens %t, rings %t", c.what, open, news)
		}
		if _, news := c.b.moor(c.is, c.home); news {
			t.Errorf("%s: rings twice", c.what)
		}
	}
}

// Ahoy starts anew after an update, and the program for the networks doesn't. What a family asked for before that is old.
func TestOldNews(t *testing.T) {
	b, on := &box{}, mooring.State{Wifi: mooring.On, Tries: 1}
	b.moor(on, true) // the telephones aren't there yet, and neither is our address
	b.us, b.bridge = netip.MustParsePrefix("192.168.1.20/24"), &bridge.Bridge{}
	if _, news := b.moor(on, true); news {
		t.Error("it rings for old news")
	}
	b.moor(mooring.State{Wifi: mooring.Open, Tries: 1}, true)
	b.moor(mooring.State{Wifi: mooring.Joining, Tries: 2}, true)
	if _, news := b.moor(mooring.State{Wifi: mooring.On, Tries: 2}, true); news || b.us.IsValid() {
		t.Error("it rings before it has an address")
	}
	b.us = netip.MustParsePrefix("192.168.7.20/24")
	if _, news := b.moor(mooring.State{Wifi: mooring.On, Tries: 2}, true); !news {
		t.Error("it doesn't ring for the new Wi-Fi")
	}
}

// Everybody sees the page for where they are.
func TestByAddress(t *testing.T) {
	b := &box{given: given{harbor: newPier()}}
	h := b.byAddress(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("home")) }))
	ask := func(us, them, url string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", url, nil)
		r.RemoteAddr = them
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, net.TCPAddrFromAddrPort(netip.MustParseAddrPort(us))))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := ask("192.168.1.20:80", "192.168.1.5:4000", "http://ahoy.local/"); w.Body.String() != "home" {
		t.Errorf("at home: %d %s", w.Code, w.Body)
	}
	for _, url := range []string{"http://4.3.2.1/", "http://4.3.2.1/state"} {
		if w := ask("4.3.2.1:80", "4.3.2.20:4000", url); w.Code != http.StatusOK || w.Body.String() == "home" {
			t.Errorf("on our own Wi-Fi: %d %s", w.Code, w.Body)
		}
	}
	// A port has addresses in IPv6 that nobody gave it, and there the page for home would be open to all who are near.
	if w := ask("[fe80::1]:80", "[fe80::2]:4000", "http://ahoy.local/state"); w.Code != http.StatusForbidden {
		t.Errorf("in IPv6: %d %s", w.Code, w.Body)
	}
	if b.dialect() != "tcp4" || (&box{}).dialect() != "tcp" {
		t.Error("the page listens in the wrong place")
	}
	// Linux answers for each of its addresses on every port. Somebody at home gets nothing from the other two.
	if w := ask("4.3.2.1:80", "192.168.1.5:4000", "http://4.3.2.1/state"); w.Code != http.StatusForbidden {
		t.Errorf("our own Wi-Fi from home: %d", w.Code)
	}
	for _, who := range []string{"10.77.0.2:4000", "192.168.1.5:4000"} {
		if w := ask("10.77.0.1:80", who, "http://10.77.0.1/"); w.Code != http.StatusNotFound {
			t.Errorf("on the cable: %d", w.Code)
		}
	}
}
