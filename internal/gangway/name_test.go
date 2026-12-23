package gangway

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/pion/mdns/v2"
	"golang.org/x/net/ipv4"
)

// somewhere is an address of this computer on a real network.
func somewhere(t *testing.T) netip.Addr {
	all, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range all {
		as, _ := i.Addrs()
		for _, a := range as {
			if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Is4() && !p.Addr().IsLoopback() && i.Flags&net.FlagMulticast != 0 && i.Flags&net.FlagUp != 0 {
				return p.Addr()
			}
		}
	}
	t.Skip("this computer has no network")
	return netip.Addr{}
}

func TestName(t *testing.T) {
	us := somewhere(t)
	ctx, stop := context.WithCancel(t.Context())
	ready, ended := make(chan struct{}), make(chan error, 1)
	go func() { ended <- Announce(ctx, us, func() { close(ready) }) }()
	select {
	case <-ready:
	case err := <-ended:
		t.Fatal(err)
	case <-time.After(10 * time.Second):
		t.Fatal("not ready")
	}

	on, err := portOf(us)
	if err != nil {
		t.Fatal(err)
	}
	group, _ := net.ResolveUDPAddr("udp4", mdns.DefaultAddressIPv4)
	c, err := net.ListenMulticastUDP("udp4", &on, group)
	if err != nil {
		t.Fatal(err)
	}
	phone, err := mdns.NewServer(ipv4.NewPacketConn(c), nil, mdns.WithInterfaces(on))
	if err != nil {
		t.Fatal(err)
	}
	defer phone.Close()
	soon, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, got, err := phone.QueryAddr(soon, Name); err != nil || got.Unmap() != us {
		t.Errorf("a phone finds the box at %v, %v; it is at %v", got, err, us)
	}

	stop()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("ended with %v", err)
	}
	if err := Announce(t.Context(), netip.MustParseAddr("192.0.2.99"), nil); err == nil {
		t.Error("announces an address we don't have")
	}
}
