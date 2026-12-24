//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
)

// radio is the box's Wi-Fi. There is one radio, so it is either a guest in the home network, or the host of our own.
type radio struct {
	port   antenna
	file   string // what it remembers
	launch func() (*supplicant, error)
	guest  func(ctx context.Context) (leave func())           // asks the router for an address
	host   func(ctx context.Context) (stop func(), err error) // for guests on our own Wi-Fi
	cable  func() mooring.Cable
	out    io.Writer

	orders chan order

	channel int       // where our own Wi-Fi disturbs others least
	looked  time.Time // for that, and for the networks in reach
	failed  int       // so often our own Wi-Fi couldn't open

	mu         sync.Mutex
	is         mooring.State     // without the cable
	till, last time.Time         // our own Wi-Fi closes, and at the latest, when there are guests
	raw        map[string]string // names of networks as they are, for those that aren't in UTF-8
	home       *known
}

// antenna is what we need from a network port, and only the kernel can do.
type antenna interface {
	there() bool
	give(to netip.Prefix) error
	bare(but netip.Prefix) error
	addresses() []netip.Prefix
	steady() error
}

// known is a home network that has worked.
type known struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	Raw      []byte `json:"raw,omitempty"` // the name as it is, if Name is only for people
}

func (k known) network(wpa3 bool) map[string]string {
	name := k.Name
	if k.Raw != nil {
		name = string(k.Raw)
	}
	return homeNetwork(name, k.Password, wpa3)
}

// order is what somebody wants next. An empty one means: whatever is right by itself.
type order struct {
	open bool
	join *known
}

// How long things take. Tests are in more of a hurry.
var (
	answerNeeds = 2 * time.Second  // for the page to say that it works on it, before we close our own Wi-Fi
	joinNeeds   = 45 * time.Second // to get into a network
	addrNeeds   = 30 * time.Second // to get an address there
	startNeeds  = time.Minute      // until we call the home network lost, after the box was switched on
	lostAfter   = 30 * time.Second
	openFor     = 15 * time.Minute // and as long again when somebody is there
	guestGrace  = 3 * time.Minute  // for somebody who is typing a password
	lookFor     = 3 * time.Minute  // that long the networks in reach are the same
	emptyFor    = time.Minute      // and that long there are none
)

func (r *radio) say(change func(*mooring.State)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.is.Wifi
	change(&r.is)
	if r.is.Wifi != was {
		fmt.Fprintf(r.out, "mooring: Wi-Fi is now %q, it was %q\n", r.is.Wifi, was)
	}
}

func (r *radio) now() mooring.State {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.is
	if r.home != nil {
		s.Home = r.home.Name
	}
	if s.Wifi == mooring.Open {
		s.Ends = max(time.Until(r.till), time.Second)
	}
	return s
}

func (r *radio) known() *known { r.mu.Lock(); defer r.mu.Unlock(); return r.home }

// want hands over an order. The newest one counts.
func (r *radio) want(o order) error {
	if r.now().Wifi == mooring.None {
		return errors.New("there is no Wi-Fi")
	}
	r.mu.Lock()
	if o.open {
		r.till = time.Now().Add(openFor)
		r.last = r.till.Add(openFor)
	}
	if o.join != nil {
		if raw, ok := r.raw[o.join.Name]; ok {
			o.join.Raw = []byte(raw)
		}
	}
	r.mu.Unlock()
	for {
		select {
		case r.orders <- o:
			return nil
		default:
		}
		select {
		case <-r.orders:
		default:
		}
	}
}

func (r *radio) recall() {
	b, err := os.ReadFile(r.file)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	k := &known{}
	if err == nil {
		err = json.Unmarshal(b, k)
	}
	if err == nil {
		err = mooring.Check(k.Name, k.Password)
	}
	if err != nil {
		fmt.Fprintln(r.out, "mooring: can't read the home Wi-Fi:", err)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.home = k
}

// save writes a small file in one step, so that a power cut leaves the old one or the new one.
func save(file string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(file), ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) //nolint:errcheck // gone already when all went well
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), file)
}

