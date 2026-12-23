package sipua

import (
	"bytes"
	"crypto/rand"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"time"

	"github.com/emiago/sipgo/sip"
)

// The gate keeps strangers out. Programs that try every address on the internet
// for a phone system find this port sooner or later. They get no answer, and
// nothing they send is even parsed.
//
// Every address, tag and branch we give out contains the endpoint's secret, so
// everything that belongs to a registration or a call of ours carries it back. A
// provider that calls without a registration is known by its address instead.

// tag makes a name nobody can guess, which gets its bearer through the gate.
func (e *Endpoint) tag() string { return string(e.secret) + strings.ToLower(rand.Text()[:10]) }

func (e *Endpoint) welcome(from net.Addr, data []byte) bool {
	if bytes.Contains(data, e.secret) {
		return true
	}
	if e.cfg.Known == nil {
		return false
	}
	host, _, err := net.SplitHostPort(from.String())
	return err == nil && e.cfg.Known(host)
}

// filter drops what strangers send over UDP. TCP goes through the door below.
func (e *Endpoint) filter(p sip.TransportReadProps, data []byte) ([]byte, error) {
	if p.Transport == "UDP" && !e.welcome(p.RemoteAddr, data) {
		return nil, nil
	}
	return data, nil
}

const (
	maxGuests  = 32 // TCP connections others opened
	guestWait  = 5 * time.Second
	guestHello = 8 << 10
)

// door lets a TCP connection in when its first message belongs here.
type door struct {
	net.Listener
	e      *Endpoint
	guests atomic.Int32
}

func (d *door) Accept() (net.Conn, error) {
	for {
		c, err := d.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if d.guests.Add(1) > maxGuests {
			d.guests.Add(-1)
			_ = c.Close()
			continue
		}
		return &guest{Conn: c, d: d}, nil
	}
}

// guest is a connection somebody else opened. Only one goroutine reads it.
type guest struct {
	net.Conn
	d      *door
	known  bool
	hello  []byte // read already, not yet handed on
	closed atomic.Bool
}

func (g *guest) Read(b []byte) (int, error) {
	if !g.known {
		if err := g.greet(); err != nil {
			return 0, err
		}
		g.known = true
	}
	if len(g.hello) > 0 {
		n := copy(b, g.hello)
		g.hello = g.hello[n:]
		return n, nil
	}
	return g.Conn.Read(b)
}

// greet waits for the first message, or as much of it as shows who sent it.
func (g *guest) greet() error {
	_ = g.SetReadDeadline(time.Now().Add(guestWait))
	buf := make([]byte, 0, guestHello)
	for {
		n, err := g.Conn.Read(buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+n]
		if n > 0 && g.d.e.welcome(g.RemoteAddr(), buf) {
			g.hello = buf
			return g.SetReadDeadline(time.Time{})
		}
		if err != nil || len(buf) == cap(buf) {
			_ = g.Close()
			return io.EOF
		}
	}
}

func (g *guest) Close() error {
	if g.closed.CompareAndSwap(false, true) {
		g.d.guests.Add(-1)
	}
	return g.Conn.Close()
}
