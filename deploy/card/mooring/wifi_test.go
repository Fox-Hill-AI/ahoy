//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
)

// air is the world as our Wi-Fi sees it, with a pretend wpa_supplicant and a pretend network port.
type air struct {
	t   *testing.T
	dir string

	mu      sync.Mutex
	nets    map[string]string // networks in reach, and their passwords
	silent  bool              // the router gives no addresses
	refuses bool              // our own Wi-Fi doesn't open
	scans   int
	set     map[string]string // the one network that the program knows
	in      string            // where it is
	hear    *net.UnixAddr
	conn    *net.UnixConn
	ended   chan struct{}
	starts  int
	has     []netip.Prefix
	guests  int
	hosting bool
	said    bytes.Buffer
}

func (a *air) Write(b []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.said.Write(b)
}

func (a *air) there() bool { return true }
func (a *air) give(p netip.Prefix) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.has = []netip.Prefix{p}
	return nil
}
func (a *air) bare(but netip.Prefix) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.has = slices.DeleteFunc(slices.Clone(a.has), func(p netip.Prefix) bool { return p != but })
	return nil
}
func (a *air) addresses() []netip.Prefix {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.has)
}
func (a *air) steady() error { return nil }

// guest is the router's part: an address, a moment after we have come in.
func (a *air) guest(context.Context) func() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.guests++
	if !a.silent {
		a.has = append(slices.Clone(a.has), netip.MustParsePrefix(fmt.Sprintf("192.168.1.%d/24", 20+a.guests)))
	}
	return func() {}
}

func (a *air) host(context.Context) (func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !slices.Equal(a.has, []netip.Prefix{mooring.Own}) {
		a.t.Errorf("our own Wi-Fi opens with the address %v", a.has)
	}
	a.hosting = true
	return func() { a.mu.Lock(); a.hosting = false; a.mu.Unlock() }, nil
}

func (a *air) hosts() bool        { a.mu.Lock(); defer a.mu.Unlock(); return a.hosting }
func (a *air) routerIs(well bool) { a.mu.Lock(); defer a.mu.Unlock(); a.silent = !well }

func (a *air) event(s string) {
	if a.hear != nil {
		_, _ = a.conn.WriteToUnix([]byte("<3>"+s), a.hear)
	}
}

// happens is an event from outside.
func (a *air) happens(s string) { a.mu.Lock(); defer a.mu.Unlock(); a.event(s) }

func (a *air) launch() (*supplicant, error) {
	at, c, ended, err := a.begin()
	if err != nil {
		return nil, err
	}
	s, err := talk(at, a.dir, ended)
	if err == nil {
		s.stop = func() { _ = c.Close() }
	}
	return s, err
}

func (a *air) begin() (at string, c *net.UnixConn, ended chan struct{}, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.starts++
	at = filepath.Join(a.dir, fmt.Sprint("wlan", a.starts))
	if c, err = net.ListenUnixgram("unixgram", &net.UnixAddr{Name: at, Net: "unixgram"}); err != nil {
		return
	}
	a.conn, a.hear, a.set, a.in, a.ended = c, nil, nil, "", make(chan struct{})
	go func() {
		b := make([]byte, 4096)
		for {
			n, from, err := c.ReadFromUnix(b)
			if err != nil {
				return
			}
			a.mu.Lock()
			answer, then := a.answer(string(b[:n]), from)
			_, _ = c.WriteToUnix([]byte(answer+"\n"), from)
			for _, e := range then {
				a.event(e)
			}
			a.mu.Unlock()
		}
	}()
	return at, c, a.ended, nil
}