func (r *radio) run(ctx context.Context) {
	r.recall()
	next := order{}
	for ctx.Err() == nil {
		if !r.port.there() {
			r.say(func(s *mooring.State) { s.Wifi = mooring.None })
			pause(ctx, time.Second)
			continue
		}
		p, err := r.launch()
		if err == nil {
			err = r.sail(ctx, p, &next)
			p.close()
		}
		if ctx.Err() != nil {
			break
		}
		fmt.Fprintln(r.out, "mooring: the Wi-Fi starts again:", err)
		r.say(func(s *mooring.State) { s.Wifi = mooring.None })
		_ = r.port.bare(netip.Prefix{})
		pause(ctx, 3*time.Second)
	}
	_ = r.port.bare(netip.Prefix{})
}

// sail does one thing after the other for as long as the program for the Wi-Fi runs.
func (r *radio) sail(ctx context.Context, p *supplicant, next *order) error {
	for ctx.Err() == nil {
		var err error
		switch o := *next; {
		case o.join != nil:
			*next, err = r.join(ctx, p, *o.join)
		case o.open:
			*next, err = r.open(ctx, p)
			if err != nil && next.open && r.known() != nil {
				if r.failed++; r.failed >= 3 {
					*next = order{} // rather the home Wi-Fi than none
				}
			}
		case r.known() != nil:
			*next, err = r.stay(ctx, p, *r.known(), false)
		default:
			*next, err = r.idle(ctx, p)
		}
		if err != nil {
			return err
		}
	}
	return ctx.Err()
}

// idle waits for an order.
func (r *radio) idle(ctx context.Context, p *supplicant) (order, error) {
	r.say(func(s *mooring.State) { s.Wifi = mooring.Idle })
	if err := p.do("REMOVE_NETWORK all"); err != nil {
		return order{}, err
	}
	for {
		select {
		case <-ctx.Done():
			return order{}, nil
		case <-p.ended:
			return order{}, errEnded
		case o := <-r.orders:
			return o, nil
		case <-p.events:
		}
	}
}

// look updates the list of networks, and finds the quietest channel.
func (r *radio) look(ctx context.Context, p *supplicant) {
	var all []heard
	for range 2 { // the first look misses some, and the second one adds to it
		more, err := p.scan(ctx)
		if err != nil {
			fmt.Fprintln(r.out, "mooring: can't see other networks:", err)
			continue
		}
		all = more
	}
	if len(all) > 0 {
		r.looked = time.Now()
	}
	r.channel = quiet(all)
	list, raw := near(all, p.wpa3)
	if len(list) == 0 {
		return
	}
	r.mu.Lock()
	r.raw = raw
	r.mu.Unlock()
	r.say(func(s *mooring.State) { s.Near = list })
}

