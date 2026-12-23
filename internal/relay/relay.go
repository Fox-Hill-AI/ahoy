// Package relay carries calls between two phones that find no direct way to each
// other, for example when both are on mobile networks. It speaks STUN and TURN.
//
// Relayed packets never touch a real socket: every allocation lives in an
// in-memory switchboard and can only reach another allocation on this same
// server. So one port is all a router must forward, and a stolen login can't be
// used to reach the home network or the internet. The sound stays encrypted
// from phone to phone; the relay can't listen.
package relay

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pion/logging"
	"github.com/pion/turn/v5"
)

const (
	realm      = "ahoy"
	credTTL    = 10 * time.Minute // time to START a call with a credential
	maxCall    = 12 * time.Hour   // a running call may refresh for this long after that
	maxPerUser = 6                // allocations: 1 per network interface/URL, x2 during an ICE restart
	maxTotal   = 200
)

// Server is a running relay.
type Server struct {
	turn   *turn.Server
	local  net.PacketConn
	secret []byte
	hub    *hub

	mu    sync.Mutex
	inUse map[string]int
	total int
}

// Credentials makes a login for one call, good for starting it in the next few
// minutes. It follows the TURN REST scheme: username "expiry:user", password
// base64(HMAC-SHA1(secret, username)).
func (s *Server) Credentials(user string) (username, password string) {
	username = strconv.FormatInt(time.Now().Add(credTTL).Unix(), 10) + ":" + user
	return username, s.password(username)
}

func (s *Server) password(username string) string {
	h := hmac.New(sha1.New, s.secret)
	h.Write([]byte(username))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func (s *Server) auth(ra *turn.RequestAttributes) (string, []byte, bool) {
	ts, user, ok := strings.Cut(ra.Username, ":")
	exp, err := strconv.ParseInt(ts, 10, 64)
	if !ok || err != nil || user == "" {
		return "", nil, false
	}
	// pion's own LongTermTURNRESTAuthHandler also applies the expiry to Refresh,
	// ChannelBind and CreatePermission, which cuts off calls longer than the TTL.
	limit := time.Unix(exp, 0)
	if ra.Method.String() != "Allocate" {
		limit = limit.Add(maxCall)
	}
	if time.Now().After(limit) {
		return "", nil, false
	}
	return user, turn.GenerateAuthKey(ra.Username, ra.Realm, s.password(ra.Username)), true
}

// Config says where the relay listens.
type Config struct {
	// Port for UDP, on every address of this computer. 0 means no UDP.
	Port int
	// Stream, when set, brings relay connections that came in over TCP or TLS.
	Stream net.Listener
	Secret []byte // any 32 random bytes
}

// The relay's own address, as it appears in what phones tell each other. It is
// the IPv4 dummy address (RFC 7600): nobody can own it, and nothing is ever sent
// to it, because relayed packets stay inside this process.
var label = net.IPv4(192, 0, 0, 8)

// Start runs the relay until Close.
func Start(c Config) (*Server, error) {
	s := &Server{secret: c.Secret, inUse: map[string]int{}, hub: &hub{ip: label, ports: map[uint16]*vconn{}}}
	quiet := logging.NewDefaultLoggerFactory()
	quiet.DefaultLogLevel = logging.LogLevelDisabled
	only := func(_ net.Addr, peer net.IP) bool { return peer.Equal(label) }
	cfg := turn.ServerConfig{
		Realm: realm,
		// An IPv4 label unless the phone asks for IPv6, so that a phone with only
		// IPv6 and one with only IPv4 can meet here.
		StrictAddressFamily: true,
		AuthHandler:         s.auth,
		LoggerFactory:       quiet,
		QuotaHandler: func(user, _ string, _ net.Addr) bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.inUse[user] < maxPerUser && s.total < maxTotal
		},
		EventHandler: turn.EventHandler{
			OnAllocationCreated: func(_, _ net.Addr, _, user, _ string, _ net.Addr, _ int) { s.count(user, 1) },
			OnAllocationDeleted: func(_, _ net.Addr, _, user, _ string) { s.count(user, -1) },
		},
	}
	var err error
	if s.local, err = net.ListenPacket("udp4", "127.0.0.1:0"); err != nil {
		return nil, err
	}
	cfg.PacketConnConfigs = append(cfg.PacketConnConfigs, turn.PacketConnConfig{PacketConn: s.local, RelayAddressGenerator: s.hub, PermissionHandler: only})
	if c.Port != 0 {
		four, err := listen4(c.Port)
		if err != nil {
			_ = s.local.Close()
			return nil, err
		}
		cfg.PacketConnConfigs = append(cfg.PacketConnConfigs, turn.PacketConnConfig{PacketConn: four, RelayAddressGenerator: s.hub, PermissionHandler: only})
		if six, err := listen6(c.Port); err == nil { // else this computer has no IPv6
			cfg.PacketConnConfigs = append(cfg.PacketConnConfigs, turn.PacketConnConfig{PacketConn: six, RelayAddressGenerator: s.hub, PermissionHandler: only})
		}
	}
	if c.Stream != nil {
		cfg.ListenerConfigs = append(cfg.ListenerConfigs, turn.ListenerConfig{Listener: c.Stream, RelayAddressGenerator: s.hub, PermissionHandler: only})
	}
	if s.turn, err = turn.NewServer(cfg); err != nil {
		for _, p := range cfg.PacketConnConfigs {
			_ = p.PacketConn.Close()
		}
		return nil, err
	}
	return s, nil
}