func (a *air) answer(ask string, from *net.UnixAddr) (string, []string) {
	w := strings.SplitN(ask, " ", 4)
	names := make([]string, 0, len(a.nets))
	for n := range a.nets {
		names = append(names, n)
	}
	slices.Sort(names)
	switch w[0] {
	case "ATTACH":
		a.hear = from
		return "OK", nil
	case "GET_CAPABILITY":
		return "OPEN SHARED LEAP", nil
	case "SCAN":
		a.scans++
		return "OK", []string{"CTRL-EVENT-SCAN-STARTED ", "CTRL-EVENT-SCAN-RESULTS "}
	case "BSS":
		i := 0
		if n, ok := strings.CutPrefix(w[1], "NEXT-"); ok {
			_, _ = fmt.Sscan(n, &i)
			i++
		}
		if i >= len(names) {
			return "", nil
		}
		flags := "[WPA2-PSK-CCMP][ESS]"
		if a.nets[names[i]] == "" {
			flags = "[ESS]"
		}
		return fmt.Sprintf("id=%d\nbssid=02:00:00:00:00:0%d\nfreq=2412\nlevel=%d\nflags=%s\nssid=%s", i, i, -40-10*i, flags, names[i]), nil
	case "REMOVE_NETWORK":
		was := a.in
		a.set, a.in = nil, ""
		if was != "" {
			return "OK", []string{"CTRL-EVENT-DISCONNECTED bssid=02:00:00:00:00:00 reason=3 locally_generated=1"}
		}
		return "OK", nil
	case "ADD_NETWORK":
		a.set = map[string]string{}
		return "7", nil
	case "SET_NETWORK":
		if a.set == nil || w[1] != "7" {
			return "FAIL", nil
		}
		a.set[w[2]] = w[3]
		return "OK", nil
	case "SELECT_NETWORK":
		name, _ := hex.DecodeString(a.set["ssid"])
		word, known := a.nets[string(name)]
		switch {
		case a.set["mode"] == "2" && a.refuses:
			return "OK", []string{"AP-DISABLED "}
		case a.set["mode"] == "2":
			a.in = "ours"
			return "OK", []string{"AP-ENABLED "}
		case !known:
			return "OK", []string{"CTRL-EVENT-NETWORK-NOT-FOUND ", "CTRL-EVENT-NETWORK-NOT-FOUND "}
		case word == "" && a.set["key_mgmt"] == "NONE", a.set["psk"] == `"`+word+`"`:
			a.in = string(name)
			return "OK", []string{"CTRL-EVENT-CONNECTED - Connection to 02:00:00:00:00:00 completed [id=7]"}
		}
		return "OK", []string{`CTRL-EVENT-SSID-TEMP-DISABLED id=7 auth_failures=1 duration=10 reason=WRONG_KEY`} // and then nothing for ten seconds
	}
	return "UNKNOWN COMMAND", nil
}

func hurry(t *testing.T) {
	was := []time.Duration{answerNeeds, joinNeeds, addrNeeds, startNeeds, lostAfter, openFor, guestGrace, emptyFor}
	set := func(d []time.Duration) {
		answerNeeds, joinNeeds, addrNeeds, startNeeds, lostAfter, openFor, guestGrace, emptyFor = d[0], d[1], d[2], d[3], d[4], d[5], d[6], d[7]
	}
	ms := time.Millisecond
	set([]time.Duration{10 * ms, 900 * ms, 900 * ms, 900 * ms, 500 * ms, time.Minute, 0, 100 * ms})
	t.Cleanup(func() { set(was) })
}

func (a *air) sail(cable mooring.Cable) (*radio, func()) {
	ctx, stop := context.WithCancel(context.Background())
	r := &radio{port: a, file: filepath.Join(a.dir, "perm", "wifi.json"), launch: a.launch, guest: a.guest, host: a.host, cable: func() mooring.Cable { return cable }, out: a, orders: make(chan order, 1)}
	done := make(chan struct{})
	go func() { r.run(ctx); close(done) }()
	stop2 := sync.OnceFunc(func() { stop(); <-done })
	a.t.Cleanup(func() {
		stop2()
		if a.t.Failed() {
			a.t.Log(a.said.String())
		}
	})
	return r, stop2
}

