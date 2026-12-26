package relay

import (
	"net"
	"net/netip"
	"sync"
	"time"

	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// A wildcard UDP socket answers from the address the kernel prefers, not the one the
// phone wrote to. With two addresses on one network (normal for IPv6) phones then drop
// the reply. replyConn remembers where each client wrote and answers from there.
type replyConn struct {
	*net.UDPConn
	read  func(b []byte) (int, net.IP, net.Addr, error)
	write func(b []byte, from net.IP, to net.Addr) (int, error)

	mu    sync.Mutex
	local map[netip.AddrPort]via
}
type via struct {
	ip   net.IP
	seen time.Time
}

func listen4(port int) (net.PacketConn, error) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil {
		return nil, err
	}
	p := ipv4.NewPacketConn(c)
	if err = p.SetControlMessage(ipv4.FlagDst, true); err != nil {
		return c, nil // platform without it (Windows): plain socket
	}
	return &replyConn{UDPConn: c, local: map[netip.AddrPort]via{},
		read: func(b []byte) (int, net.IP, net.Addr, error) {
			n, cm, from, err := p.ReadFrom(b)
			if cm == nil {
				return n, nil, from, err
			}
			return n, cm.Dst, from, err
		},
		write: func(b []byte, ip net.IP, to net.Addr) (int, error) {
			return p.WriteTo(b, &ipv4.ControlMessage{Src: ip}, to)
		}}, nil
}

func listen6(port int) (net.PacketConn, error) {
	c, err := net.ListenUDP("udp6", &net.UDPAddr{Port: port})
	if err != nil {
		return nil, err
	}
	p := ipv6.NewPacketConn(c)
	if err = p.SetControlMessage(ipv6.FlagDst, true); err != nil {
		return c, nil
	}
	return &replyConn{UDPConn: c, local: map[netip.AddrPort]via{},
		read: func(b []byte) (int, net.IP, net.Addr, error) {
			n, cm, from, err := p.ReadFrom(b)
			if cm == nil {
				return n, nil, from, err
			}
			return n, cm.Dst, from, err
		},
		write: func(b []byte, ip net.IP, to net.Addr) (int, error) {
			return p.WriteTo(b, &ipv6.ControlMessage{Src: ip}, to)
		}}, nil
}

func key(a net.Addr) (netip.AddrPort, bool) {
	u, ok := a.(*net.UDPAddr)
	if !ok {
		return netip.AddrPort{}, false
	}
	return u.AddrPort(), true
}

func (c *replyConn) ReadFrom(b []byte) (int, net.Addr, error) {
	n, ip, from, err := c.read(b)
	if k, ok := key(from); ok && err == nil && ip != nil {
		c.mu.Lock()
		now := time.Now()
		if old, seen := c.local[k]; !seen || now.Sub(old.seen) > time.Minute || !old.ip.Equal(ip) {
			if !seen && len(c.local) >= 4096 { // flood of spoofed senders: forget the idle ones
				for a, v := range c.local {
					if now.Sub(v.seen) > 11*time.Minute || len(c.local) > 8192 {
						delete(c.local, a)
					}
				}
			}
			c.local[k] = via{append(net.IP(nil), ip...), now}
		}
		c.mu.Unlock()
	}
	return n, from, err
}

func (c *replyConn) WriteTo(b []byte, to net.Addr) (int, error) {
	if k, ok := key(to); ok {
		c.mu.Lock()
		v, seen := c.local[k]
		c.mu.Unlock()
		if seen {
			return c.write(b, v.ip, to)
		}
	}
	return c.UDPConn.WriteTo(b, to)
}
