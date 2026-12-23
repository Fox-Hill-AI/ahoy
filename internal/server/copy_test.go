package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/chest"
)

func TestCopy(t *testing.T) {
	name, words, broken := filepath.Join(t.TempDir(), "locked"), "", error(nil)
	v := newSite(t, Config{Box: "box", Copy: func(_ context.Context, password string) (string, error) {
		if broken != nil {
			return "", broken
		}
		words = password
		return name, os.WriteFile(name, []byte("everything"), 0o600)
	}})
	dad := v.setup("Harbor Street", "Dad")
	mia := dad.child("Mia")
	kid := dad.pair(mia, "app")
	pass := answer{"password": "nine purple boats"}
	kid.do("POST", "/api/v1/copy", pass, 403)
	dad.do("POST", "/api/v1/copy", answer{"password": "  short   "}, 400)
	if h := dad.helm(); words != "" || h.Server.Copied != nil {
		t.Fatalf("made a copy with %q, at %v", words, h.Server.Copied)
	}

	path := "/api/v1/" + dad.do("POST", "/api/v1/copy", pass, 200)["path"].(string)
	if words != "nine purple boats" {
		t.Errorf("the password is %q", words)
	}
	if dad.helm().Server.Copied != nil {
		t.Error("counts before anybody has it")
	}
	kid.do("GET", path, nil, 403)
	v.browser().do("GET", path, nil, 401)
	dad.do("GET", path+"x", nil, 404)
	co := v.browser()
	co.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("captain", "", "Mom"), "name": "Mom"}, 200)
	co.do("GET", path, nil, 404) // the copy is for the phone that asked for it

	r, err := http.NewRequest("GET", v.url+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := dad.c.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(w.Body)
	w.Body.Close()
	if d := w.Header.Get("Content-Disposition"); string(b) != "everything" || !strings.HasPrefix(d, `attachment; filename="ahoy-copy-2`) || !strings.HasSuffix(d, `.ahoy"`) {
		t.Errorf("got %q, %s", b, d)
	}
	for end := time.Now().Add(5 * time.Second); dad.helm().Server.Copied == nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the Helm doesn't know about the copy")
		}
	}

	// A new one takes the place of the old one, also when it doesn't work.
	broken = errors.New("disk 7 is on fire")
	dad.do("POST", "/api/v1/copy", pass, 500)
	dad.do("GET", path, nil, 404)
	broken = chest.ErrFull
	dad.do("POST", "/api/v1/copy", pass, 507)
	broken = nil
	dad.do("POST", "/api/v1/copy", pass, 200)

	// Another family on this box has its own Helm, but not the box.
	kim := v.browser()
	kim.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("friend", mia, "Leo"), "name": "Kim", "home": "Lantern Lane", "child": "Leo"}, 200)
	kim.do("POST", "/api/v1/copy", pass, 403)
	if h := kim.helm(); h.Server.Copied != nil {
		t.Error("another family hears of the copy")
	}
}
