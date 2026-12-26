package gangway

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"time"

	"github.com/pion/mdns/v2"
	"golang.org/x/net/ipv4"
)

// Name is what people type at home to find the box.
const Name = "ahoy.local"

// ErrTaken says that something else on the network has the name already, such as a second box.
var ErrTaken = errors.New("something else here is called " + Name)

// Announce answers for Name with our address until ctx ends. ready is called when the name works.
func Announce(ctx context.Context, us netip.Addr, ready func()) error {
	on, err := portOf(us)
	if err != nil {
		return err
	}
	listen := func() (*ipv4.PacketConn, error) {
		a, err := net.ResolveUDPAddr("udp4", mdns.DefaultAddressIPv4)
		if err != nil {
			return nil, err
		}
		c, err := net.ListenMulticastUDP("udp4", &on, a)
		if err != nil {
			return nil, err
		}
		return ipv4.NewPacketConn(c), nil
	}
	c, err := listen()
	if err != nil {
		return err
	}
	ask, err := mdns.NewServer(c, nil, mdns.WithInterfaces(on))
	if err != nil {
		_ = c.Close()
		return err
	}
	soon, cancel := context.WithTimeout(ctx, 2*time.Second)
	_, who, err := ask.QueryAddr(soon, Name)
	cancel()
	_ = ask.Close()
	if err == nil && who.Unmap() != us {
		return ErrTaken
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if c, err = listen(); err != nil {
		return err
	}
	s, err := mdns.NewServer(c, nil, mdns.WithInterfaces(on), mdns.WithLocalNames(Name), mdns.WithLocalAddress(us.AsSlice()))
	if err != nil {
		_ = c.Close()
		return err
	}
	ready()
	<-ctx.Done()
	_ = s.Close()
	return ctx.Err()
}

func portOf(us netip.Addr) (net.Interface, error) {
	all, err := net.Interfaces()
	if err != nil {
		return net.Interface{}, err
	}
	for _, i := range all {
		as, _ := i.Addrs()
		for _, a := range as {
			if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Unmap() == us {
				return i, nil
			}
		}
	}
	return net.Interface{}, errors.New("we have no such address any more")
}