// open is the host of our own Wi-Fi, until there is an order or its time is over.
func (r *radio) open(ctx context.Context, p *supplicant) (order, error) {
	if err := p.do("REMOVE_NETWORK all"); err != nil {
		return order{}, err
	}
	// After a wrong password somebody waits for us with a cell phone in the hand.
	if time.Since(r.looked) > lookFor || r.now().Why == mooring.Away {
		for range 3 { // a router that has just been switched on may come a little later
			if r.look(ctx, p); len(r.now().Near) > 0 {
				break
			}
		}
	}
	if err := p.only(ownNetwork(mooring.Name, r.channel)); err != nil {
		return order{}, err
	}
	for up, end := false, time.After(15*time.Second); !up; {
		select {
		case <-ctx.Done():
			return order{}, nil
		case <-p.ended:
			return order{}, errEnded
		case <-end:
			return order{open: true}, errors.New("our own Wi-Fi doesn't open")
		case e := <-p.events:
			up = strings.HasPrefix(e, "AP-ENABLED")
			if strings.HasPrefix(e, "AP-DISABLED") {
				return order{open: true}, errors.New("our own Wi-Fi closes at once")
			}
		}
	}
	if err := r.port.give(mooring.Own); err != nil {
		return order{open: true}, err
	}
	stop, err := r.host(ctx)
	if err != nil {
		return order{open: true}, err
	}
	defer func() {
		stop()
		_ = p.do("REMOVE_NETWORK all")
		_ = r.port.bare(netip.Prefix{})
		r.say(func(s *mooring.State) { s.Guest = false })
	}()
	r.failed = 0
	r.say(func(s *mooring.State) { s.Wifi = mooring.Open })
	fmt.Fprintf(r.out, "mooring: our own Wi-Fi is open on channel %d\n", r.channel)
	since, guests, tick := time.Now(), map[string]bool{}, time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return order{}, nil
		case <-p.ended:
			return order{open: true}, errEnded
		case o := <-r.orders:
			if o.join == nil {
				continue // it is open already, and now it has more time
			}
			pause(ctx, answerNeeds)
			return o, nil
		case e := <-p.events:
			switch w := strings.Fields(e); {
			case len(w) > 1 && w[0] == "AP-STA-CONNECTED":
				guests[w[1]] = true
			case len(w) > 1 && w[0] == "AP-STA-DISCONNECTED":
				delete(guests, w[1])
			case len(w) > 0 && w[0] == "AP-DISABLED":
				return order{open: true}, errors.New("our own Wi-Fi has closed")
			default:
				continue
			}
			r.mu.Lock()
			if grace := time.Now().Add(guestGrace); len(guests) == 0 && r.till.Before(grace) {
				r.till = grace
			}
			r.mu.Unlock()
			r.say(func(s *mooring.State) { s.Guest = len(guests) > 0 })
		case <-tick.C:
			r.mu.Lock()
			// Guests may finish what they do. But a cell phone that has been here before can come by itself and stay.
			over := time.Now().After(r.last) || time.Now().After(r.till) && len(guests) == 0
			r.mu.Unlock()
			if over || r.known() == nil && r.cable() == mooring.Router {
				return order{}, nil
			}
			if len(guests) == 0 && len(r.now().Near) == 0 && time.Since(since) > emptyFor {
				r.looked = time.Time{}
				return order{open: true}, nil // the page would have nothing to choose from
			}
		}
	}
}

// join tries a home network for the first time.
func (r *radio) join(ctx context.Context, p *supplicant, k known) (order, error) {
	r.say(func(s *mooring.State) { s.Wifi, s.Tried, s.Why, s.Tries = mooring.Joining, k.Name, "", s.Tries+1 })
	why, next, err := r.enter(ctx, p, k)
	if err != nil || next != nil {
		if next == nil {
			next = &order{open: true}
		}
		return *next, err
	}
	if why != "" {
		fmt.Fprintf(r.out, "mooring: could not get into the home Wi-Fi: %s\n", why)
		r.say(func(s *mooring.State) { s.Why = why })
		if r.known() == nil && r.cable() == mooring.Router {
			return order{}, nil // somebody sets up the box over the cable
		}
		return r.again(), nil
	}
	return r.stay(ctx, p, k, true)
}

// again opens our own Wi-Fi after a network didn't work, with time for another try. But whoever is near can't keep it open
// for good like that.
func (r *radio) again() order {
	r.mu.Lock()
	defer r.mu.Unlock()
	if grace := time.Now().Add(guestGrace); r.till.Before(grace) {
		r.till = grace
	}
	return order{open: time.Now().Before(r.last)}
}

