//go:build linux

package main

import (
	"encoding/binary"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

// A router can give the box another address in the same network. The old one has to go, and the new one has to stay.
func TestANewAddressStays(t *testing.T) {
	runtime.LockOSThread() // and it is never unlocked, so the thread and its network end with the test
	if err := unix.Unshare(unix.CLONE_NEWNET); err != nil {
		t.Skip("this needs a network of its own:", err)
	}
	if err := promote(); err != nil {
		t.Skip("this needs to change the kernel's settings:", err)
	}
	p := port("lo")
	if err := p.up(); err != nil {
		t.Fatal(err)
	}
	ifc, err := net.InterfaceByName("lo")
	if err != nil {
		t.Fatal(err)
	}
	add := func(a netip.Prefix) {
		ip := a.Addr().As4()
		m := binary.NativeEndian.AppendUint32([]byte{unix.AF_INET, byte(a.Bits()), 0, 0}, uint32(ifc.Index))
		m = append(append(m, attr(unix.IFA_LOCAL, ip[:])...), attr(unix.IFA_ADDRESS, ip[:])...)
		if _, err := tell(unix.NETLINK_ROUTE, unix.RTM_NEWADDR, m); err != nil {
			t.Fatal(a, err)
		}
	}
	if err := p.bare(netip.Prefix{}); err != nil {
		t.Fatal(err)
	}
	before, after := netip.MustParsePrefix("192.168.1.50/24"), netip.MustParsePrefix("192.168.1.60/24")
	add(before)
	var one oneAddress
	if got := one.of(p); !slices.Equal(got, []netip.Prefix{before}) {
		t.Fatalf("at first: %v", got)
	}
	add(after)
	if got := one.of(p); !slices.Equal(got, []netip.Prefix{after}) {
		t.Errorf("after a new address: %v", got)
	}
	if got := one.of(p); !slices.Equal(got, []netip.Prefix{after}) {
		t.Errorf("and later: %v", got)
	}
}
