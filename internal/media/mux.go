package media

import (
	"net"
	"net/netip"
	"strings"
	"sync"

	"github.com/pion/ice/v4"
	"github.com/pion/logging"
)

// mux serves every call from one UDP port, with one socket per local address, and
// re-reads the address list whenever a call gathers candidates or restarts ICE.
//
// Why not pion's own two choices: a wildcard socket (NewUDPMuxDefault on 0.0.0.0/[::])
// answers from whatever source address the kernel likes, which breaks hosts with two
// addresses on one network (typical for IPv6); NewMultiUDPMuxFromPort has the right
// source addresses but binds them once, so a new DHCP lease or IPv6 prefix kills it.
type mux struct {
	port     int
	loopback bool
	log      logging.LeveledLogger

	mu     sync.Mutex
	byAddr map[netip.Addr]*ice.UDPMuxDefault
}

func newMux(port int, loopback bool, log logging.LeveledLogger) (*mux, error) {
	m := &mux{port: port, loopback: loopback, log: log, byAddr: map[netip.Addr]*ice.UDPMuxDefault{}}
	_, err := m.refresh()
	return m, err
}

func (m *mux) refresh() (addrs []netip.Addr, err error) {
	now := map[netip.Addr]bool{}
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || (i.Flags&net.FlagLoopback != 0) != m.loopback || skipInterface(i.Name) {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok {
				if ip, ok := netip.AddrFromSlice(n.IP); ok && !ip.Unmap().IsLinkLocalUnicast() {
					now[ip.Unmap()] = true
				}
			}
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for ip, x := range m.byAddr {
		if !now[ip] {
			_ = x.Close()
			delete(m.byAddr, ip)
		}
	}
	for ip := range now {
		if m.byAddr[ip] == nil {
			c, e := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip, uint16(m.port))))
			if e != nil { // e.g. an IPv6 address that is still "tentative": next call gets it
				err = e
				continue
			}
			m.byAddr[ip] = ice.NewUDPMuxDefault(ice.UDPMuxParams{UDPConn: c, Logger: m.log})
		}
		addrs = append(addrs, ip)
	}
	if len(addrs) > 0 {
		err = nil
	}
	return addrs, err
}

func skipInterface(name string) bool { // never advertise container bridges
	for _, p := range []string{"docker", "br-", "veth", "cni", "virbr"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// The rest implements ice.UDPMux.

func (m *mux) GetListenAddresses() (l []net.Addr) {
	addrs, err := m.refresh()
	if err != nil {
		m.log.Errorf("addresses: %v", err)
	}
	for _, a := range addrs {
		l = append(l, net.UDPAddrFromAddrPort(netip.AddrPortFrom(a, uint16(m.port))))
	}
	return l
}

func (m *mux) GetConn(ufrag string, addr net.Addr) (net.PacketConn, error) {
	u, _ := addr.(*net.UDPAddr)
	m.mu.Lock()
	defer m.mu.Unlock()
	if u != nil {
		if x := m.byAddr[u.AddrPort().Addr().Unmap()]; x != nil {
			return x.GetConn(ufrag, addr)
		}
	}
	return nil, net.ErrClosed
}

func (m *mux) RemoveConnByUfrag(ufrag string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.byAddr {
		x.RemoveConnByUfrag(ufrag)
	}
}

func (m *mux) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for a, x := range m.byAddr {
		_ = x.Close()
		delete(m.byAddr, a)
	}
	return nil
}