func (a *air) until(r *radio, what mooring.Wifi, why mooring.Why, tries int) mooring.State {
	a.t.Helper()
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		s := r.now()
		if s.Wifi == what && s.Why == why && s.Tries == tries {
			return s
		}
		if time.Now().After(end) {
			a.t.Fatalf("waited for %q %q %d, but it is %+v", what, why, tries, s)
		}
	}
}

func newAir(t *testing.T, nets map[string]string) *air {
	hurry(t)
	dir, err := os.MkdirTemp("", "m") // names of sockets have to be short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return &air{t: t, dir: dir, nets: nets}
}

func TestFirstSetup(t *testing.T) {
	a := newAir(t, map[string]string{"Casa": "correct horse", "Café": "", "Ahoy": ""})
	r, stop := a.sail(mooring.Adapter)
	a.until(r, mooring.Idle, "", 0)
	if a.want(r, order{open: true}); t.Failed() {
		return
	}
	s := a.until(r, mooring.Open, "", 0)
	if len(s.Near) != 2 || s.Near[0] != (mooring.Network{Name: "Café", Bars: 4}) || s.Near[1] != (mooring.Network{Name: "Casa", Bars: 4, Locked: true}) {
		t.Errorf("networks in reach: %+v", s.Near)
	}
	if s.Ends <= 0 || !a.hosts() {
		t.Errorf("it is open for %v, with somebody who gives out addresses: %v", s.Ends, a.hosts())
	}
	a.happens("AP-STA-CONNECTED 02:00:00:00:02:00")
	a.eventually("a guest", func() bool { return r.now().Guest })

	a.want(r, order{join: &known{Name: "Casa", Password: "wrong horse"}})
	a.until(r, mooring.Open, mooring.Password, 1)
	if a.scans != 2 {
		t.Errorf("somebody with a typo has to wait until it has looked %d times", a.scans)
	}
	a.want(r, order{join: &known{Name: "Elsewhere", Password: "correct horse"}})
	a.until(r, mooring.Open, mooring.Away, 2)
	if a.scans != 4 {
		t.Errorf("it doesn't look again for a network that it didn't find: %d", a.scans)
	}
	a.routerIs(false)
	a.want(r, order{join: &known{Name: "Casa", Password: "correct horse"}})
	a.until(r, mooring.Open, mooring.Silent, 3)
	a.routerIs(true)
	if _, err := os.Stat(r.file); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("it remembers a network that never worked: %v", err)
	}
	a.want(r, order{join: &known{Name: "Casa", Password: "correct horse"}})
	if s := a.until(r, mooring.On, "", 4); s.Home != "Casa" || a.hosts() {
		t.Errorf("on the home Wi-Fi: %+v, our own goes on: %v", s, a.hosts())
	}
	if got := a.addresses(); len(got) != 1 || got[0] == mooring.Own {
		t.Errorf("addresses: %v", got)
	}
	stop()
	if strings.Contains(a.said.String(), "horse") {
		t.Errorf("the log has the password: %s", a.said.String())
	}

	// After a power cut it goes back there by itself.
	r, _ = a.sail(mooring.Adapter)
	if s := a.until(r, mooring.On, "", 0); s.Home != "Casa" {
		t.Errorf("after a restart: %+v", s)
	}
	// The router is off for a while. Nobody asks for our own Wi-Fi, so it stays closed.
	a.happens("CTRL-EVENT-DISCONNECTED bssid=02:00:00:00:00:00 reason=4")
	a.until(r, mooring.Lost, "", 0)
	a.happens("CTRL-EVENT-CONNECTED - Connection to 02:00:00:00:00:00 completed [id=7]")
	a.until(r, mooring.On, "", 0)
	a.eventually("one address", func() bool { return len(a.addresses()) == 1 })
}

func (a *air) want(r *radio, o order) {
	a.t.Helper()
	if err := r.want(o); err != nil {
		a.t.Error(err)
	}
}

