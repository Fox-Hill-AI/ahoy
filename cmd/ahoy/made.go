package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"

	"tailscale.com/net/memnet"

	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/server"
	"github.com/Fox-Hill-AI/ahoy/internal/twine"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// made are the phones that people made themselves. Each hangs on a string to this server, and an operator in here
// speaks for it, as the box does for an old telephone. So a phone needs no more than a microphone, a speaker and a way
// to say "lifted".
type made struct {
	log    *slog.Logger
	x      *twine.Exchange
	inside string // what the server knows the operator by
	ice    func(user string) []protocol.ICEServer
	sound  media.Config
	runs   atomic.Pointer[bridge.Bridge] // the operator, while there is one
}

// linePath is where a string is tied to a server.
const linePath = "/api/v1/line"

func newMade(t terms, inside string, s *server.Server, way *ways, sound media.Config) *made {
	at := t.at
	if !strings.HasPrefix(at, "https://") {
		at = "" // http://localhost, for example, is somebody else for the phone
	}
	return &made{log: t.log, inside: inside, ice: way.local, sound: sound,
		x: twine.New(twine.Config{Known: s.Known, Good: server.GoodKey, Spend: s.Spend, From: s.IP, At: at, Near: t.nearby, Log: t.log})}
}

// run is the operator, until ctx ends. The server answers it on ln, which nobody outside this program can reach.
func (m *made) run(ctx context.Context, ln *door) error {
	b, err := bridge.New(ctx, bridge.Config{Server: localServer, App: "Ahoy " + version, Log: m.log, Media: m.sound, ICE: m.ice, Inside: m.inside, Dial: ln.dial, Tell: m.tell})
	if err != nil {
		return err
	}
	m.runs.Store(b)
	defer m.runs.Store(nil)
	return b.Run(ctx, m.x)
}

// phones lists those that belong to somebody, and says whether the operator is there for them. Everybody on the internet
// can tie a string, so the others don't count.
func (m *made) phones() (all []bridge.Telephone, runs bool) {
	b := m.runs.Load()
	if b == nil {
		return nil, false
	}
	return slices.DeleteFunc(b.Telephones(), func(t bridge.Telephone) bool { return !t.Ours }), true
}

func (m *made) tell(t bridge.Telephone) {
	state := protocol.LineReady
	switch {
	case !t.Ours:
		state = protocol.LineNew
	case t.Sign == bridge.Starting:
		state = protocol.LineWait
	}
	m.x.Tell(t.ID, state)
}

// before gives homemade phones their string, and everybody else what comes next.
func (m *made) before(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == linePath {
			m.x.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// dial connects to whoever listens at this door, without any network. As in a network, some of what one end says can wait for
// the other. With a net.Pipe, two ends that answer each other at the same moment would both wait for ever.
func (d *door) dial(ctx context.Context) (net.Conn, error) {
	ours, theirs := memnet.NewConn("inside", 64<<10)
	select {
	case d.in <- theirs:
		return ours, nil
	case <-d.closed:
	case <-ctx.Done():
	}
	_, _ = ours.Close(), theirs.Close()
	return nil, net.ErrClosed
}