// enter gets into a network. It returns why it couldn't, or the order that came in between.
func (r *radio) enter(ctx context.Context, p *supplicant, k known) (mooring.Why, *order, error) {
	if len(k.Raw) == 0 && len(k.Name) > 32 {
		return mooring.Away, nil, nil // no network can have such a long name
	}
	if err := p.only(k.network(p.wpa3)); err != nil {
		return "", nil, err
	}
	missing, wrong := 0, 0
	for end := time.After(joinNeeds); ; {
		select {
		case <-ctx.Done():
			return "", &order{}, nil
		case <-p.ended:
			return "", nil, errEnded
		case o := <-r.orders:
			return "", &o, nil
		case <-end:
			switch {
			case missing > 1 && wrong == 0:
				return mooring.Away, nil, nil
			case k.Password != "":
				return mooring.Password, nil, nil
			}
			return mooring.Other, nil, nil
		case e := <-p.events:
			switch {
			case strings.HasPrefix(e, "CTRL-EVENT-CONNECTED"):
				return "", nil, nil
			case strings.HasPrefix(e, "CTRL-EVENT-NETWORK-NOT-FOUND"):
				missing++
			case strings.HasPrefix(e, "CTRL-EVENT-SSID-TEMP-DISABLED"):
				// Once can be an accident, for example a weak signal. The program would wait before it tries again.
				if wrong++; wrong > 1 && k.Password != "" {
					return mooring.Password, nil, nil
				}
				if err := p.only(k.network(p.wpa3)); err != nil {
					return "", nil, err
				}
			}
		}
	}
}

// oneAddress keeps a port to one address. gokrazy's DHCP client leaves the old one when a router gives a new one.
type oneAddress netip.Prefix

func (o *oneAddress) of(p antenna) []netip.Prefix {
	have := p.addresses()
	if len(have) == 1 {
		*o = oneAddress(have[0])
	}
	for _, a := range have {
		if len(have) > 1 && a != netip.Prefix(*o) {
			_ = p.bare(a)
			return p.addresses()
		}
	}
	return have
}

// stay is a guest in the home network for as long as nobody wants anything else. The first time, entered is true: the
// box is in there already, and remembers the network when it gets an address.
func (r *radio) stay(ctx context.Context, p *supplicant, k known, entered bool) (order, error) {
	fresh := entered
	if !entered {
		r.say(func(s *mooring.State) { s.Wifi = mooring.Joining })
		if err := p.only(k.network(p.wpa3)); err != nil {
			return order{}, err
		}
	}
	began, away := time.Now(), time.Now()
	var gone func() // ends what arrive began
	var one oneAddress
	leave := func() {
		if gone != nil {
			gone()
			gone = nil
		}
	}
	defer func() { leave(); _ = r.port.bare(netip.Prefix{}) }()
	arrive := func() {
		gone = r.guest(ctx)
		if err := r.port.steady(); err != nil {
			fmt.Fprintln(r.out, "mooring: the Wi-Fi may fall asleep at times:", err)
		}
	}
	if entered {
		arrive()
	}
	for {
		select {
		case <-ctx.Done():
			return order{}, nil
		case <-p.ended:
			return order{}, errEnded
		case o := <-r.orders:
			return o, nil
		case e := <-p.events:
			switch {
			case strings.HasPrefix(e, "CTRL-EVENT-CONNECTED"):
				if !entered {
					leave() // the network may be another one with the same name
					arrive()
				}
				entered = true
			case strings.HasPrefix(e, "CTRL-EVENT-DISCONNECTED"):
				entered, away = false, time.Now()
			}
		case <-time.After(300 * time.Millisecond):
		}
		have := one.of(r.port)
		is := r.now().Wifi
		switch {
		case entered && len(have) > 0:
			if fresh {
				if b, err := json.Marshal(k); err != nil {
					return order{}, err
				} else if err := save(r.file, b); err != nil {
					fmt.Fprintln(r.out, "mooring: can't remember the home Wi-Fi:", err) // it works until the power goes
				}
				r.mu.Lock()
				r.home = &k
				r.mu.Unlock()
				fresh = false
			}
			if is != mooring.On {
				r.say(func(s *mooring.State) { s.Wifi, s.Why = mooring.On, "" })
			}
		case fresh && time.Since(began) > addrNeeds:
			r.say(func(s *mooring.State) { s.Why = mooring.Silent })
			if r.known() == nil && r.cable() == mooring.Router {
				return order{}, nil
			}
			return r.again(), nil
		case is == mooring.On && !entered && time.Since(away) > lostAfter, is == mooring.Joining && !fresh && time.Since(began) > startNeeds:
			r.say(func(s *mooring.State) { s.Wifi = mooring.Lost })
		}
	}
}