func (a *air) eventually(what string, ok func() bool) {
	a.t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			a.t.Fatalf("waited for %s", what)
		}
	}
}

func TestANewWifiAtHome(t *testing.T) {
	a := newAir(t, map[string]string{"New": "another horse"})
	if err := save(filepath.Join(a.dir, "perm", "wifi.json"), []byte(`{"name":"Old","password":"correct horse"}`)); err != nil {
		t.Fatal(err)
	}
	r, _ := a.sail(mooring.Adapter)
	a.until(r, mooring.Lost, "", 0)
	a.want(r, order{open: true})
	if s := a.until(r, mooring.Open, "", 0); s.Ends <= 0 || s.Home != "Old" {
		t.Errorf("our own Wi-Fi has to end one day: %+v", s)
	}
	// A failed try doesn't cost the family the old one.
	a.want(r, order{join: &known{Name: "New", Password: "wrong horse"}})
	a.until(r, mooring.Open, mooring.Password, 1)
	if b, _ := os.ReadFile(r.file); !bytes.Contains(b, []byte("Old")) {
		t.Errorf("it remembers %s", b)
	}
	// Nobody comes, and the old one is back.
	a.mu.Lock()
	a.nets["Old"] = "correct horse"
	a.mu.Unlock()
	r.mu.Lock()
	r.till = time.Now()
	r.mu.Unlock()
	a.eventually("the old Wi-Fi", func() bool { s := r.now(); return s.Wifi == mooring.On && s.Home == "Old" })
}

// Whoever is near can come onto our own Wi-Fi, and a cell phone that knows it does so by itself. None of them may keep the
// box away from the home Wi-Fi.
func TestGuestsHaveToGo(t *testing.T) {
	a := newAir(t, map[string]string{"Casa": "correct horse"})
	if err := save(filepath.Join(a.dir, "perm", "wifi.json"), []byte(`{"name":"Casa","password":"correct horse"}`)); err != nil {
		t.Fatal(err)
	}
	r, _ := a.sail(mooring.Adapter)
	a.until(r, mooring.On, "", 0)
	ends := func(till, last time.Duration) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.till, r.last = time.Now().Add(till), time.Now().Add(last)
	}

	a.want(r, order{open: true})
	a.until(r, mooring.Open, "", 0)
	a.happens("AP-STA-CONNECTED 02:00:00:00:02:00")
	a.eventually("a guest", func() bool { return r.now().Guest })
	ends(-time.Second, time.Minute)
	time.Sleep(1500 * time.Millisecond)
	if s := r.now(); s.Wifi != mooring.Open {
		t.Errorf("it doesn't let the guest finish: %+v", s)
	}
	ends(-time.Second, -time.Second)
	restless, still := context.WithCancel(t.Context())
	defer still()
	go func() {
		for restless.Err() == nil {
			a.happens("AP-STA-DISCONNECTED 02:00:00:00:02:00")
			a.happens("AP-STA-CONNECTED 02:00:00:00:02:00")
			time.Sleep(300 * time.Millisecond)
		}
	}()
	a.until(r, mooring.On, "", 0)
	still()

	a.want(r, order{open: true})
	a.until(r, mooring.Open, "", 0)
	ends(time.Minute, 0)
	a.want(r, order{join: &known{Name: "Casa", Password: "wrong horse"}})
	a.eventually("the home Wi-Fi, after a try at the very end", func() bool { s := r.now(); return s.Tries == 1 && s.Wifi == mooring.On })
}

// The power was off in the whole house, and the router needs longer than the box.
func TestTheRouterComesLater(t *testing.T) {
	a := newAir(t, map[string]string{})
	r, _ := a.sail(mooring.Adapter)
	a.until(r, mooring.Idle, "", 0)
	a.want(r, order{open: true})
	if s := a.until(r, mooring.Open, "", 0); len(s.Near) != 0 {
		t.Errorf("%+v", s.Near)
	}
	a.mu.Lock()
	a.nets["Casa"] = "correct horse"
	a.mu.Unlock()
	a.eventually("the router in the list", func() bool { s := r.now(); return s.Wifi == mooring.Open && len(s.Near) == 1 && a.hosts() })
}

