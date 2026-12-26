// Package dhcp gives out addresses on the box's own small networks: the cable to the phone adapter, and the Wi-Fi that
// the box opens to be set up. Both have only a few guests, and the box passes nothing on for them.
package dhcp

import (
	"encoding/binary"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"time"
)

const (
	firstHost = 10 // addresses .10 to .59
	hosts     = 50
)

// Server hands out the addresses .10 to .59 of a network.
type Server struct {
	Net   netip.Prefix  // our address and the size of the network
	Lease time.Duration // an hour if it isn't set
	// Extra options go into every answer that gives an address, for example where an adapter finds its settings.
	Extra map[byte]string
	// Guest says who gets an answer. maker is what a device says about itself (option 60). Without it everybody does.
	Guest func(mac net.HardwareAddr, maker string) bool
	// Open says whether we may answer at all just now, for example because nobody else gives out addresses here.
	Open func() bool
	Log  *slog.Logger

	by map[[6]byte]lease
}

type lease struct {
	host  int
	until time.Time
}

// Serve answers on pc, which has port 67, until it is closed.
func (s *Server) Serve(pc net.PacketConn) error {
	buf := make([]byte, 1500)
	for {
		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			return err
		}
		if s.Open != nil && !s.Open() {
			continue
		}
		if r := s.Answer(buf[:n], time.Now()); r != nil {
			// An asker without an address can only hear what goes to all. One that has its address may only hear that.
			to := &net.UDPAddr{IP: net.IPv4bcast, Port: 68}
			if c := net.IP(r[12:16]); !c.IsUnspecified() {
				to.IP = c
			}
			if _, err := pc.WriteTo(r, to); err != nil {
				s.log().Debug("no DHCP answer sent", "err", err)
			}
		}
	}
}

func (s *Server) log() *slog.Logger {
	if s.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.Log
}

// DHCP message types and options, RFC 2131 and 2132.
const (
	discover, offer, request, decline, ack, nak, release, inform = 1, 2, 3, 4, 5, 6, 7, 8

	optMask, optRouter, optDNS                                    = 1, 3, 6
	optAddress, optLease, optType, optServer, optRenew, optRebind = 50, 51, 53, 54, 58, 59
	optWants, optMaker                                            = 55, 60
)

// Answer reads one message from an asker and makes the reply, or returns nil if it needs none.
func (s *Server) Answer(m []byte, now time.Time) []byte {
	if len(m) < 241 || m[0] != 1 || m[1] != 1 || m[2] != 6 || binary.BigEndian.Uint32(m[236:]) != 0x63825363 {
		return nil
	}
	opt := map[byte][]byte{}
	for o := m[240:]; len(o) > 0 && o[0] != 255; {
		if o[0] == 0 {
			o = o[1:]
			continue
		}
		if len(o) < 2 || len(o) < 2+int(o[1]) {
			return nil
		}
		opt[o[0]] = o[2 : 2+int(o[1])]
		o = o[2+int(o[1]):]
	}
	if len(opt[optType]) != 1 {
		return nil
	}
	if s.by == nil {
		s.by = map[[6]byte]lease{}
	}
	us := s.Net.Addr()
	mac := [6]byte(m[28:34])
	if id := opt[optServer]; id != nil {
		if a, ok := netip.AddrFromSlice(id); !ok || a != us {
			return nil // meant for somebody else
		}
	}
	if s.Guest != nil && !s.Guest(mac[:], string(opt[optMaker])) {
		return nil
	}
	kind := byte(0)
	switch opt[optType][0] {
	case discover:
		kind = offer
	case request:
		kind = ack
	case inform:
		kind = ack
	case release, decline:
		delete(s.by, mac)
		return nil
	default:
		return nil
	}
	last := s.Lease
	if last == 0 {
		last = time.Hour
	}
	var give netip.Addr
	if opt[optType][0] == inform {
		if !s.Net.Contains(netip.AddrFrom4([4]byte(m[12:16]))) {
			return nil
		}
	} else {
		want, _ := netip.AddrFromSlice(opt[optAddress])
		if !want.IsValid() {
			if a := netip.AddrFrom4([4]byte(m[12:16])); !a.IsUnspecified() {
				want = a // renewing
			}
		}
		give = s.pick(mac, want, now, last)
		if !give.IsValid() {
			return nil
		}
		_, known := s.by[mac]
		if kind == ack && want.IsValid() && want != give {
			if !known && s.Net.Contains(want) {
				return nil // it will ask again without a wish
			}
			// Most likely a device that was on another network before. A "no" makes it ask afresh at once. It can't take a good
			// address from anybody, because we only answer where nobody else gives out addresses.
			kind = nak
		}
		if !known {
			s.log().Info("a device asks for an address", "mac", net.HardwareAddr(mac[:]).String(), "gets", give, "maker", string(opt[optMaker]), "wants", fmt.Sprint(opt[optWants]))
		}
		if kind == ack {
			s.by[mac] = lease{s.host(give), now.Add(last)}
		}
	}

	r := make([]byte, 240, 400)
	r[0], r[1], r[2] = 2, 1, 6
	copy(r[4:8], m[4:8])     // transaction
	copy(r[10:12], m[10:12]) // flags
	copy(r[28:44], m[28:44]) // hardware address
	binary.BigEndian.PutUint32(r[236:], 0x63825363)
	put := func(code byte, v []byte) { r = append(append(r, code, byte(len(v))), v...) }
	num := func(d time.Duration) []byte { return binary.BigEndian.AppendUint32(nil, uint32(d/time.Second)) }
	put(optType, []byte{kind})
	put(optServer, us.AsSlice())
	if kind != nak {
		if give.IsValid() {
			copy(r[16:20], give.AsSlice())
			put(optLease, num(last))
			put(optRenew, num(last/2))
			put(optRebind, num(last*7/8))
		}
		if kind == ack {
			copy(r[12:16], m[12:16])
		}
		copy(r[20:24], us.AsSlice())
		put(optMask, net.CIDRMask(s.Net.Bits(), 32))
		// We name ourselves as the way out, but the box passes nothing on: guests can only talk to us.
		put(optRouter, us.AsSlice())
		put(optDNS, us.AsSlice())
		for code := range 255 {
			if v, ok := s.Extra[byte(code)]; ok {
				put(byte(code), []byte(v))
			}
		}
	}
	r = append(r, 255)
	for len(r) < 300 { // some old devices drop shorter messages
		r = append(r, 0)
	}
	return r
}

func (s *Server) host(a netip.Addr) int { b := a.As4(); return int(b[3]) }

func (s *Server) at(host int) netip.Addr {
	b := s.Net.Masked().Addr().As4()
	b[3] = byte(host)
	return netip.AddrFrom4(b)
}

// pick keeps an asker on its address, else gives it the one it wants if that is free, else the first free one.
func (s *Server) pick(mac [6]byte, want netip.Addr, now time.Time, last time.Duration) netip.Addr {
	if l, ok := s.by[mac]; ok {
		return s.at(l.host)
	}
	used := map[int]bool{s.host(s.Net.Addr()): true}
	for m, l := range s.by {
		if now.After(l.until.Add(last)) {
			delete(s.by, m)
			continue
		}
		used[l.host] = true
	}
	if want.Is4() && s.Net.Contains(want) {
		if h := s.host(want); h >= firstHost && h < firstHost+hosts && !used[h] {
			return want
		}
	}
	for h := firstHost; h < firstHost+hosts; h++ {
		if !used[h] {
			return s.at(h)
		}
	}
	return netip.Addr{}
}
