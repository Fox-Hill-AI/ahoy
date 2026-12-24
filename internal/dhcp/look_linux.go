package dhcp

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"time"
)

const (
	lookTime  = 5 * time.Second // a home router may try an address out for some seconds before it offers it
	lookAgain = time.Minute     // after a power cut the router may be slower than we are
	lookSoon  = 5 * time.Second // while there is another one
)

// Look asks who gives out addresses on a network port, and returns the first who does, or nobody after a few seconds.
// It takes nothing, and changes nothing here. It needs CAP_NET_RAW.
func Look(ctx context.Context, port string) (netip.Addr, error) {
	ifc, err := net.InterfaceByName(port)
	if err != nil {
		return netip.Addr{}, err
	}
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, int(swap(syscall.ETH_P_IP)))
	if err != nil {
		return netip.Addr{}, fmt.Errorf("can't look for other networks on %s: %w", port, err)
	}
	defer syscall.Close(fd)
	if err := syscall.Bind(fd, &syscall.SockaddrLinklayer{Protocol: swap(syscall.ETH_P_IP), Ifindex: ifc.Index}); err != nil {
		return netip.Addr{}, err
	}
	step := syscall.NsecToTimeval(int64(200 * time.Millisecond))
	if err := syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &step); err != nil {
		return netip.Addr{}, err
	}
	all := &syscall.SockaddrLinklayer{Protocol: swap(syscall.ETH_P_IP), Ifindex: ifc.Index, Halen: 6, Addr: [8]byte{255, 255, 255, 255, 255, 255}}
	buf, id, begin := make([]byte, 2048), rand.Uint32(), time.Now()
	for sent := 0; time.Since(begin) < lookTime && ctx.Err() == nil; {
		if time.Since(begin) >= time.Duration(sent)*time.Second && sent < 3 {
			sent++
			if err := syscall.Sendto(fd, looking(ifc.HardwareAddr, id), 0, all); err != nil && !errors.Is(err, syscall.ENETDOWN) {
				return netip.Addr{}, err
			}
		}
		if n, _, err := syscall.Recvfrom(fd, buf, 0); err == nil {
			if other := offeredBy(buf[:n], id); other.IsValid() {
				return other, nil
			}
		}
	}
	return netip.Addr{}, ctx.Err()
}

// Plugs counts every time a plug goes in or out of a network port.
func Plugs(port string) string {
	b, _ := os.ReadFile("/sys/class/net/" + port + "/carrier_changes")
	return strings.TrimSpace(string(b))
}

// ErrGone is what Watch returns when the network port isn't there any more.
var ErrGone = errors.New("the network port has gone")

// Watch makes sure that we are the only one on a cable who gives out addresses, and that it is still the same cable.
// Without this, a box plugged into the home router by mistake would take the whole home network down. It tells say
// what it found after every look, and returns when ctx ends or the network port is gone.
func Watch(ctx context.Context, port string, say func(alone bool, other netip.Addr)) error {
	ifc, err := net.InterfaceByName(port)
	if err != nil {
		return err
	}
	last := ""
	next := time.Time{}
	for ctx.Err() == nil {
		if now, err := net.InterfaceByName(port); err != nil || now.Index != ifc.Index {
			return fmt.Errorf("%s: %w", port, ErrGone)
		}
		seen := Plugs(port)
		if seen == last && time.Now().Before(next) {
			select {
			case <-ctx.Done():
			case <-time.After(500 * time.Millisecond):
			}
			continue
		}
		if seen != last {
			say(false, netip.Addr{}) // something was plugged in or out: look first
		}
		last = seen
		other, err := Look(ctx, port)
		if err != nil {
			return err
		}
		if Plugs(port) != last {
			continue
		}
		say(!other.IsValid(), other)
		next = time.Now().Add(lookAgain)
		if other.IsValid() {
			next = time.Now().Add(lookSoon)
		}
	}
	return ctx.Err()
}

func swap(v uint16) uint16 { return v<<8 | v>>8 }

// looking is the question "who gives out addresses here?" as a whole IPv4 packet. It comes from 0.0.0.0, like that of
// any new device: a router may not listen to an address that isn't its own.
func looking(mac net.HardwareAddr, id uint32) []byte {
	m := make([]byte, 240)
	m[0], m[1], m[2] = 1, 1, 6
	binary.BigEndian.PutUint32(m[4:], id)
	m[10] = 0x80 // answer to all
	copy(m[28:34], mac)
	binary.BigEndian.PutUint32(m[236:], 0x63825363)
	m = append(m, optType, 1, discover, 255)
	for len(m) < 300 {
		m = append(m, 0)
	}
	b := make([]byte, 28, 28+len(m))
	b[0], b[8], b[9] = 0x45, 64, 17
	binary.BigEndian.PutUint16(b[2:], uint16(28+len(m)))
	copy(b[16:], []byte{255, 255, 255, 255})
	sum := uint32(0)
	for i := 0; i < 20; i += 2 {
		sum += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	binary.BigEndian.PutUint16(b[10:], ^uint16(sum+sum>>16))
	binary.BigEndian.PutUint16(b[20:], 68)
	binary.BigEndian.PutUint16(b[22:], 67)
	binary.BigEndian.PutUint16(b[24:], uint16(8+len(m))) // no checksum, that is allowed
	return append(b, m...)
}

// offeredBy returns who answered our question, if this packet is such an answer.
func offeredBy(b []byte, id uint32) netip.Addr {
	if len(b) < 20 || b[0]>>4 != 4 || b[9] != 17 {
		return netip.Addr{}
	}
	from, n := netip.AddrFrom4([4]byte(b[12:16])), int(b[0]&15)*4
	if n < 20 || len(b) < n+8+240 || binary.BigEndian.Uint16(b[n+2:]) != 68 {
		return netip.Addr{}
	}
	if m := b[n+8:]; m[0] != 2 || binary.BigEndian.Uint32(m[4:]) != id || binary.BigEndian.Uint32(m[236:]) != 0x63825363 {
		return netip.Addr{}
	}
	return from
}
