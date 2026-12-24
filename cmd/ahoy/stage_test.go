package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/gangway"
	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
	"github.com/Fox-Hill-AI/ahoy/internal/outside/harbor"
	"github.com/Fox-Hill-AI/ahoy/internal/voices"
	"github.com/Fox-Hill-AI/ahoy/line/simline"
	"github.com/Fox-Hill-AI/ahoy/web"
)

// TestStage is a box for test/firstcall.test.mjs, which sets it up in real browsers. It runs until its input ends. The
// telephone in the hall, the Wi-Fi and Tailscale are pretend ones, and the browser is told what to do with them through a small page.
func TestStage(t *testing.T) {
	if os.Getenv("AHOY_STAGE") == "" {
		t.Skip("only for the browsers")
	}
	w := harbor.New(t)
	hall := simline.New("0a0b0c0d0e0f")
	networks := newPier()
	p := plugInAt(t, w, networks, t.TempDir(), hall)

	// The box's own Wi-Fi. Whoever comes in here is a cell phone that has joined it.
	shore := gangway.Quay(networks, web.App())
	own := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s, _ := networks.State(r.Context()); s.Wifi != mooring.Open {
			panic(http.ErrAbortHandler) // it isn't there
		}
		r.RemoteAddr = "4.3.2.20:4000"
		shore.ServeHTTP(w, r)
	}))
	own.Config.ErrorLog = log.New(io.Discard, "", 0)
	defer own.Close()

	// The public entrance, for browsers.
	door, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer door.Close()
	go func() {
		for {
			c, err := door.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				in, err := w.Dial(t.Context(), harbor.Name)
				if err != nil {
					return
				}
				defer in.Close()
				go func() { defer c.Close(); defer in.Close(); _, _ = io.Copy(in, c) }()
				_, _ = io.Copy(c, in)
			}()
		}
	}()

	mux := http.NewServeMux()
	do := func(what string, f func(r *http.Request) any) {
		mux.HandleFunc("/"+what, func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(f(r)) })
	}
	do("sign-in", func(r *http.Request) any { w.SignIn(r.FormValue("url")); return true })
	do("allow", func(*http.Request) any { w.Allow(); return true })
	do("bell", func(*http.Request) any { who, on := hall.Bell(); return map[string]any{"on": on, "who": who.Name} })
	do("lift", func(*http.Request) any { hall.Forget(); hall.Lift(); return true })
	do("hang", func(*http.Request) any { hall.Hang(); return true })
	do("dial", func(r *http.Request) any { hall.Dial(r.FormValue("keys")); return true })
	do("hum", func(r *http.Request) any {
		hz, _ := strconv.ParseFloat(r.FormValue("hz"), 64)
		hall.Say(media.Tone(1000, .3, hz))
		return true
	})
	do("says", func(r *http.Request) any { // whether it has said this since somebody picked it up
		b := voices.Line(r.FormValue("words"))
		return bytes.Contains(hall.Heard(time.Minute), b[:min(len(b), 6000)])
	})
	do("hears", func(r *http.Request) any { // how much of what is at its ear has this pitch
		hz, _ := strconv.ParseFloat(r.FormValue("hz"), 64)
		if b := hall.Heard(200 * time.Millisecond); len(b) == 1600 {
			return media.Share(b, hz)
		}
		return 0
	})
	do("new-box", func(*http.Request) any { // the old one breaks
		p.stop()
		networks.set(func(s *mooring.State) { *s = mooring.State{Cable: mooring.Adapter, Wifi: mooring.On, Home: s.Home} })
		p = plugInAt(t, w, networks, t.TempDir(), hall)
		return p.at
	})
	ctl, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = http.Serve(ctl, mux) }()
	defer ctl.Close()

	fmt.Printf("stage {\"box\":%q,\"door\":%q,\"does\":\"http://%s\",\"name\":%q,\"allow\":%q,\"own\":%q}\n", p.at, door.Addr(), ctl.Addr(), harbor.Name, harbor.FunnelPage, own.Listener.Addr())
	_, _ = io.Copy(io.Discard, os.Stdin)
}
