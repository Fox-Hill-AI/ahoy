package ata

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Settings is the web server an adapter fetches its settings from each time it starts. It knows the Grandstream
// HT801, the current V2 and the older one.
type Settings struct {
	Store *Store
	// SIP is where the adapter finds the Box.
	SIP netip.AddrPort
	// Host is our own web address as the adapter sees it, for example "10.77.0.1".
	Host string
	// From is the only network that gets an answer, because the settings hold the adapter's passwords.
	From netip.Prefix
	// Shared says that other devices are on that network too. Then only the first address that asks for an adapter's
	// settings gets them, and another one only while the adapter isn't there: the router may have given it a new address.
	Shared bool
	// Where gives the address of an adapter that is there right now, by its 12 small hex digits. It is Box.Where.
	Where func(mac string) netip.Addr
	Phone Phone
	// Zone is the family's time zone, or nil while nobody knows it. Phones set their clock by what the adapter says when
	// it rings them, and the adapter starts afresh each night at four.
	Zone func() *time.Location
	Log  *slog.Logger

	webPorts [2]int // of the adapter's own web page, for tests

	mu      sync.Mutex
	noted   map[string]bool
	refused map[string]bool // adapters that didn't take our password the last time: somebody has reset them
}

// maxAdapters keeps a stranger from filling our memory with made-up adapters. A home needs one or two.
const maxAdapters = 8

// Phone is what an old phone may need to be treated differently. The adapter reads this when it starts.
type Phone struct {
	// RingVolts is how hard the bell is rung: 45 (also when it is 0), 50 or 55.
	RingVolts int
	// DialFirst is the way out for a phone whose digits don't arrive during a call: the adapter plays its own dial tone
	// and collects the number itself, and calls the Box with it.
	DialFirst bool
}

var (
	cfgPath   = regexp.MustCompile(`(?i)^/+cfg([0-9a-f]{12})\.xml$`)
	agentForm = regexp.MustCompile(`(HT\d+)\D*?(?: V(\d+)\S*)?(?: SW (\S+))?`)
)

