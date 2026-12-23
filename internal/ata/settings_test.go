package ata

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"unicode"
)

func TestSettings(t *testing.T) {
	store, _ := OpenStore("")
	s := &Settings{Store: store, SIP: netip.MustParseAddrPort("10.77.0.1:5060"), Host: "10.77.0.1", From: netip.MustParsePrefix("10.77.0.0/24")}
	get := func(path, from, agent string) (int, map[string]string) {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = from
		r.Header.Set("User-Agent", agent)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 {
			return w.Code, nil
		}
		var f struct {
			MAC    string `xml:"mac"`
			Config struct {
				Items []struct {
					XMLName xml.Name
					Text    string `xml:",chardata"`
				} `xml:",any"`
			} `xml:"config"`
		}
		if err := xml.Unmarshal(w.Body.Bytes(), &f); err != nil {
			t.Fatal(err)
		}
		p := map[string]string{"mac": f.MAC}
		for _, i := range f.Config.Items {
			if _, twice := p[i.XMLName.Local]; twice {
				t.Errorf("%s is there twice", i.XMLName.Local)
			}
			p[i.XMLName.Local] = i.Text
		}
		return 200, p
	}
	const v2, v1 = "Grandstream Model HW HT801 V2.0A SW 1.0.15.1 DevId c074ad123456", "Grandstream Model HW HT801 V1.5B SW 1.0.43.11 DevId c074ad123456"
	_, p := get("/cfgC074AD123456.xml", "10.77.0.10:4000", v2)
	a, _ := store.Adapter("c074ad123456", 1)
	for k, want := range map[string]string{"mac": "c074ad123456", "P47": "10.77.0.1:5060", "P35": a.Ports[0].User, "P34": a.Ports[0].Password,
		"P2": a.Admin, "P271": "1", "P4595": "1", "P71": "0000", "P4045": "0", "P20521": "1", "P1409": "0", "P4234": "0", "P237": "10.77.0.1"} {
		if p[k] != want {
			t.Errorf("%s is %q, not %q", k, p[k], want)
		}
	}
	if !strings.ContainsFunc(a.Admin, unicode.IsUpper) || !strings.ContainsFunc(a.Admin, unicode.IsLower) || !strings.ContainsFunc(a.Admin, unicode.IsDigit) {
		t.Errorf("the adapter won't take the password %q", a.Admin)
	}
	s.Phone = Phone{RingVolts: 50, DialFirst: true}
	if _, p = get("/cfgc074ad123456.xml", "10.77.0.10:4000", v2); p["P4234"] != "3" || p["P4045"] != "4" {
		t.Errorf("ring power %s, delay %s", p["P4234"], p["P4045"])
	}
	if _, p = get("/cfgc074ad123456.xml", "10.77.0.10:4000", v1); p["P4234"] != "1" {
		t.Errorf("ring power %s on the older model", p["P4234"])
	}
	for path, want := range map[string]int{"/cfgc074ad123456": 404, "/cfg.xml": 404, "/": 404, "/cfght801.xml": 404, "/../cfgc074ad123456.xml": 404, "/fw/ht801fw.bin": 404} {
		if c, _ := get(path, "10.77.0.10:4000", v2); c != want {
			t.Errorf("%s: %d", path, c)
		}
	}
	if c, _ := get("/cfgc074ad123456.xml", "192.168.1.9:4000", v2); c != 403 {
		t.Errorf("a stranger got %d", c)
	}
	if c, _ := get("//cfgc074ad123456.xml", "10.77.0.10:4000", v2); c != 200 {
		t.Errorf("two slashes: %d", c)
	}
	if len(store.list) != 1 {
		t.Errorf("%d adapters", len(store.list))
	}
	// On a shared network only the first one to ask gets the passwords, and nobody can fill the store.
	s.Shared = true
	for from, want := range [...]int{200, 403, 200} {
		if c, _ := get("/cfgc074ad123456.xml", [...]string{"10.77.0.10:4000", "10.77.0.11:4000", "10.77.0.10:4001"}[from], v2); c != want {
			t.Errorf("shared network, step %d: %d", from, c)
		}
	}
	// The adapter has a new address: as long as it still answers at the old one, this is somebody else. We know that also
	// after a restart.
	online := true
	was := netip.MustParseAddr("10.77.0.10")
	s = &Settings{Store: store, SIP: s.SIP, Host: s.Host, From: s.From, Shared: true}
	if c, _ := get("/cfgc074ad123456.xml", "10.77.0.11:4000", v2); c != 403 {
		t.Errorf("a stranger after a restart: %d", c)
	}
	s.Where = func(mac string) netip.Addr {
		if !online || mac != "c074ad123456" {
			return netip.Addr{}
		}
		return was
	}
	for step, want := range [...]int{403, 200, 403} {
		if step == 1 {
			online = false
		}
		if c, _ := get("/cfgc074ad123456.xml", [...]string{"10.77.0.11:4000", "10.77.0.11:4000", "10.77.0.10:4000"}[step], v2); c != want {
			t.Errorf("new address, step %d: %d", step, c)
		}
		online, was = true, netip.MustParseAddr([...]string{"10.77.0.10", "10.77.0.11", "10.77.0.11"}[step])
	}
	if c, _ := get("/cfg001122334455.xml", "10.77.0.12:4000", v2); c != 403 || store.has("001122334455") {
		t.Errorf("something that isn't an adapter: %d", c)
	}
	// In front of another web server: only what belongs to an adapter stays here.
	page := s.Before(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(299) }))
	for _, x := range []struct {
		path, agent string
		want        int
	}{{"/", "Mozilla/5.0", 299}, {"/config", "Mozilla/5.0", 299}, {"/cfgc074ad123456.xml", v2, 200}, {"/ht801v2fw.bin", v2, 404}, {"/", v2, 404}, {"/cfgc074ad123456.xml", "", 200}} {
		r := httptest.NewRequest("GET", x.path, nil)
		r.RemoteAddr = "10.77.0.11:4000"
		r.Header.Set("User-Agent", x.agent)
		w := httptest.NewRecorder()
		page.ServeHTTP(w, r)
		if w.Code != x.want {
			t.Errorf("%s for %.12q: %d, not %d", x.path, x.agent, w.Code, x.want)
		}
	}
	for i := range 20 {
		get(fmt.Sprintf("/cfgc074ad0000%02x.xml", i), "10.77.0.66:4000", v2)
	}
	s.Shared = false
	for i := range 20 {
		get(fmt.Sprintf("/cfg0000000001%02x.xml", i), "10.77.0.66:4000", v2)
	}
	if len(store.list) != maxAdapters {
		t.Errorf("%d adapters", len(store.list))
	}
}