func TestOurOwnWifiDoesNotOpen(t *testing.T) {
	a := newAir(t, map[string]string{"Casa": "correct horse"})
	if err := save(filepath.Join(a.dir, "perm", "wifi.json"), []byte(`{"name":"Casa","password":"correct horse"}`)); err != nil {
		t.Fatal(err)
	}
	a.refuses = true
	r, _ := a.sail(mooring.Adapter)
	a.until(r, mooring.On, "", 0)
	a.want(r, order{open: true})
	a.eventually("four starts", func() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.starts == 4 })
	a.until(r, mooring.On, "", 0)
}

func TestTheProgramForTheWifiEnds(t *testing.T) {
	a := newAir(t, map[string]string{"Casa": "correct horse"})
	r, _ := a.sail(mooring.Adapter)
	a.until(r, mooring.Idle, "", 0)
	a.want(r, order{open: true})
	a.until(r, mooring.Open, "", 0)
	a.mu.Lock()
	close(a.ended)
	a.mu.Unlock()
	a.until(r, mooring.None, "", 0)
	a.until(r, mooring.Open, "", 0) // without another order
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.starts != 2 {
		t.Errorf("%d starts", a.starts)
	}
}

func TestACableIntoTheRouter(t *testing.T) {
	a := newAir(t, nil)
	r, _ := a.sail(mooring.Router)
	a.until(r, mooring.Idle, "", 0)
	a.want(r, order{open: true})
	a.until(r, mooring.Open, "", 0)
	a.until(r, mooring.Idle, "", 0) // the cable does it
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{`Casa`: "Casa", `Caf\xc3\xa9`: "Café", `a\\b\"c`: `a\b"c`, `\x`: "", `\e\t\n\r`: "\x1b\t\n\r"} {
		if got := plain(in); got != want {
			t.Errorf("%s is %q", in, got)
		}
	}
	all := []heard{
		{name: "far", level: -88, flags: "[WPA2-PSK-CCMP][ESS]", mhz: 2412}, {name: "Casa", level: -75, flags: "[WPA2-PSK-CCMP][ESS]", mhz: 2412},
		{name: "Casa", level: -50, flags: "[WPA2-PSK+SAE-CCMP][ESS]", mhz: 5180}, {name: "Office", level: -60, flags: "[WPA2-EAP-CCMP][ESS]", mhz: 2437},
		{name: "New", level: -65, flags: "[WPA2-SAE-CCMP][ESS]", mhz: 2462}, {name: "\x00\x00", level: -30}, {name: "", level: -30}, {name: "Ahoy", level: -20, flags: "[ESS]"},
	}
	list, _ := near(all, false)
	want := []mooring.Network{{Name: "Casa", Bars: 4, Locked: true}, {Name: "Office", Bars: 4, Locked: true, Hard: true}, {Name: "New", Bars: 3, Locked: true, Hard: true}, {Name: "far", Bars: 1, Locked: true}}
	if !slices.Equal(list, want) {
		t.Errorf("%+v", list)
	}
	if list, _ := near(all, true); list[2].Hard {
		t.Error("a Wi-Fi that can do WPA3 can use New")
	}
	if list, _ := near([]heard{{name: "Mix", level: -40, flags: "[WPA2-SAE-CCMP][ESS]"}, {name: "Mix", level: -70, flags: "[ESS]"}}, false); len(list) != 1 || !list[0].Hard {
		t.Errorf("neither is good for somebody with a password: %+v", list)
	}
	if list, _ := near([]heard{{name: "Mix", level: -40, flags: "[WPA2-SAE-CCMP][ESS]"}, {name: "Mix", level: -70, flags: "[WPA2-PSK-CCMP][ESS]"}}, false); len(list) != 1 || list[0].Hard {
		t.Errorf("one of the two senders is good for us: %+v", list)
	}
	if c := quiet(all); c != 1 { // only faint ones there
		t.Errorf("channel %d", c)
	}
}

