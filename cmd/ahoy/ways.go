package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/push"
	"github.com/Fox-Hill-AI/ahoy/internal/relay"
	"github.com/Fox-Hill-AI/ahoy/internal/server"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// ways are the ways two phones on different networks can find each other. All of
// them run on this server, so no other company learns who calls whom.
type ways struct {
	relay *relay.Server
	stun  []string          // needs no login
	turn  []string          // needs a login that is made for each call
	near  func() netip.Addr // see terms
	port  int               // of the relay, 0 when there is none
	more  []protocol.ICEServer
}

func findWays(t terms) (*ways, error) {
	log, relayHost, port, tls := t.log, t.relayHost, t.relayPort, t.turns
	u, err := url.Parse(t.at)
	if err != nil {
		return nil, err
	}
	host := bracket(u.Hostname())
	if relayHost != "" {
		if strings.ContainsAny(relayHost, "/ @") || strings.Count(relayHost, ":") == 1 {
			return nil, fmt.Errorf("--relay-host is only a name, such as home.example.com, not %q", relayHost)
		}
		relayHost = bracket(strings.Trim(relayHost, "[]"))
	} else {
		relayHost = host
	}
	secret := make([]byte, 32)
	_, _ = rand.Read(secret) // never fails
	w := &ways{near: t.near}
	w.relay, err = relay.Start(relay.Config{Port: port, Stream: tls, Secret: secret})
	if err != nil && port != 0 {
		log.Warn("the relay can't use its port. Another program may have it: choose another with --relay-port", "port", port, "error", err)
		port = 0
		if tls != nil {
			w.relay, err = relay.Start(relay.Config{Stream: tls, Secret: secret})
		}
	}
	w.port = port
	if port != 0 && t.near == nil {
		w.stun = append(w.stun, fmt.Sprintf("stun:%s:%d", relayHost, port))
		w.turn = append(w.turn, fmt.Sprintf("turn:%s:%d?transport=udp", relayHost, port))
	}
	if tls != nil && err == nil {
		p := u.Port()
		if p == "" {
			p = "443"
		}
		w.turn = append(w.turn, fmt.Sprintf("turns:%s:%s?transport=tcp", host, p))
	}
	return w, nil
}

// bracket writes an IPv6 address the way links need it.
func bracket(host string) string {
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

func (w *ways) servers(user string) []protocol.ICEServer {
	var out []protocol.ICEServer
	if len(w.stun) > 0 {
		out = append(out, protocol.ICEServer{URLs: w.stun})
	}
	turn := w.turn
	if w.near != nil && w.port != 0 {
		if ip := w.near(); ip.IsValid() { // a phone at home needn't go out and back in
			turn = append([]string{fmt.Sprintf("turn:%s:%d?transport=udp", ip, w.port)}, turn...)
		}
	}
	if len(turn) > 0 {
		name, password := w.relay.Credentials(user)
		out = append(out, protocol.ICEServer{URLs: turn, Username: name, Credential: password})
	}
	return append(out, w.more...)
}

// local is servers for the ends of calls that are inside this program: calls over
// a phone line. They reach our relay without leaving the computer.
func (w *ways) local(user string) []protocol.ICEServer {
	var out []protocol.ICEServer
	if len(w.turn) > 0 {
		name, password := w.relay.Credentials(user)
		out = append(out, protocol.ICEServer{URLs: []string{"turn:" + w.relay.Local() + "?transport=udp"}, Username: name, Credential: password})
	}
	return append(out, w.more...)
}

func (w *ways) relays() bool { return len(w.turn)+len(w.more) > 0 }

func (w *ways) close() {
	if w.relay != nil {
		_ = w.relay.Close()
	}
}

/* ---------- waking browsers ---------- */

type wake struct{ *push.Sender }

func (w wake) Send(ctx context.Context, subscription string, payload []byte, ttl time.Duration, topic string) error {
	var s push.Subscription
	if err := json.Unmarshal([]byte(subscription), &s); err != nil {
		return server.ErrPushGone
	}
	err := w.Sender.Send(ctx, &s, payload, ttl, topic)
	if errors.Is(err, push.ErrGone) {
		return server.ErrPushGone
	}
	return err
}

// pusher makes the sender with this server's own key, which it keeps.
func pusher(db *store.DB, at string) (server.Pusher, error) {
	key := ""
	err := db.Do(func(tx *store.Tx) error {
		v, ok, err := tx.Setting("push-key")
		if err != nil || ok {
			key = string(v)
			return err
		}
		if key, err = push.NewKey(); err != nil {
			return err
		}
		return tx.Set("push-key", []byte(key))
	})
	if err != nil {
		return nil, err
	}
	// Push services want to know whom to ask when something is wrong.
	who := at
	if !strings.HasPrefix(at, "https://") {
		who = "https://github.com/Fox-Hill-AI/ahoy"
	}
	s, err := push.New(key, who)
	return wake{s}, err
}
