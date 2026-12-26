package gangway

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/nacl/box"

	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
	"github.com/Fox-Hill-AI/ahoy/web"
)

type fakeHarbor struct {
	is  mooring.State
	did string
	err error
}

func (f *fakeHarbor) State(context.Context) (mooring.State, error) { return f.is, nil }
func (f *fakeHarbor) Open(context.Context) error                   { f.did = "open"; return f.err }
func (f *fakeHarbor) Join(_ context.Context, name, password string) error {
	f.did = "join " + name + " " + password
	return f.err
}

// from asks as somebody on the box's own Wi-Fi does.
func from(h http.Handler, who, method, url, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	r.RemoteAddr = who
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const guest = "4.3.2.20:4000"

func TestOnOurOwnWifi(t *testing.T) {
	f := &fakeHarbor{is: mooring.State{Wifi: mooring.Open, Home: "The old one", Near: []mooring.Network{{Name: "Casa", Bars: 4, Locked: true}}, Tried: "Casa", Why: mooring.Password, Tries: 1}}
	h := Quay(f, web.App())
	for _, path := range []string{"/", "/box.js", "/box.css", "/nacl.js", "/js/ui.js", "/css/app.css", "/fonts/fonts.css", "/state"} {
		w := from(h, guest, "GET", "http://4.3.2.1"+path, "")
		if w.Code != http.StatusOK || w.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	// Cell phones look for the internet with these, and may not think that they found it.
	for _, url := range []string{"http://captive.apple.com/hotspot-detect.html", "http://connectivitycheck.gstatic.com/generate_204", "http://www.msftconnecttest.com/connecttest.txt", "http://ahoy.local/", "http://4.3.2.1.example.org/state"} {
		w := from(h, guest, "GET", url, "")
		if w.Code != http.StatusFound || w.Header().Get("Location") != "http://4.3.2.1/" || strings.Contains(w.Body.String(), "Success") || w.Body.Len() == 0 {
			t.Errorf("%s: %d %s", url, w.Code, w.Header().Get("Location"))
		}
	}
	// Nothing else is here, whoever asks: nothing about the family, and nothing that changes the box.
	for _, what := range []string{"ring", "look", "install", "address", "there", "renew", "lost", "welcome", "restore", "open"} {
		if w := from(h, guest, "POST", "http://4.3.2.1/"+what, "{}", "Content-Type", "application/json"); w.Code == http.StatusOK {
			t.Errorf("%s: %s", what, w.Body)
		}
	}
	for _, path := range []string{"/cfg.xml", "/cfgc074ad010203.xml", "/healthz", "/api/v1/me", "/sw.js.map"} {
		if w := from(h, guest, "GET", "http://4.3.2.1"+path, ""); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	var s map[string]any
	if err := json.Unmarshal(from(h, guest, "GET", "http://4.3.2.1/state", "").Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	for k := range s {
		if !strings.Contains(" own key near tried why tries ", " "+k+" ") {
			t.Errorf("everybody near can see %s: %v", k, s[k])
		}
	}
	// Somebody in the home network or on the cable has no business here.
	for _, who := range []string{"192.168.1.5:4000", "10.77.0.2:4000", "[::1]:4000", "nonsense"} {
		if w := from(h, who, "GET", "http://4.3.2.1/state", ""); w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", who, w.Code)
		}
	}
	if f.did != "" {
		t.Errorf("the box did: %s", f.did)
	}
}

func lock(t *testing.T, h http.Handler, in any) string {
	t.Helper()
	var s Ashore
	if err := json.Unmarshal(from(h, guest, "GET", "http://4.3.2.1/state", "").Body.Bytes(), &s); err != nil || len(s.Key) != 32 {
		t.Fatalf("%v, a key of %d", err, len(s.Key))
	}
	public, mine, err := box.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	l := locked{Key: public[:], Nonce: make([]byte, 24)}
	_, _ = rand.Read(l.Nonce)
	b, _ := json.Marshal(in)
	l.Box = box.Seal(nil, b, (*[24]byte)(l.Nonce), (*[32]byte)(s.Key), mine)
	b, _ = json.Marshal(l)
	return string(b)
}

func TestTheWifiPassword(t *testing.T) {
	f := &fakeHarbor{is: mooring.State{Wifi: mooring.Open}}
	h := Quay(f, web.App())
	send := func(body string, header ...string) (int, string) {
		w := from(h, guest, "POST", "http://4.3.2.1/join", body, append([]string{"Content-Type", "application/json"}, header...)...)
		var out struct{ Say string }
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out.Say
	}
	type in struct{ Name, Password string }

	if _, say := send(lock(t, h, in{"Casa", "short"})); !strings.Contains(say, "at least 8") || f.did != "" {
		t.Errorf("a short one: %q, %s", say, f.did)
	}
	if _, say := send(lock(t, h, in{"", "correct horse"})); say != "Type the name of your Wi-Fi." || f.did != "" {
		t.Errorf("no name: %q, %s", say, f.did)
	}
	good := lock(t, h, in{"Café", "correct horse"})
	if strings.Contains(good, "horse") {
		t.Fatal("it isn't locked")
	}
	if code, _ := send(good, "Origin", "http://example.org", "Sec-Fetch-Site", "cross-site"); code == http.StatusOK || f.did != "" {
		t.Errorf("from another page: %d, %s", code, f.did)
	}
	if code, say := send(good); code != http.StatusOK || say != "" || f.did != "join Café correct horse" {
		t.Errorf("%d %q, %s", code, say, f.did)
	}
	// It opens only once: afterwards there is another key.
	f.did = ""
	if _, say := send(good); !strings.Contains(say, "got lost") || f.did != "" {
		t.Errorf("once more: %q, %s", say, f.did)
	}
	for _, junk := range []string{"", "{}", `{"key":"AAAA","nonce":"AAAA","box":"AAAA"}`, `{"name":"Casa","password":"correct horse"}`} {
		if code, _ := send(junk); code != http.StatusBadRequest || f.did != "" {
			t.Errorf("%s: %d, %s", junk, code, f.did)
		}
	}
	f.err = errors.New("the program is gone")
	if _, say := send(lock(t, h, in{"Casa", "correct horse"})); say == "" || strings.Contains(say, "program") {
		t.Errorf("it says %q", say)
	}
}
