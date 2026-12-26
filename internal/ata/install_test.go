package ata

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakePage plays the web page of an HT801 V2, as far as others have described it. Nobody here has seen a real one yet.
type fakePage struct {
	mu       sync.Mutex
	password string
	left     int
	session  string
	settings string
	restarts int
	rotate   bool   // a new session after each change, without telling
	mute     string // the end of an address that does its work without an answer, once
	http     *httptest.Server
}

func newFakePage(t *testing.T, tls bool) *fakePage {
	f := &fakePage{password: "abc12DEF", left: 5}
	if tls {
		f.http = httptest.NewTLSServer(f)
	} else {
		f.http = httptest.NewServer(f)
	}
	t.Cleanup(f.http.Close)
	return f
}

func (f *fakePage) port() int {
	u, _ := url.Parse(f.http.URL)
	n, _ := strconv.Atoi(u.Port())
	return n
}

func (f *fakePage) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	say := func(response string, body any) {
		if f.mute != "" && strings.HasSuffix(r.URL.Path, f.mute) {
			f.mute = ""
			panic(http.ErrAbortHandler)
		}
		json.NewEncoder(w).Encode(map[string]any{"response": response, "body": body})
	}
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	switch p := r.URL.Path; p {
	case "/cgi-bin/dologin":
		b, _ := base64.StdEncoding.DecodeString(r.FormValue("P2"))
		switch {
		case f.left == 0:
			say("error", "locked")
		case r.FormValue("username") != "admin" || string(b) != f.password:
			if f.left--; f.left == 0 {
				say("error", "locked")
				return
			}
			say("error", fmt.Sprint("remain", f.left))
		default:
			f.left, f.session = 5, fmt.Sprint(time.Now().UnixNano())
			say("success", map[string]any{"session_token": f.session, "role": "admin"})
		}
	case "/cgi-bin/api-change_default_password", "/cgi-bin/restore_cfg", "/cgi-bin/rs":
		if r.FormValue("session_token") != f.session || f.session == "" {
			say("error", "invalid session")
			return
		}
		switch p {
		case "/cgi-bin/rs":
			f.restarts++
			f.session = ""
			say("success", nil)
		case "/cgi-bin/restore_cfg":
			g, _, err := r.FormFile("cfg_file")
			if err != nil {
				w.WriteHeader(500)
				io.WriteString(w, "<html>")
				return
			}
			b, _ := io.ReadAll(g)
			f.settings = string(b)
			if f.rotate {
				f.session = "another"
			}
			say("success", map[string]string{"status": "needreboot"})
		default:
			n := r.FormValue("new_pwd")
			if r.FormValue("cur_pwd") != f.password || len(n) < 8 || len(n) > 20 || !strings.ContainsAny(n, "0123456789") || strings.ToLower(n) == n || strings.ToUpper(n) == n {
				say("error", map[string]string{"reason": "bad password"})
				return
			}
			f.password = n
			if f.rotate {
				f.session = "another"
				say("success", nil)
				return
			}
			say("success", map[string]string{"session_token": f.session})
		}
	default:
		w.WriteHeader(404)
	}
}

func TestInstall(t *testing.T) {
	const mac = "ec74d7123456"
	for name, tls := range map[string]bool{"safe": true, "plain": false} {
		t.Run(name, func(t *testing.T) {
			page := newFakePage(t, tls)
			page.rotate = tls
			store, _ := OpenStore(t.TempDir() + "/adapters.json")
			s := &Settings{Store: store, SIP: netip.MustParseAddrPort("127.0.0.1:5060"), Host: "127.0.0.1", From: netip.MustParsePrefix("127.0.0.0/8"), Shared: true,
				webPorts: [2]int{page.port(), page.port()}}
			f := Found{MAC: mac, Addr: netip.MustParseAddr("127.0.0.1")}
			try := func(label string) error { return s.Install(context.Background(), f, label) }

			var wrong WrongPassword
			if err := try("somethingElse1"); !errors.As(err, &wrong) || wrong.Left != 4 || !store.Empty() {
				t.Fatal(err, "and it is ours:", !store.Empty())
			}
			if err := try(" abc12DEF\n"); err != nil {
				t.Fatal(err)
			}
			a, _ := store.Adapter(mac, 1)
			if page.password != a.Admin || !a.Taken || page.restarts != 1 || !strings.Contains(page.settings, "<P34>"+a.Ports[0].Password+"</P34>") {
				t.Errorf("%+v is %+v", page, a)
			}
			page.settings = ""
			if err := try(""); err != nil || page.settings == "" { // a second time nobody has to type anything
				t.Error("again:", err)
			}
			page.password = "abc12DEF" // somebody has reset it, and mistypes the password on the label
			for _, left := range []int{3, 2, 1} {
				if err := try("abc12DEE"); !errors.As(err, &wrong) || wrong.Left != left {
					t.Error("after a reset:", err, wrong)
				}
			}
			if err := try("abc12DEF"); err != nil || page.password != a.Admin {
				t.Error("after a reset:", err)
			}
			// The answer gets lost after the work is done, or our program ends there.
			for _, at := range []string{"rs", "api-change_default_password", "restore_cfg"} {
				page.password, page.mute = "abc12DEF", at
				s.refused = nil
				err := try("abc12DEF")
				if (at == "rs") != (err == nil) {
					t.Error("no answer from", at, err)
				}
				s.refused = nil
				if err := try("abc12DEF"); err != nil || page.password != a.Admin {
					t.Error("after no answer from", at, err)
				}
			}
			page.left = 0
			if err := try("abc12DEF"); !errors.Is(err, ErrLocked) {
				t.Error("locked:", err)
			}
			page.http.Close()
			if err := try("abc12DEF"); !errors.Is(err, ErrSilent) {
				t.Error("gone:", err)
			}
			for what, x := range map[string]Found{
				"another maker": {MAC: "001122334455", Addr: f.Addr}, "another network": {MAC: mac, Addr: netip.MustParseAddr("192.168.1.9")},
			} {
				if err := s.Install(context.Background(), x, "abc12DEF"); err == nil || errors.Is(err, ErrSilent) {
					t.Error(what, err)
				}
			}
		})
	}
}