func (s *Server) count(user string, d int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.total += d
	if s.inUse[user] += d; s.inUse[user] <= 0 {
		delete(s.inUse, user)
	}
}

// Local is where a program on this computer reaches the relay: the ends of calls
// that go out over a phone line are here, and meet the phones on the relay.
func (s *Server) Local() string { return s.local.LocalAddr().String() }

// Close stops the relay and every call on it.
func (s *Server) Close() error { return s.turn.Close() }

// hub implements turn.RelayAddressGenerator with in-memory connections.
type hub struct {
	ip    net.IP
	mu    sync.RWMutex
	ports map[uint16]*vconn
}

func (h *hub) Validate() error {
	if h.ip == nil {
		return errors.New("relay: no relay IP")
	}
	return nil
}

func (h *hub) AllocatePacketConn(c turn.AllocateListenerConfig) (net.PacketConn, net.Addr, error) {
	if (c.Network == "udp6") != (h.ip.To4() == nil) {
		return nil, nil, fmt.Errorf("relay: no %s", c.Network)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for range 50 {
		p := uint16(49152 + rand.IntN(16384))
		if h.ports[p] == nil {
			v := &vconn{hub: h, addr: &net.UDPAddr{IP: h.ip, Port: int(p)}, in: make(chan pkt, 64), closed: make(chan struct{})}
			h.ports[p] = v
			return v, v.addr, nil
		}
	}
	return nil, nil, errors.New("relay: full")
}

var errNoTCP = errors.New("relay: TCP allocations are off")

func (h *hub) AllocateListener(turn.AllocateListenerConfig) (net.Listener, net.Addr, error) {
	return nil, nil, errNoTCP
}
func (h *hub) AllocateConn(turn.AllocateConnConfig) (net.Conn, error) { return nil, errNoTCP }

type pkt struct {
	b    []byte
	from net.Addr
}

type vconn struct {
	hub    *hub
	addr   *net.UDPAddr
	in     chan pkt
	closed chan struct{}
	once   sync.Once
}

func (v *vconn) ReadFrom(b []byte) (int, net.Addr, error) {
	select {
	case p := <-v.in:
		return copy(b, p.b), p.from, nil
	case <-v.closed:
		return 0, nil, net.ErrClosed
	}
}

func (v *vconn) WriteTo(b []byte, to net.Addr) (int, error) {
	u, ok := to.(*net.UDPAddr)
	if !ok || !u.IP.Equal(v.hub.ip) {
		return len(b), nil // outside the relay: silently dropped
	}
	v.hub.mu.RLock()
	d := v.hub.ports[uint16(u.Port)]
	v.hub.mu.RUnlock()
	if d != nil {
		select {
		case d.in <- pkt{append([]byte(nil), b...), v.addr}:
		default: // receiver is stuck: drop, like UDP
		}
	}
	return len(b), nil
}

func (v *vconn) Close() error {
	v.once.Do(func() {
		v.hub.mu.Lock()
		delete(v.hub.ports, uint16(v.addr.Port))
		v.hub.mu.Unlock()
		close(v.closed)
	})
	return nil
}
func (v *vconn) LocalAddr() net.Addr              { return v.addr }
func (v *vconn) SetDeadline(time.Time) error      { return nil }
func (v *vconn) SetReadDeadline(time.Time) error  { return nil }
func (v *vconn) SetWriteDeadline(time.Time) error { return nil }