// Before puts the settings in front of another web server at the same address. The adapter gets its settings and a plain
// "not found" for all else it tries, such as new firmware, and everybody else gets next.
func (s *Settings) Before(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cfgPath.MatchString(r.URL.Path) || strings.HasPrefix(r.UserAgent(), "Grandstream ") {
			s.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Settings) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	from, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !s.From.Contains(from.Addr().Unmap()) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	m := cfgPath.FindStringSubmatch(r.URL.Path)
	if m == nil || r.Method != http.MethodGet && r.Method != http.MethodHead {
		// Adapters try several names, and look for new firmware too. There is none here.
		s.note(r.Method + " " + r.URL.Path)
		http.NotFound(w, r)
		return
	}
	mac, at := strings.ToLower(m[1]), from.Addr().Unmap()
	if !s.welcome(mac, at) {
		s.log().Warn("somebody else asked for an adapter's settings and got nothing. If this is the adapter with a new address, it gets them when its old address is silent", "mac", mac, "from", at)
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	a, err := s.Store.adapter(mac, 1, maxAdapters)
	if errors.Is(err, errFull) {
		s.log().Warn("too many adapters: delete the ones that are gone from the file, or the whole file", "mac", mac)
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if err == nil && r.Method == http.MethodGet {
		s.mu.Lock()
		delete(s.refused, mac)
		s.mu.Unlock()
		if !s.Shared {
			at = netip.Addr{}
		}
		err = s.Store.give(mac, at)
	}
	if err != nil {
		s.log().Error("adapter not saved", "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	model, old := "", false
	if u := agentForm.FindStringSubmatch(r.UserAgent()); u != nil {
		model, old = strings.TrimSpace(u[1]+" "+u[3]), u[2] == "1"
	}
	body := s.file(a, old)
	w.Header().Set("Content-Type", "text/xml")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "no-store")
	w.Write(body)
	if r.Method == http.MethodGet {
		s.log().Info("adapter fetched its settings", "mac", a.MAC, "model", model)
	}
}

// welcome tells whether somebody at this address may have the adapter's settings, with its passwords in them.
func (s *Settings) welcome(mac string, from netip.Addr) bool {
	if !s.Shared {
		return true
	}
	if !makers.MatchString(mac) {
		return false
	}
	if s.Where != nil {
		if at := s.Where(mac); at.IsValid() {
			return at == from
		}
	}
	// It isn't there right now. With a new address it looks like a stranger, but it would be locked out without this.
	at := s.Store.at(mac)
	return !at.IsValid() || at == from || s.Where != nil
}

// note writes down once what else was asked for: the first real adapter may well want another name.
func (s *Settings) note(what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.noted[what] || len(s.noted) >= 100 {
		return
	}
	if s.noted == nil {
		s.noted = map[string]bool{}
	}
	s.noted[what] = true
	s.log().Info("asked for something we don't have", "what", what)
}

func (s *Settings) log() *slog.Logger {
	if s.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.Log
}

// file writes the settings. The numbers are Grandstream's own names for them. Those marked * were only seen in lists
// for the older model, so they still have to be confirmed on a V2. The others are in Grandstream's notes for the V2, or
// other projects use them on real ones. An adapter skips numbers it does not know.
func (s *Settings) file(a Adapter, old bool) []byte {
	p := a.Ports[0]
	delay, ask, dhcp := 0, 0, 1
	if s.Shared {
		dhcp = 0
		ask = 1 // the router may give us another address one day. Then the adapter finds us again when it restarts
	}
	if s.Phone.DialFirst {
		delay = 4
	}
	type v struct {
		p     int
		value any
	}
	vs := []v{
		// Its own web page and the way it gets its settings.
		{2, a.Admin},  // password of the web page. A V2 forgets every change when it restarts until this is changed
		{22665, 0},    // so nobody is asked for a new one
		{1409, 0},     // no remote control by the maker's cloud
		{1414, ask},   // ask around who has its settings
		{276, 1},      // * no SSH
		{237, s.Host}, // settings come from us
		{192, s.Host}, // and so would firmware, so it stays as it is
		{212, 1},      // * over plain HTTP. There is nothing secret on a cable, and at home nobody has a certificate for us
		{22296, 0},    // no updates by itself
		{145, dhcp},   // our DHCP answer says where the settings are. A home router's may say something else
		// The phone line.
		{271, 1},             // the line is in use
		{4595, 1},            // the socket is on. It is off by default since V2 firmware 1.0.7.5
		{47, s.SIP.String()}, // where the Box is
		{35, p.User}, {36, p.User}, {34, p.Password}, {3, "Ahoy"},
		{31, 1}, {32, 1}, // report once a minute
		{109, 1}, // * works even before the first report
		{130, 0}, // UDP
		{40, 5060}, {20501, 0},
		{52, 0}, // no address translation in between
		// The end of a call: a short break of the current in the line, as from a phone company. An answering machine
		// stops recording then, and a V2 is said to lose its hearing for keys without it.
		{892, 1}, {856, 500}, // * 856
		// Lifting the handset calls the Box.
		{71, liftNumber},  // *
		{4045, delay},     // * seconds the adapter's own dial tone gets first
		{20521, 1},        // read rotary dials
		{191, 0}, {91, 1}, // * 91: no star codes and no call waiting of its own
		{4424, 1}, {74, 1}, // * 74: a tap on the hook is a message for us
		// Sound and digits: digits as events of their own, sound in one simple format that every step understands.
		{850, 101}, {851, 102}, {852, 100}, {79, 101},
		{57, 0}, {58, 0}, {59, 0}, {60, 0}, {61, 0}, {62, 0}, {46, 0}, // *
		{37, 2}, {50, 0}, // * 20 ms at a time, also when it is quiet
		// Ringing.
		{4234, ringPower(s.Phone.RingVolts, old)},
		{185, 120}, // we stop the ringing ourselves
		{853, 0},   // * the caller's name the American way
	}
	if s.Zone != nil && s.Zone() != nil {
		vs = append(vs, v{143, 0}, v{64, "customize"}, v{246, zoneRule(s.Zone(), time.Now())}) // *
		if s.Shared && !old {
			// A fresh start each night: other people's V2s sometimes froze after weeks, and this way it finds us again
			// when the router has given us another address.
			vs = append(vs, v{21929, 1}, v{21930, 4})
		}
	}
	var b bytes.Buffer
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<gs_provision version=\"1\">\n")
	fmt.Fprintf(&b, "<mac>%s</mac>\n<config version=\"1\">\n", a.MAC)
	for _, x := range vs {
		fmt.Fprintf(&b, "<P%d>", x.p)
		xml.EscapeText(&b, []byte(fmt.Sprint(x.value)))
		fmt.Fprintf(&b, "</P%d>\n", x.p)
	}
	b.WriteString("</config>\n</gs_provision>\n")
	return b.Bytes()
}

// ringPower is 45, 50 or 55 volts on a V2. The older model only knows normal and high.
func ringPower(volts int, old bool) int {
	switch {
	case volts <= 45:
		return 0
	case old:
		return 1
	case volts <= 50:
		return 3
	}
	return 4
}

// zoneRule writes a time zone the way adapters want it, for example "STD+5DST+4,M3.2.0/02:00:00,M11.1.0/02:00:00".
func zoneRule(z *time.Location, now time.Time) string {
	offset := func(t time.Time) string { // counts to the west
		_, s := t.In(z).Zone()
		sign := "-"
		if s <= 0 {
			sign, s = "+", -s
		}
		if s%3600 == 0 {
			return fmt.Sprintf("%s%d", sign, s/3600)
		}
		return fmt.Sprintf("%s%d:%02d", sign, s/3600, s/60%60)
	}
	var std, dst time.Time // the next change to each
	for t := now; ; {
		_, end := t.In(z).ZoneBounds()
		if end.IsZero() || end.After(now.AddDate(1, 1, 0)) {
			break
		}
		if end.In(z).IsDST() {
			dst = end
		} else {
			std = end
		}
		t = end
	}
	if std.IsZero() || dst.IsZero() {
		return "STD" + offset(now)
	}
	rule := func(change time.Time) string {
		_, before := change.Add(-time.Second).In(z).Zone()
		t := change.UTC().Add(time.Duration(before) * time.Second) // what the clock on the wall says just then
		week := (t.Day() + 6) / 7
		if t.AddDate(0, 0, 7).Month() != t.Month() {
			week = 5 // the last one
		}
		return fmt.Sprintf("M%d.%d.%d/%s", t.Month(), week, t.Weekday(), t.Format("15:04:05"))
	}
	return "STD" + offset(std) + "DST" + offset(dst) + "," + rule(dst) + "," + rule(std)
}
