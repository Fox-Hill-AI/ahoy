package server

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// The secret of a homemade phone crosses the Wi-Fi at home as it is, so it must open nothing but the string itself.
func TestTheSecretOfAHomemadePhone(t *testing.T) {
	const inside, secret = "the-inside", "k7w2m9qzx4c1v8b5n3a6s0d2f4g6h8j1"
	v := newSite(t, Config{Inside: inside})
	dad := v.setup("Penny Lane", "Dad")
	me := dad.helm().People[0].ID
	operator := v.browser()
	operator.c.Transport = says{ForHeader, inside + " 192.168.1.30"}
	about := answer{"kind": "bridge", "name": "Tin can", "key": protocol.LineSecret + secret}

	v.browser().do("POST", "/api/v1/pair", about, 400) // a stranger can't choose a key
	for _, key := range []string{secret, protocol.LineSecret, protocol.LineSecret + "123"} {
		operator.do("POST", "/api/v1/pair", answer{"kind": "bridge", "key": key}, 400)
	}
	first := operator.do("POST", "/api/v1/pair", about, 200)
	again := operator.do("POST", "/api/v1/pair", about, 200) // it was away for a while
	if first["code"] != again["code"] {
		t.Errorf("somebody has written down %v, and now it's %v", first["code"], again["code"])
	}
	operator.do("POST", fmt.Sprintf("/api/v1/pair/%s/wait", first["id"]), answer{"secret": first["secret"]}, 410)
	dad.do("POST", "/api/v1/pair/decide", answer{"code": again["code"], "person": me}, 200)
	if got := operator.do("POST", "/api/v1/pair", about, 200); got["key"] != about["key"] { // and nobody was listening
		t.Errorf("the phone never hears that it was added: %v", got)
	}

	operator.key = protocol.LineSecret + secret
	operator.do("GET", "/api/v1/changes", nil, 200)
	thief := v.browser()
	for _, key := range []string{secret, protocol.LineSecret + secret} {
		thief.key = key
		thief.do("GET", "/api/v1/changes", nil, 401)
		thief.do("POST", "/api/v1/people", answer{"name": "Mallory"}, 401)
	}
	thief.c.Transport = says{ForHeader, "guess 192.168.1.30"}
	thief.do("GET", "/api/v1/changes", nil, 401)
}

// says adds a header to every request.
type says struct{ name, value string }

func (h says) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set(h.name, h.value)
	return http.DefaultTransport.RoundTrip(r)
}