// A page that isn't an adapter's must not confuse us.
func TestInstallElsewhere(t *testing.T) {
	for _, body := range []string{"", "<html>", "[]", "{}", `{"response":7}`, `{"response":"success"}`, `{"response":"success","body":{"session_token":""}}`, strings.Repeat("a", 2<<20)} {
		x := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }))
		u, _ := url.Parse(x.URL)
		n, _ := strconv.Atoi(u.Port())
		store, _ := OpenStore("")
		s := &Settings{Store: store, From: netip.MustParsePrefix("127.0.0.0/8"), webPorts: [2]int{n, n}}
		if err := s.Install(context.Background(), Found{MAC: "ec74d7123456", Addr: netip.MustParseAddr("127.0.0.1")}, "abc12DEF"); err == nil {
			t.Errorf("%.40q is fine", body)
		}
		x.Close()
	}
}

func TestReadNeighbors(t *testing.T) {
	for system, table := range map[string]string{
		"linux":   "IP address       HW type     Flags       HW address            Mask     Device\n192.168.1.1      0x1         0x2         11:22:33:44:55:66     *        eth0\n192.168.1.44     0x1         0x2         c0:74:ad:0a:0b:0c     *        eth0\n192.168.1.45     0x1         0x0         00:00:00:00:00:00     *        eth0\n",
		"windows": "\r\nInterface: 192.168.1.20 --- 0x7\r\n  Internet Address      Physical Address      Type\r\n  192.168.1.1           11-22-33-44-55-66     dynamic\r\n  192.168.1.44          c0-74-ad-0a-0b-0c     dynamic\r\n  224.0.0.22            01-00-5e-00-00-16     static\r\n",
		"macOS":   "fritz.box (192.168.1.1) at 11:22:33:44:55:66 on en0 ifscope [ethernet]\n? (192.168.1.44) at c0:74:ad:a:b:c on en0 ifscope [ethernet]\n? (192.168.1.45) at (incomplete) on en0 ifscope [ethernet]\n",
	} {
		fs := readNeighbors(table)
		if len(fs) != 1 || fs[0] != (Found{MAC: "c074ad0a0b0c", Addr: netip.MustParseAddr("192.168.1.44")}) {
			t.Error(system, fs)
		}
	}
}

// A router has given the adapter a new address, and the computer's list has both.
func TestTwoAddresses(t *testing.T) {
	const line = "192.168.1.%d     0x1         %s         c0:74:ad:0a:0b:0c     *        eth0\n"
	fs := readNeighbors(fmt.Sprintf(line+line+line+line, 44, "0x0", 45, "0x2", 46, "0x2", 46, "0x2"))
	if len(fs) != 2 || fs[0].Addr != netip.MustParseAddr("192.168.1.45") || fs[1].Addr != netip.MustParseAddr("192.168.1.46") {
		t.Error(fs)
	}
	page := newFakePage(t, false)
	s := &Settings{webPorts: [2]int{1, page.port()}}
	if !s.answers(t.Context(), netip.MustParseAddr("127.0.0.1")) || s.answers(t.Context(), netip.MustParseAddr("127.0.0.2")) {
		t.Error("the wrong one answers")
	}
}

func TestZoneRule(t *testing.T) {
	for zone, want := range map[string]string{
		"America/New_York":    "STD+5DST+4,M3.2.0/02:00:00,M11.1.0/02:00:00",
		"America/Los_Angeles": "STD+8DST+7,M3.2.0/02:00:00,M11.1.0/02:00:00",
		"America/Phoenix":     "STD+7",
		"America/St_Johns":    "STD+3:30DST+2:30,M3.2.0/02:00:00,M11.1.0/02:00:00",
		"Pacific/Honolulu":    "STD+10",
		"Europe/Berlin":       "STD-1DST-2,M3.5.0/02:00:00,M10.5.0/03:00:00",
		"Australia/Sydney":    "STD-10DST-11,M10.1.0/02:00:00,M4.1.0/03:00:00",
		"Asia/Kolkata":        "STD-5:30",
		"UTC":                 "STD+0",
	} {
		z, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		for _, now := range []string{"2026-12-23", "2027-07-04", "2028-03-01", "2029-11-03"} {
			n, _ := time.Parse(time.DateOnly, now)
			if got := zoneRule(z, n); got != want {
				t.Errorf("%s on %s: %s, not %s", zone, now, got, want)
			}
		}
	}
	store, _ := OpenStore("")
	a, _ := store.Adapter("ec74d7123456", 1)
	ny, _ := time.LoadLocation("America/New_York")
	s := &Settings{Shared: true, Zone: func() *time.Location { return ny }}
	for _, w := range []string{"<P246>STD+5DST+4,M3.2.0/02:00:00,M11.1.0/02:00:00</P246>", "<P21929>1</P21929>", "<P892>1</P892>", "<P145>0</P145>"} {
		if !bytes.Contains(s.file(a, false), []byte(w)) {
			t.Error("no", w)
		}
	}
	s.Zone = func() *time.Location { return nil }
	if bytes.Contains(s.file(a, false), []byte("P21929")) {
		t.Error("a restart at a time nobody knows")
	}
}
