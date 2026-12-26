package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/chest"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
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

	if !v.s.Quiet() {
		t.Error("the copy only lies there, and no update can start")
	}
	v.s.mu.Lock()
	v.s.taking = 1
	v.s.mu.Unlock()
	if v.s.Quiet() {
		t.Error("an update would cut off a copy on its way")
	}
	v.s.mu.Lock()
	v.s.taking = 0
	v.s.mu.Unlock()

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

// Where people save copies, messages stop while there is still room for one.
func TestThereIsAlwaysRoomForACopy(t *testing.T) {
	v := newSite(t, Config{Box: "box", Copy: func(context.Context, string) (string, error) { return "", chest.ErrFull }})
	dad := v.setup("Harbor Street", "Dad")
	v.s.free = func() (int64, bool) { return littleRoom + 2*v.db.Size() - 1, true }
	if !dad.helm().Server.Full {
		t.Error("goes on until no copy fits")
	}
	v.s.free = func() (int64, bool) { return littleRoom + 2*v.db.Size(), true }
	if dad.helm().Server.Full {
		t.Error("stops too soon")
	}
}

// After an old copy, the captains hear that phones and people may be back, until one of them has looked.
func TestAnOldCopyIsBack(t *testing.T) {
	v := newSite(t, Config{Box: "box"})
	dad := v.setup("Harbor Street", "Dad")
	mia := dad.child("Mia")
	kid := dad.pair(mia, "app")
	kim := v.browser()
	kim.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("friend", mia, "Leo"), "name": "Kim", "home": "Lantern Lane", "child": "Leo"}, 200)
	if err := v.db.Do(func(tx *store.Tx) error { return tx.Set(store.RestoredKey, []byte("2026-12-20T18:00:00Z")) }); err != nil {
		t.Fatal(err)
	}
	if at := dad.helm().Server.Restored; at == nil || at.Day() != 20 {
		t.Errorf("Dad sees %v", at)
	}
	if at := kim.helm().Server.Restored; at != nil {
		t.Errorf("another family sees %v", at)
	}
	kid.do("DELETE", "/api/v1/restored", nil, 403)
	kim.do("DELETE", "/api/v1/restored", nil, 403)
	dad.do("DELETE", "/api/v1/restored", nil, 200)
	if at := dad.helm().Server.Restored; at != nil {
		t.Errorf("still says %v", at)
	}
}

// Whoever says to have lost all phones may be somebody else, so the captains hear of it at once. And whoever has proved
// who they are gets in, also without the four digits.
func TestAllLost(t *testing.T) {
	v := newSite(t, Config{Box: "box"})
	dad := v.setup("Harbor Street", "Dad")
	kid := dad.pair(dad.child("Mia"), "app")
	co := v.browser()
	co.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("captain", "", "Mom"), "name": "Mom"}, 200)
	dad.do("PUT", "/api/v1/helm/code", answer{"code": "2580"}, 200)
	mom, mia := co.open(false), kid.open(false)
	defer mom.close()
	defer mia.close()
	mom.until(protocol.PhoneIs)
	mia.until(protocol.PhoneIs)

	v.s.AllLost()
	if b := mom.until(protocol.Bell); b.Why != "alert" || !strings.Contains(b.Say, "don’t sign in at Tailscale now") {
		t.Errorf("Mom hears %+v", b)
	}
	mia.up(protocol.Up{Type: protocol.Ping})
	if d := mia.when(func(d protocol.Down) bool { return d.Type == protocol.Pong || d.Type == protocol.Bell }); d.Type == protocol.Bell {
		t.Errorf("Mia hears %+v", d)
	}

	token, err := v.s.OwnerLink()
	if err != nil {
		t.Fatal(err)
	}
	back := v.browser()
	back.do("POST", "/api/v1/invite/use", answer{"token": token}, 200)
	h := back.helm() // it asks for no digits
	if n := len(person(t, h, "Dad").Devices); n != 2 || h.Home.Code {
		t.Errorf("Dad has %d phones, and digits %t", n, h.Home.Code)
	}
	var list []store.Change
	if err := v.db.Do(func(tx *store.Tx) (err error) { list, err = tx.Changes(h.Home.ID, changeLines); return err }); err != nil {
		t.Fatal(err)
	}
	said := fmt.Sprint(list)
	if !strings.Contains(said, "lost all their phones") || !strings.Contains(said, "signed in at Tailscale") {
		t.Errorf("the changes say %s", said)
	}
}

func TestCloseSetup(t *testing.T) {
	v := newSite(t, Config{})
	token, err := SetupToken(v.db)
	if err != nil {
		t.Fatal(err)
	}
	if free, err := CloseSetup(v.db); !free || err != nil {
		t.Errorf("got %t, %v", free, err)
	}
	v.browser().do("POST", "/api/v1/setup", answer{"token": token, "name": "Dad", "home": "Harbor Street"}, 403)
	v.setup("Harbor Street", "Dad")
	if free, err := CloseSetup(v.db); free || err != nil {
		t.Errorf("with a family: %t, %v", free, err)
	}
}
