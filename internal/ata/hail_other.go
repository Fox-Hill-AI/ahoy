//go:build !linux

package ata

import (
	"fmt"
	"net"
	"net/netip"
)

// listenGroup hears what is sent to a group address, on the network that ip belongs to.
func listenGroup(at netip.AddrPort, ip netip.Addr) (*net.UDPConn, error) {
	all, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, i := range all {
		as, _ := i.Addrs()
		for _, a := range as {
			if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr() == ip {
				return net.ListenMulticastUDP("udp4", &i, net.UDPAddrFromAddrPort(at))
			}
		}
	}
	return nil, fmt.Errorf("no network has the address %s", ip)
}
