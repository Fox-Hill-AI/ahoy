package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

const (
	maxMessage = 48 << 10
	backlog    = 64 // messages that may wait for a slow phone
)

// socket keeps one phone connected.
func (s *Server) socket(w http.ResponseWriter, r *http.Request, d store.Device, me store.Person) {
	// Accept refuses a page from another site: the Origin must be this host.
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	defer c.CloseNow() //nolint:errcheck // it may be closed already
	c.SetReadLimit(maxMessage)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	out := make(chan protocol.Down, backlog)
	leave := make(chan struct{}, 1)
	p := &phone{device: d, person: me.ID, home: me.HomeID}
	p.send = func(m protocol.Down) {
		select {
		case out <- m:
		default: // too slow to keep up: let it reconnect and start fresh
			cancel()
		}
	}
	p.kick = func() {
		select {
		case leave <- struct{}{}:
		default:
		}
	}
	if !s.attach(p) {
		_ = c.Close(websocket.StatusPolicyViolation, "too many connections")
		return
	}
	defer s.detach(p)
	s.seen(d.ID, "", false)

	go func() {
		defer cancel()
		beat := time.NewTicker(25 * time.Second)
		defer beat.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case m := <-out:
				if write(ctx, c, m) != nil {
					return
				}
			case <-leave:
				for len(out) > 0 {
					if write(ctx, c, <-out) != nil {
						return
					}
				}
				_ = c.Close(websocket.StatusNormalClosure, "bye")
				return
			case <-beat.C:
				alive, done := context.WithTimeout(ctx, 10*time.Second)
				err := c.Ping(alive)
				done()
				if err != nil {
					return
				}
			}
		}
	}()

	budget := limiter{}
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		if !budget.spend("", 0.25) { // 240 messages at once, then four a second
			_ = c.Close(websocket.StatusPolicyViolation, "too many messages")
			return
		}
		var m protocol.Up
		if json.Unmarshal(b, &m) != nil {
			p.send(protocol.Down{Type: protocol.Error, Say: "That message could not be read."})
			continue
		}
		if m.Type == protocol.Hello && m.App != "" {
			s.seen(d.ID, clip(m.App, 40), m.NoKeys)
		}
		s.handle(p, m)
	}
}

func write(ctx context.Context, c *websocket.Conn, m protocol.Down) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return c.Write(ctx, websocket.MessageText, b)
}

// seen notes when a phone was last here and, once it has said so, which app it runs and that it has no keys.
func (s *Server) seen(device, app string, noKeys bool) {
	news := false
	_ = s.db.Do(func(tx *store.Tx) error {
		d, err := tx.Device(device)
		if err != nil {
			return err
		}
		d.LastSeen = time.Now()
		if app != "" {
			news = d.NoKeys != noKeys
			d.App, d.NoKeys = app, noKeys
		}
		return tx.SaveDevice(d)
	})
	if news { // the Helm says whether it can call 911
		s.mu.Lock()
		defer s.mu.Unlock()
		s.refreshSoon()
	}
}
