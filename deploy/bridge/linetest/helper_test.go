package main

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/ata"
)

type words struct{ c chan string }

func (w words) Write(b []byte) (int, error) { w.c <- string(b); return len(b), nil }

func TestHelper(t *testing.T) {
	one := ata.Found{MAC: "c074ad0a0b0c", Addr: netip.MustParseAddr("192.168.1.44")}
	two := ata.Found{MAC: "c074ad0a0b0d", Addr: netip.MustParseAddr("192.168.1.45")}
	results := []error{ata.WrongPassword{Left: 4}, ata.ErrLocked, ata.ErrSilent, errors.New("odd"), nil}
	var got []string
	seen := [][]ata.Found{nil, {one}, {one}, {one, two}}
	looks := 0
	out := words{make(chan string, 100)}
	ready := make(chan struct{})
	h := helper{ready: ready, every: 20 * time.Millisecond, out: out,
		find: func(context.Context) ([]ata.Found, error) {
			f := seen[min(looks, len(seen)-1)]
			looks++
			return f, nil
		},
		install: func(_ context.Context, f ata.Found, p string) error {
			got = append(got, f.Addr.String()+" "+p)
			err := results[0]
			results = results[1:]
			return err
		}}
	in, hand := io.Pipe()
	done := make(chan struct{})
	go func() { h.run(t.Context(), lines(in)); close(done) }()
	wait := func(what string) {
		t.Helper()
		for {
			select {
			case s := <-out.c:
				if strings.Contains(s, what) {
					return
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("no %q", what)
			}
		}
	}
	wait("192.168.1.45")
	for _, x := range [][2]string{{"", ""}, {"abc", "more than one"}, {"2 abcDEF12", "takes 4 more"}, {"1  x ", "five minutes"}, {"1 x", "a few minutes"}, {"1 x", "odd"}, {"2 y", "Done"}} {
		io.WriteString(hand, x[0]+"\r\n")
		if x[1] != "" {
			wait(x[1])
		}
	}
	close(ready)
	wait("dial tone")
	<-done
	if s := strings.Join(got, ", "); s != "192.168.1.45 abcDEF12, 192.168.1.44 x, 192.168.1.44 x, 192.168.1.44 x, 192.168.1.45 y" {
		t.Error(s)
	}
	if _, _, err := pick(nil, "x"); err == nil {
		t.Error("nothing found, but picked")
	}
	if f, p, err := pick([]ata.Found{one}, "1 x"); err != nil || f != one || p != "1 x" {
		t.Error("with only one, all of it is the password:", p, err)
	}
}

// screen is what a person has seen so far.
type screen struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *screen) Write(b []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(b) }
func (s *screen) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// Everyone keeps the number that a person has seen, and a person is told when Windows is in the way.
func TestHelperKeepsNumbers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		at := func(mac, ip string) ata.Found { return ata.Found{MAC: mac, Addr: netip.MustParseAddr(ip)} }
		seen := [][]ata.Found{{at("c074ad0a0b0c", "192.168.1.44")}, {}, {at("c074ad0a0b0d", "192.168.1.40"), at("c074ad0a0b0c", "192.168.1.45")}, {at("c074ad0a0b0d", "192.168.1.40")}}
		looks := 0
		var got []string
		var out screen
		h := helper{ready: make(chan struct{}), every: 10 * time.Second, patience: 5 * time.Minute, out: &out, file: "here/adapters.json",
			find: func(context.Context) ([]ata.Found, error) { looks++; return seen[min(looks, len(seen))-1], nil },
			install: func(_ context.Context, f ata.Found, p string) error {
				got = append(got, f.Addr.String()+" "+p)
				return nil
			}}
		typed := make(chan string)
		ctx, stop := context.WithCancel(t.Context())
		end := make(chan bool)
		go func() { h.run(ctx, typed); close(end) }()
		time.Sleep(65 * time.Second)
		typed <- "1 secret"
		time.Sleep(4 * time.Minute)
		if strings.Contains(out.String(), blocked) || strings.Count(out.String(), "We found") != 2 {
			t.Error(&out)
		}
		time.Sleep(10 * time.Minute)
		if strings.Count(out.String(), blocked) != 1 || !strings.Contains(out.String(), "here/adapters.json") {
			t.Error(&out)
		}
		stop()
		<-end
		if s := strings.Join(got, ", "); s != "192.168.1.45 secret" {
			t.Error(s)
		}
	})
}
