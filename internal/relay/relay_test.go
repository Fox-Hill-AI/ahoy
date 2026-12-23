package relay

import (
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pion/logging"
	"github.com/pion/turn/v5"
)

const port = 13478

func start(t *testing.T) *Server {
	t.Helper()
	s, err := Start(Config{Port: port, Secret: []byte("secret")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func client(t *testing.T, addr, user, pass string) *turn.Client {
	t.Helper()
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	lf := logging.NewDefaultLoggerFactory()
	lf.DefaultLogLevel = logging.LogLevelDisabled
	cl, err := turn.NewClient(&turn.ClientConfig{TURNServerAddr: addr, STUNServerAddr: addr, Conn: c, Username: user, Password: pass, Realm: realm, LoggerFactory: lf, RTO: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if err = cl.Listen(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cl.Close(); c.Close() })
	return cl
}

const srv = "127.0.0.1:13478"

func victim(t *testing.T) (net.PacketConn, chan string) { // something on the home network
	v, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { v.Close() })
	got := make(chan string, 9)
	go func() {
		b := make([]byte, 1500)
		for {
			n, _, err := v.ReadFrom(b)
			if err != nil {
				return
			}
			got <- string(b[:n])
		}
	}()
	return v, got
}

func TestOnlyRelayToRelay(t *testing.T) {
	s := start(t)
	a, err := client(t, srv, first(s.Credentials("amy")), second(s.Credentials("amy"))).Allocate()
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	v, got := victim(t)
	for _, to := range []net.Addr{v.LocalAddr(), &net.UDPAddr{IP: net.IPv4(192, 168, 1, 1), Port: 53}, &net.UDPAddr{IP: net.IPv4(8, 8, 8, 8), Port: 53}} {
		_, err := a.WriteTo([]byte("x"), to)
		if err == nil || !strings.Contains(err.Error(), "403") {
			t.Errorf("%v: want 403, got %v", to, err)
		}
	}
	select {
	case <-got:
		t.Error("packet reached the home network")
	case <-time.After(300 * time.Millisecond):
	}
	// two allocations do reach each other
	b, err := client(t, srv, first(s.Credentials("bob")), second(s.Credentials("bob"))).Allocate()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	_, _ = b.WriteTo([]byte("open"), a.LocalAddr())
	if _, err = a.WriteTo([]byte("hi bob"), b.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 99)
	_ = b.SetReadDeadline(time.Now().Add(time.Second))
	n, from, err := b.ReadFrom(buf)
	if err != nil || string(buf[:n]) != "hi bob" || from.String() != a.LocalAddr().String() {
		t.Fatal(string(buf[:n]), from, err)
	}
}

func TestCredentials(t *testing.T) {
	s := start(t)
	u, p := s.Credentials("amy")
	for name, c := range map[string][2]string{"wrong password": {u, "nope"}, "other user, same password": {u + "x", p},
		"expired": old(s, "amy", -time.Second), "no user": {strings.Split(u, ":")[0], p}} {
		if r, err := client(t, srv, c[0], c[1]).Allocate(); err == nil {
			r.Close()
			t.Errorf("%s: accepted", name)
		}
	}
	// a call that outlives its credential keeps its relay
	c := old(s, "amy", time.Second)
	r, err := client(t, srv, c[0], c[1]).Allocate()
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2100 * time.Millisecond)
	if _, err = r.WriteTo([]byte("x"), &net.UDPAddr{IP: net.IPv4(192, 0, 0, 8), Port: 50000}); err != nil { // CreatePermission after expiry
		t.Errorf("running call cut off: %v", err)
	}
	r.Close()
}

func TestQuota(t *testing.T) {
	s := start(t)
	u, p := s.Credentials("amy")
	var open []net.PacketConn
	for i := range maxPerUser + 1 {
		r, err := client(t, srv, u, p).Allocate()
		if (err == nil) != (i < maxPerUser) {
			t.Fatalf("allocation %d: %v", i, err)
		}
		if err == nil {
			open = append(open, r)
		} else {
			t.Log(err)
		}
	}
	for _, r := range open {
		r.Close()
	}
	time.Sleep(200 * time.Millisecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.total != 0 || len(s.inUse) != 0 {
		t.Errorf("%d left", s.total)
	}
}

func old(s *Server, user string, in time.Duration) [2]string {
	u := strings.Join([]string{unix(time.Now().Add(in)), user}, ":")
	return [2]string{u, s.password(u)}
}
func unix(t time.Time) string   { return strconv.FormatInt(t.Unix(), 10) }
func first(a, _ string) string  { return a }
func second(_, b string) string { return b }
