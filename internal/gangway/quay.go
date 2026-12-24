package gangway

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"

	"golang.org/x/crypto/nacl/box"

	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
)

// Quay serves the one page there is on the box's own Wi-Fi: a grown-up picks the home Wi-Fi and types its password. On
// that Wi-Fi is whoever is near, so there is nothing else to see or do: nothing about the family, and nothing about the
// home phone.
//
// It has no password, and so everybody near could read along. That's why the page locks the password of the home Wi-Fi
// for us before it sends it, with TweetNaCl: a browser's own cryptography doesn't work on a page without https. It doesn't
// help against somebody who opens a Wi-Fi of the same name right then, and nothing does that people wouldn't have to type.
//
// A cell phone asks for a page of its maker to find out whether there is internet. Every name leads to us here (see
// deploy/card/mooring), and we send it on to our page, so it opens that by itself.
func Quay(h mooring.Harbor, app fs.FS) http.Handler {
	q := &quay{harbor: h}
	q.renew()
	home := "http://" + mooring.Own.Addr().String() + "/"
	mux := http.NewServeMux()
	mux.HandleFunc("GET /state", q.state)
	mux.HandleFunc("POST /join", q.join)
	mux.Handle("GET /", pages(app))
	inner := guard(http.NewCrossOriginProtection().Handler(mux))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		from, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || !mooring.Own.Contains(from.Addr().Unmap()) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if hostOf(r) == mooring.Own.Addr().String() {
			inner.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Location", home)
		w.WriteHeader(http.StatusFound)
		_, _ = io.WriteString(w, `<!doctype html><title>Ahoy</title><p>Put your box on your Wi-Fi: <a href="`+home+`">`+home+"</a></p>\n") // iPhones want to see something
	})
}

type quay struct {
	harbor mooring.Harbor

	mu           sync.Mutex
	public, mine *[32]byte
}

func (q *quay) renew() {
	public, mine, err := box.GenerateKey(rand.Reader)
	if err != nil {
		panic(err) // it never fails
	}
	q.mu.Lock()
	q.public, q.mine = public, mine
	q.mu.Unlock()
}

// Ashore is what the page shows on our own Wi-Fi.
type Ashore struct {
	Own   bool              `json:"own"` // it's this page, and not the one in the home network
	Key   []byte            `json:"key"` // to lock the password with
	Near  []mooring.Network `json:"near"`
	Tried string            `json:"tried,omitempty"`
	Why   mooring.Why       `json:"why,omitempty"` // it didn't work with that one
	Tries int               `json:"tries"`         // so many networks the box has tried
}

func (q *quay) state(w http.ResponseWriter, r *http.Request) {
	s, err := q.harbor.State(r.Context())
	if err != nil {
		http.Error(w, "One moment", http.StatusServiceUnavailable)
		return
	}
	q.mu.Lock()
	key := q.public[:]
	q.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(Ashore{Own: true, Key: key, Near: append([]mooring.Network{}, s.Near...), Tried: s.Tried, Why: s.Why, Tries: s.Tries})
}

// locked is what the page sends: a box in the sense of NaCl, with {"name": …, "password": …} in it.
type locked struct {
	Key   []byte `json:"key"`
	Nonce []byte `json:"nonce"`
	Box   []byte `json:"box"`
}

func (q *quay) join(w http.ResponseWriter, r *http.Request) {
	var l locked
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&l); err != nil || len(l.Key) != 32 || len(l.Nonce) != 24 {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	q.mu.Lock()
	mine := q.mine
	q.mu.Unlock()
	var in struct{ Name, Password string }
	open, ok := box.Open(nil, l.Box, (*[24]byte)(l.Nonce), (*[32]byte)(l.Key), mine)
	if !ok || json.Unmarshal(open, &in) != nil {
		answer(w, Sorry("Something got lost on the way. Try once more."))
		return
	}
	err := q.try(r.Context(), in.Name, in.Password)
	if err == nil {
		q.renew() // whoever has listened and finds the box later can't open what they heard
	}
	answer(w, err)
}

func (q *quay) try(ctx context.Context, name, password string) error {
	switch err := mooring.Check(name, password); {
	case errors.Is(err, mooring.ErrName):
		return Sorry("Type the name of your Wi-Fi.")
	case errors.Is(err, mooring.ErrPassword):
		return Sorry("A Wi-Fi password has at least 8 letters or numbers. Look again, often it’s on the router.")
	}
	return q.harbor.Join(ctx, name, password)
}

func hostOf(r *http.Request) string {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.ToLower(strings.Trim(host, "[]"))
}
