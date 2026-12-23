package push

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func dec(t *testing.T, s string) []byte {
	t.Helper()
	b, err := b64.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// RFC 8291 section 5 / appendix A.
func TestRFC8291(t *testing.T) {
	s := &Subscription{}
	s.Keys.P256dh = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	s.Keys.Auth = "BTBZMqHH6r4Tts7J_aSIgg"
	eph, err := ecdh.P256().NewPrivateKey(dec(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := encrypt([]byte("When I grow up, I want to be a watermelon"), s, eph, dec(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if b64.EncodeToString(got) != want {
		t.Fatalf("got  %s\nwant %s", b64.EncodeToString(got), want)
	}
}

func TestSendAndVAPID(t *testing.T) {
	k, _ := NewKey()
	s, err := New(k, "mailto:admin@example.org")
	if err != nil {
		t.Fatal(err)
	}
	code := 201
	var hdr http.Header
	var body []byte
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr = r.Header
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(code)
	}))
	defer srv.Close()
	s.Client = srv.Client()
	sub := &Subscription{Endpoint: srv.URL + "/p/1"}
	sub.Keys.P256dh = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	sub.Keys.Auth = "BTBZMqHH6r4Tts7J_aSIgg"
	if err := s.Send(context.Background(), sub, []byte(strings.Repeat("x", MaxPayload)), 30*time.Second, "call-1"); err != nil {
		t.Fatal(err)
	}
	if len(body) != 4096 || hdr.Get("Urgency") != "high" || hdr.Get("TTL") != "30" || hdr.Get("Topic") != "call-1" {
		t.Fatal(len(body), hdr)
	}
	a := strings.TrimPrefix(hdr.Get("Authorization"), "vapid t=")
	jwt, pub, _ := strings.Cut(a, ", k=")
	p := strings.Split(jwt, ".")
	h := sha256.Sum256([]byte(p[0] + "." + p[1]))
	sig := dec(t, p[2])
	pk, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), dec(t, pub))
	if err != nil || !ecdsa.Verify(pk, h[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("bad VAPID signature", err)
	}
	first := hdr.Get("Authorization")
	code = 410
	if err := s.Send(context.Background(), sub, nil, 0, ""); !errors.Is(err, ErrGone) {
		t.Fatal(err)
	}
	if hdr.Get("Authorization") != first {
		t.Fatal("JWT not cached")
	}
	if err := s.Send(context.Background(), sub, make([]byte, MaxPayload+1), 0, ""); err == nil {
		t.Fatal("oversize accepted")
	}
}

func TestOnlyOutside(t *testing.T) {
	k, _ := NewKey()
	s, _ := New(k, "https://ahoy.example.com")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("it knocked on a door at home") }))
	defer srv.Close()
	for _, at := range []string{srv.URL, "https://192.168.1.1/x", "https://169.254.169.254/x", "https://100.100.1.1/x", "https://1.1.1.1:8443/x", "http://example.com/x"} {
		sub := &Subscription{Endpoint: at}
		sub.Keys.P256dh = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
		sub.Keys.Auth = "BTBZMqHH6r4Tts7J_aSIgg"
		if err := s.Send(context.Background(), sub, []byte("x"), time.Second, ""); err == nil || !(strings.Contains(err.Error(), "not a public") || strings.Contains(err.Error(), "must be https")) {
			t.Errorf("%s: %v", at, err)
		}
	}
}
