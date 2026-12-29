package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// These tests play people who mean harm: mostly the captain of another family on
// the same server, because that is the stranger who gets furthest.

// neighbors sets up two families whose kids are friends.
func twoFamilies(t *testing.T) (v *site, dad, eve *browser, juniper, imp string) {
	v = newSite(t, Config{})
	dad = v.setup("Harbor Street", "Dad")
	juniper = dad.child("Juniper")
	eve = v.browser()
	eve.do("POST", "/api/v1/invite/use", answer{"token": dad.invite("friend", juniper, "Imp"), "name": "Eve", "home": "Den", "child": "Imp"}, 200)
	dad.meet(juniper, "Imp")
	imp = person(t, eve.helm(), "Imp").ID
	return v, dad, eve, juniper, imp
}

// code is what a request is answered with, whatever that is.
func (b *browser) code(method, path, body string) int {
	b.t.Helper()
	q, _ := http.NewRequest(method, b.url+path, strings.NewReader(body))
	q.Header.Set("Content-Type", "application/json")
	res, err := b.c.Do(q)
	if err != nil {
		b.t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func TestNobodyTriesOutCodes(t *testing.T) {
	_, _, eve, _, imp := twoFamilies(t)
	for _, path := range []string{"/api/v1/pair/look", "/api/v1/pair/decide"} {
		eve.s.limits.left = nil
		tries := 0
		for ; tries < 100 && eve.code("POST", path, `{"code":"000000","person":"`+imp+`"}`) != http.StatusTooManyRequests; tries++ {
		}
		if tries > 20 {
			t.Errorf("%s: %d tries in a row", path, tries)
		}
	}
}

func TestOneVisitorCannotFillTheWaitingRoom(t *testing.T) {
	v := newSite(t, Config{})
	full := false
	for range 12 {
		v.s.limits.left = nil
		full = full || v.browser().code("POST", "/api/v1/pair", `{}`) == http.StatusTooManyRequests
	}
	if n := len(v.s.pairs); !full || n > maxPairing/4 {
		t.Errorf("%d phones wait at one address", n)
	}
}

func TestOtherFamiliesHaveNoLines(t *testing.T) {
	_, dad, eve, _, _ := twoFamilies(t)
	line := answer{"name": "Router", "server": "192.168.1.1:80", "transport": "tcp", "user": "x"}
	eve.do("POST", "/api/v1/lines", line, 403)
	dad.do("POST", "/api/v1/lines", line, 200)
	if eve.helm().Server.Owner || !dad.helm().Server.Owner {
		t.Error("the Helm shows the wrong owner")
	}
}

func TestAFriendCannotBecomeDad(t *testing.T) {
	_, dad, eve, _, imp := twoFamilies(t)
	eve.do("PATCH", "/api/v1/people/"+imp, answer{"name": "Dad"}, 200)
	mate(t, person(t, dad.helm(), "Juniper"), "Imp") // still under the name Dad said yes to
	if got := cleanName("D\u200bad\u202e\n"); got != "Dad" {
		t.Errorf("got %q", got)
	}
}

func TestNobodyWatchesAfterABreakUp(t *testing.T) {
	_, dad, eve, juniper, imp := twoFamilies(t)
	phone, spy := dad.pair(juniper, "app").open(false), eve.pair(imp, "app")
	defer phone.close()
	phone.until(protocol.PhoneIs)
	around := func() bool {
		w := spy.open(false)
		defer w.close()
		return w.until(protocol.PhoneIs).Phone.Crew[1].Here
	}
	if !around() {
		t.Error("friends can't see who is around")
	}
	dad.do("DELETE", "/api/v1/crew/"+mate(t, person(t, dad.helm(), "Juniper"), "Imp").ID, nil, 200)
	if around() {
		t.Error("a family that was sent away still sees when the phone is on")
	}
}

func TestTheOwnerCanSendAFamilyAway(t *testing.T) {
	_, dad, eve, _, imp := twoFamilies(t)
	den := dad.helm().Server.Others
	if len(den) != 1 || den[0].Name != "Den" || den[0].People != 2 || eve.helm().Server.Others != nil {
		t.Fatalf("got %+v", den)
	}
	eve.do("DELETE", "/api/v1/homes/"+dad.helm().Home.ID, nil, 403)
	dad.do("DELETE", "/api/v1/homes/"+dad.helm().Home.ID, nil, 409)
	w := eve.pair(imp, "app").open(false)
	defer w.close()
	w.until(protocol.PhoneIs)
	dad.do("DELETE", "/api/v1/homes/"+den[0].ID, nil, 200)
	w.until(protocol.Unpaired)
	eve.do("POST", "/api/v1/people", answer{"name": "x"}, 401)
	if n := len(person(t, dad.helm(), "Juniper").Crew); n != 1 {
		t.Errorf("Juniper still has %d people in the crew", n)
	}
}

func TestFloods(t *testing.T) {
	v, dad, _, juniper, _ := twoFamilies(t)
	kid := dad.pair(juniper, "app")

	// Calls, with names as long as a message may be.
	w := kid.open(false)
	defer w.close()
	for range 30 {
		w.up(protocol.Up{Type: protocol.Dial, To: &protocol.Target{Digits: strings.Repeat("555x", 5000)}})
	}
	w.when(func(m protocol.Down) bool { return m.Type == protocol.Refused && m.Why == protocol.WhyBusy })
	for _, e := range dad.helm().Log {
		if len(e.Peer.Name) > 40 {
			t.Fatalf("the log keeps %d letters", len(e.Peer.Name))
		}
	}

	// Open connections.
	for range maxOpen + 3 {
		x := kid.open(false)
		defer x.close()
	}
	x := kid.open(false)
	defer x.close()
	for {
		if _, _, err := x.c.Read(t.Context()); err != nil {
			if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
				t.Errorf("got %v", err)
			}
			break
		}
	}

	// Questions, which send a notification each time.
	v.s.limits.mu.Lock()
	v.s.limits.left = nil
	v.s.limits.mu.Unlock()
	n := 0
	for ; n < 300 && kid.code("POST", "/api/v1/me/asks", `{"kind":"time"}`) != http.StatusTooManyRequests; n++ {
	}
	if n > 130 {
		t.Errorf("%d questions in a row", n)
	}
}