// Old routers write names in the letters of their country.
func TestANameThatIsNotUTF8(t *testing.T) {
	a := newAir(t, map[string]string{"Caf\xe9": "correct horse"})
	r, _ := a.sail(mooring.Adapter)
	a.until(r, mooring.Idle, "", 0)
	a.want(r, order{open: true})
	if s := a.until(r, mooring.Open, "", 0); len(s.Near) != 1 || s.Near[0].Name != "Café" {
		t.Errorf("%+v", s.Near)
	}
	a.want(r, order{join: &known{Name: "Café", Password: "correct horse"}})
	a.until(r, mooring.On, "", 1)
	a.want(r, order{open: true})
	a.until(r, mooring.Open, "", 1)
	r.recall()
	if k := r.known(); k == nil || string(k.Raw) != "Caf\xe9" || k.network(false)["ssid"] != "436166e9" {
		t.Errorf("it remembers %+v", k)
	}
	a.want(r, order{join: &known{Name: strings.Repeat("é", 32), Password: "correct horse"}})
	a.until(r, mooring.Open, mooring.Away, 2)
}

func TestEveryNameIsUs(t *testing.T) {
	ask := func(kind dnsmessage.Type) []byte {
		b, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: 7, RecursionDesired: true}, Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName("captive.apple.com."), Type: kind, Class: dnsmessage.ClassINET}}}).Pack()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var m dnsmessage.Message
	if err := m.Unpack(named(ask(dnsmessage.TypeA), mooring.Own.Addr())); err != nil || m.ID != 7 || !m.Response || len(m.Answers) != 1 || m.Answers[0].Body.(*dnsmessage.AResource).A != [4]byte{4, 3, 2, 1} || m.Answers[0].Header.TTL != 0 {
		t.Errorf("%v %+v", err, m)
	}
	if err := m.Unpack(named(ask(dnsmessage.TypeAAAA), mooring.Own.Addr())); err != nil || len(m.Answers) != 0 || m.RCode != 0 {
		t.Errorf("%v %+v", err, m)
	}
	for _, junk := range [][]byte{nil, {1, 2, 3}, named(ask(dnsmessage.TypeA), mooring.Own.Addr())} {
		if named(junk, mooring.Own.Addr()) != nil {
			t.Errorf("an answer to %x", junk)
		}
	}
}

func TestSocket(t *testing.T) {
	a := newAir(t, map[string]string{"Casa": "correct horse"})
	r, _ := a.sail(mooring.Adapter)
	at := filepath.Join(a.dir, "door")
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go func() { _ = listen(ctx, at, os.Getuid(), mooring.Handler(both{&berth{is: mooring.Adapter}, r})) }()
	a.until(r, mooring.Idle, "", 0)
	c := mooring.Dial(at)
	a.eventually("an answer", func() bool { s, err := c.State(ctx); return err == nil && s.Cable == mooring.Adapter })
	if i, err := os.Stat(at); err != nil || i.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", i.Mode(), err)
	}
	if err := c.Open(ctx); err != nil {
		t.Fatal(err)
	}
	a.until(r, mooring.Open, "", 0)
	if err := c.Join(ctx, "Casa", "short"); !errors.Is(err, mooring.ErrPassword) {
		t.Errorf("a short password: %v", err)
	}
	if err := c.Join(ctx, "Casa", "correct horse"); err != nil {
		t.Fatal(err)
	}
	a.eventually("the home Wi-Fi", func() bool { s, _ := c.State(ctx); return s.Wifi == mooring.On && s.Home == "Casa" })
}
