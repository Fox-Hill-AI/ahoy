package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
	"github.com/Fox-Hill-AI/ahoy/internal/outside"
	"github.com/Fox-Hill-AI/ahoy/web"
)

// A box on the memory card has its phone adapter on the cable and the home network on Wi-Fi, and no way to type the
// Wi-Fi's password. So it opens a Wi-Fi of its own, and a grown-up types it there on a cell phone. Another program does
// the work (see deploy/card/mooring), and here is when.
//
// Our own Wi-Fi has no password. As long as nobody lives in the box, it opens by itself. After that, only somebody at
// the home phone can ask for it, and only while the home Wi-Fi is no good. Otherwise anybody near could wait until the
// power goes, and then take the box into a network of theirs.

// adriftFor is how long a box without a family looks for a Wi-Fi that it knows before it asks for another one.
var adriftFor = 2 * time.Minute

const moreTime = 5 * time.Minute

func (b *box) watchHarbor(ctx context.Context) {
	for told := ""; ctx.Err() == nil; pause(ctx, time.Second) {
		s, err := b.harbor.State(ctx)
		if err != nil {
			if e := err.Error(); e != told && ctx.Err() == nil {
				told = e
				b.log.Error("can't ask about the networks", "error", err)
			}
			continue
		}
		told = ""
		open, news := b.moor(s, b.livedIn())
		if open {
			if err := b.harbor.Open(ctx); err != nil {
				b.log.Error("can't open our own Wi-Fi", "error", err)
			}
		}
		if news {
			b.Ring()
		}
	}
}

// livedIn says whether somebody's telephone is here: that of a family in this box, or of one on somebody else's Ahoy.
func (b *box) livedIn() bool {
	if b.memory().Where == there {
		return true
	}
	_, ok, err := b.owner()
	return ok || err != nil
}

// moor takes note of how the networks are. It says whether our own Wi-Fi should open now, and whether the telephones
// have something to tell.
func (b *box) moor(s mooring.State, home bool) (open, news bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	first := !b.seen
	b.moored, b.seen = s, true
	if s.Cable == mooring.Adapter || s.Cable == mooring.Router {
		b.last = s.Cable // an adapter that starts again is no reason to begin anew
	}
	if s.Cable != mooring.Router && (s.Wifi == mooring.Open || s.Wifi == mooring.Joining) {
		b.us = netip.Prefix{} // our address in the home network, if we had one, is no good any more
	}
	if s.Cable != mooring.Router && (s.Wifi == mooring.Idle || s.Wifi == mooring.Lost) {
		if b.adrift.IsZero() {
			b.adrift = time.Now()
		}
	} else {
		b.adrift = time.Time{}
	}
	if !home && !b.adrift.IsZero() && s.Cable != mooring.Looking {
		open = s.Wifi == mooring.Idle || time.Since(b.adrift) > adriftFor
	}
	if !home && s.Wifi == mooring.Open && s.Ends > 0 && s.Ends < moreTime {
		open = true // it would close in the middle of the setup
	}
	what := fmt.Sprint(s.Wifi, s.Tries, s.Why)
	if b.announced == nil {
		b.announced = map[string]bool{}
	}
	if first && home && s.Wifi != mooring.Joining {
		// Ahoy has started again and the other program hasn't. What a family asked for before that is old news.
		b.announced[what], b.announced[fmt.Sprint(mooring.On, s.Tries, "")] = true, true
	}
	if s.Wifi != mooring.Open && (s.Wifi != mooring.On || !b.us.IsValid()) || b.announced[what] {
		return open, false
	}
	if b.bridge == nil {
		return open, false // nobody would hear it yet
	}
	b.announced[what] = true
	// A family only hears how a try went. Whoever has opened our own Wi-Fi there has heard about that at the telephone.
	return open, !home || s.Tries > 0 && (s.Wifi == mooring.On || s.Why != "")
}

// wifi is what there is to say about it at the telephones.
func (b *box) wifi() bridge.Wifi {
	home := b.livedIn()
	b.mu.Lock()
	defer b.mu.Unlock()
	switch s := b.moored; {
	case s.Cable == mooring.Router:
		return ""
	case s.Wifi == mooring.On && s.Tries > 0:
		return bridge.WifiOn
	case s.Wifi == mooring.On:
		return ""
	case s.Wifi == mooring.Lost, s.Wifi == mooring.Idle && home && s.Cable != mooring.Looking:
		return bridge.WifiLost
	case s.Wifi != mooring.Open:
		return bridge.WifiWait
	case s.Why == "":
		return bridge.WifiJoin
	case s.Why == mooring.Password:
		return bridge.WifiPassword
	case s.Why == mooring.Away:
		return bridge.WifiAway
	}
	return bridge.WifiNo
}

// mayOpen says whether somebody at a telephone can open our own Wi-Fi. In the Wi-Fi where we are, the page may be out of
// reach, for example in one for guests: so a new box can always go elsewhere, and a family as long as calls don't get out.
func (b *box) mayOpen(online bool) bool {
	home, way := b.livedIn(), b.way.Now()
	b.mu.Lock()
	defer b.mu.Unlock()
	switch s := b.moored; {
	case s.Cable == mooring.Router || s.Cable == mooring.Looking:
		return false
	case s.Wifi == mooring.Lost:
		return true
	case s.Wifi == mooring.Idle:
		return home // otherwise it opens by itself
	case s.Wifi == mooring.On:
		if home && b.kept.Where == here {
			return way.Step != outside.Ready || way.Down
		}
		return !home || !online
	}
	return false
}

// openWifi is for somebody at a telephone.
func (b *box) openWifi() {
	ctx, cancel := context.WithTimeout(b.life, 5*time.Second)
	defer cancel()
	b.log.Info("somebody at the home phone asks for our own Wi-Fi")
	if err := b.harbor.Open(ctx); err != nil {
		b.log.Error("can't open our own Wi-Fi", "error", err)
	}
}

// cabled is what the page says about where the adapter belongs. Hold b.mu.
func (b *box) cabled() string {
	if b.cable != "" || b.harbor != nil && b.last != mooring.Router {
		return "adapter"
	}
	return ""
}

// dialect is what the box's page speaks. On a box with a Wi-Fi of its own it is only the older one, because byAddress tells
// by our address where somebody is, and in the newer one a port has addresses that nobody has given it.
func (b *box) dialect() string {
	if b.harbor != nil {
		return "tcp4"
	}
	return "tcp"
}

// byAddress shows everybody the page for where they are: on the box's own Wi-Fi there is only one thing to do, and on the
// adapter's cable are only settings.
func (b *box) byAddress(home http.Handler) http.Handler {
	quay := http.NotFoundHandler()
	if b.harbor != nil {
		quay = gangway.Quay(b.harbor, web.App())
	}
	cable := b.adaptersFirst(http.NotFoundHandler())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if at, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok {
			switch at := at.AddrPort().Addr().Unmap(); {
			case at == mooring.Own.Addr(), b.harbor != nil && at.Is6():
				quay.ServeHTTP(w, r)
				return
			case at == mooring.Phone.Addr():
				cable.ServeHTTP(w, r)
				return
			}
		}
		home.ServeHTTP(w, r)
	})
}
