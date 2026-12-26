//go:build linux

package main

import (
	"context"
	"net"
	"net/netip"
	"syscall"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/sys/unix"

	"github.com/Fox-Hill-AI/ahoy/internal/dhcp"
	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
)

// beHost gives the guests on our own Wi-Fi an address, and tells them that every name in the world is us. That way a
// cell phone notices that it has to show our page first.
func beHost(ctx context.Context, port string) (stop func(), err error) {
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var err error
		if e := c.Control(func(fd uintptr) {
			if err = unix.SetsockoptString(int(fd), unix.SOL_SOCKET, unix.SO_BINDTODEVICE, port); err == nil {
				err = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_BROADCAST, 1)
			}
		}); e != nil {
			return e
		}
		return err
	}}
	addresses, err := lc.ListenPacket(ctx, "udp4", ":67")
	if err != nil {
		return nil, err
	}
	names, err := lc.ListenPacket(ctx, "udp4", mooring.Own.Addr().String()+":53")
	if err != nil {
		_ = addresses.Close()
		return nil, err
	}
	s := &dhcp.Server{Net: mooring.Own, Lease: 10 * time.Minute}
	go func() { _ = s.Serve(addresses) }()
	go serveNames(names, mooring.Own.Addr())
	return func() { _ = addresses.Close(); _ = names.Close() }, nil
}

func serveNames(c net.PacketConn, us netip.Addr) {
	b := make([]byte, 1500)
	for {
		n, from, err := c.ReadFrom(b)
		if err != nil {
			return
		}
		if a := named(b[:n], us); a != nil {
			_, _ = c.WriteTo(a, from)
		}
	}
}

// named answers one question about a name. Everybody has our address, and nothing else.
func named(question []byte, us netip.Addr) []byte {
	var p dnsmessage.Parser
	h, err := p.Start(question)
	if err != nil || h.Response || h.OpCode != 0 {
		return nil
	}
	q, err := p.Question()
	if err != nil {
		return nil
	}
	b := dnsmessage.NewBuilder(make([]byte, 0, 512), dnsmessage.Header{ID: h.ID, Response: true, Authoritative: true, RecursionDesired: h.RecursionDesired, RecursionAvailable: true})
	b.EnableCompression()
	if b.StartQuestions() != nil || b.Question(q) != nil || b.StartAnswers() != nil {
		return nil
	}
	if q.Class == dnsmessage.ClassINET && (q.Type == dnsmessage.TypeA || q.Type == dnsmessage.TypeALL) {
		// Forgotten at once, so that the cell phone finds the real ones as soon as it's back on the home Wi-Fi.
		if b.AResource(dnsmessage.ResourceHeader{Name: q.Name, Class: q.Class, TTL: 0}, dnsmessage.AResource{A: us.As4()}) != nil {
			return nil
		}
	}
	a, err := b.Finish()
	if err != nil {
		return nil
	}
	return a
}
