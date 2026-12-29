package gangway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/web"
)

// fake is a box that only notes what it is told.
type fake struct {
	did string
	err error
	ill bool

	trial Trial
}

func (f *fake) Well() error {
	if f.ill {
		return errors.New("ill")
	}
	return nil
}

func (f *fake) Trial() Trial { return f.trial }

func (f *fake) State(*http.Request) State { return State{Version: "test"} }
func (f *fake) note(s string) error       { f.did = s; return f.err }
func (f *fake) Ring()                     { f.did = "ring" }
func (f *fake) Look(context.Context) error {
	return f.note("look")
}
func (f *fake) Install(a, p string) error                     { return f.note("install " + a + " " + p) }
func (f *fake) Address() error                                { return f.note("address") }
func (f *fake) There(_ context.Context, s string) error       { return f.note("there " + s) }
func (f *fake) Renew() error                                  { return f.note("renew") }
func (f *fake) Lost(http.ResponseWriter, *http.Request) error { return f.note("lost") }
func (f *fake) Welcome() error                                { return f.note("welcome") }
func (f *fake) Restore(_ context.Context, password string, copied io.Reader) error {
	b, err := io.ReadAll(copied)
	return errors.Join(f.note("restore "+password+" "+string(b)), err)
}

func ask(h http.Handler, method, url, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestPage(t *testing.T) {
	f := &fake{}
	h := Handler(f, web.App(), func(host string) bool { return host == Name })
	for _, path := range []string{"/", "/box.js", "/box.css", "/js/ui.js", "/js/qr.js", "/css/app.css", "/fonts/fonts.css", "/img/favicon.svg", "/state"} {
		if w := ask(h, "GET", "http://"+Name+path, ""); w.Code != http.StatusOK || w.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	if b := ask(h, "GET", "http://"+Name+"/", "").Body.String(); !strings.Contains(b, "/box.js") {
		t.Errorf("the first page is another one: %.200s", b)
	}

	if w := ask(h, "POST", "http://"+Name+"/install", `{"adapter":"0A:0B:0C","password":"pw"}`); w.Code != http.StatusOK || f.did != "install 0A:0B:0C pw" {
		t.Errorf("install: %d %s, did %q", w.Code, w.Body, f.did)
	}
	form := "--x\r\nContent-Disposition: form-data; name=\"password\"\r\n\r\npw\r\n--x\r\nContent-Disposition: form-data; name=\"copy\"; filename=\"a.ahoy\"\r\n\r\neverything\r\n--x--\r\n"
	if w := ask(h, "POST", "http://"+Name+"/restore", form, "Content-Type", "multipart/form-data; boundary=x"); w.Code != http.StatusOK || f.did != "restore pw everything" {
		t.Errorf("restore: %d %s, did %q", w.Code, w.Body, f.did)
	}
	f.did = ""
	for _, bad := range []string{"", "everything", strings.Replace(form, "password", "word", 1), strings.Replace(form, `"copy"`, `"other"`, 1)} {
		if w := ask(h, "POST", "http://"+Name+"/restore", bad, "Content-Type", "multipart/form-data; boundary=x"); w.Code != http.StatusBadRequest || f.did != "" {
			t.Errorf("restore with %q: %d, did %q", bad, w.Code, f.did)
		}
	}
	for _, c := range []struct {
		ill  bool
		code int
	}{{false, http.StatusOK}, {true, http.StatusServiceUnavailable}} {
		f.ill = c.ill
		if w := ask(h, "GET", "http://"+Name+"/healthz", ""); w.Code != c.code {
			t.Errorf("ill %t: %d %s", c.ill, w.Code, w.Body)
		}
	}
	for _, x := range []Trial{{}, {Phone: true}, {Wait: true, Lost: true}, {true, true, true}} {
		f.trial = x
		if w := ask(h, "GET", "http://"+Name+"/healthz", ""); ReadTrial(w.Header().Get(TrialHeader)) != x || len(w.Header().Values(TrialHeader)) > 0 != (x != Trial{}) {
			t.Errorf("%+v arrives as %q", x, w.Header().Get(TrialHeader))
		}
	}
	f.err = Sorry("Not now.")
	if w := ask(h, "POST", "http://"+Name+"/address", `{}`); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "Not now.") {
		t.Errorf("a reason for people: %d %s", w.Code, w.Body)
	}
	f.err = errors.New("disk 7 is on fire")
	if w := ask(h, "POST", "http://"+Name+"/address", `{}`); w.Code != http.StatusConflict || strings.Contains(w.Body.String(), "disk") {
		t.Errorf("a reason for the log: %d %s", w.Code, w.Body)
	}
}

// A copy may take longer than anything else a browser sends, as long as something comes.
func TestASlowCopy(t *testing.T) {
	f := &fake{}
	s := httptest.NewUnstartedServer(Handler(f, web.App(), func(string) bool { return true }))
	s.Config.ReadTimeout = 200 * time.Millisecond
	s.Start()
	defer s.Close()
	in, out := io.Pipe()
	go func() {
		for _, x := range strings.SplitAfter("--x\r\nContent-Disposition: form-data; name=\"password\"\r\n\r\npw\r\n--x\r\nContent-Disposition: form-data; name=\"copy\"\r\n\r\none two three\r\n--x--\r\n", " ") {
			_, _ = io.WriteString(out, x)
			time.Sleep(80 * time.Millisecond)
		}
		_ = out.Close()
	}()
	r, err := http.Post(s.URL+"/restore", "multipart/form-data; boundary=x", in)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK || f.did != "restore pw one two three" {
		t.Errorf("%s, did %q", r.Status, f.did)
	}
}

// A page elsewhere, open in a browser at home, can't make that browser set up the box.
func TestOtherPagesStayOut(t *testing.T) {
	f := &fake{}
	h := Handler(f, web.App(), func(host string) bool { return host == Name })
	for name, w := range map[string]*httptest.ResponseRecorder{
		"another name for us": ask(h, "GET", "http://evil.example/state", ""),
		"another page":        ask(h, "POST", "http://"+Name+"/lost", `{}`, "Origin", "https://evil.example"),
		"another page's copy": ask(h, "POST", "http://"+Name+"/restore", "", "Origin", "https://evil.example", "Content-Type", "multipart/form-data; boundary=x"),
		"another site":        ask(h, "POST", "http://"+Name+"/lost", `{}`, "Sec-Fetch-Site", "cross-site"),
		"no JSON":             ask(h, "POST", "http://"+Name+"/lost", `password=x`),
		"only looking":        ask(h, "GET", "http://"+Name+"/lost", ""),
	} {
		if w.Code < 400 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if f.did != "" {
		t.Errorf("the box did %q", f.did)
	}
}

func TestHomeOnly(t *testing.T) {
	h := HomeOnly(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for from, ok := range map[string]bool{"192.168.1.7:5000": true, "10.0.0.9:1": true, "127.0.0.1:1": true, "[fe80::1]:1": true, "[::ffff:192.168.1.7]:5": true, "203.0.113.7:1": false, "[2001:db8::1]:1": false, "junk": false} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = from
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if (w.Code == http.StatusOK) != ok {
			t.Errorf("%s: %d", from, w.Code)
		}
	}
}
