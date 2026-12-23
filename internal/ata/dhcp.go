package ata

import (
	"encoding/binary"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"sync/atomic"
	"time"
)

const (
	leaseTime = time.Hour
	firstHost = 10 // addresses .10 to .59
	hosts     = 50
)

// serveDHCP answers on pc until it is closed.
func serveDHCP(pc net.PacketConn, t *leases, log *slog.Logger) error {
	buf := make([]byte, 1500)
	for {
		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			return err
		}
		if !t.alone.Load() {
			continue
		}
		if r := t.answer(buf[:n], time.Now()); r != nil {
			// An asker without an address can only hear what goes to all. One that has its address may only hear that.
			to := &net.UDPAddr{IP: net.IPv4bcast, Port: 68}
			if c := net.IP(r[12:16]); !c.IsUnspecified() {
				to.IP = c
			}
			if _, err := pc.WriteTo(r, to); err != nil {
				log.Debug("no DHCP answer sent", "err", err)
			}
		}
	}
}

type lease struct {
	host  int
	until time.Time
}

// leases hands out addresses and tells an adapter where to fetch its settings.
type leases struct {
	net    netip.Prefix // our address and the size of the network
	config string       // web address of the settings
	by     map[[6]byte]lease
	alone  atomic.Bool // nobody else gives out addresses on this cable
	log    *slog.Logger
}

// DHCP message types and options, RFC 2131 and 2132.
const (
	discover, offer, request, decline, ack, nak, release, inform = 1, 2, 3, 4, 5, 6, 7, 8

	optMask, optRouter, optDNS                                    = 1, 3, 6
	optAddress, optLease, optType, optServer, optRenew, optRebind = 50, 51, 53, 54, 58, 59
	optWants, optMaker                                            = 55, 60
	optConfig, optConfigGS                                        = 66, 160
)

// answer reads one message from an asker and makes the reply, or returns nil if it needs none.
func (t *leases) answer(m []byte, now time.Time) []byte {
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
	us := t.net.Addr()
	mac := [6]byte(m[28:34])
	if id := opt[optServer]; id != nil {
		if a, ok := netip.AddrFromSlice(id); !ok || a != us {
			return nil // meant for somebody else
		}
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
		delete(t.by, mac)
		return nil
	default:
		return nil
	}
	var give netip.Addr
	if opt[optType][0] == inform {
		if !t.net.Contains(netip.AddrFrom4([4]byte(m[12:16]))) {
			return nil
		}
	} else {
		want, _ := netip.AddrFromSlice(opt[optAddress])
		if !want.IsValid() {
			if a := netip.AddrFrom4([4]byte(m[12:16])); !a.IsUnspecified() {
				want = a // renewing
			}
		}
		give = t.pick(mac, want, now)
		if !give.IsValid() {
			return nil
		}
		_, known := t.by[mac]
		if kind == ack && want.IsValid() && want != give {
			if !known && t.net.Contains(want) {
				return nil // it will ask again without a wish
			}
			// Most likely an adapter that was tried on the home router before. A "no" makes it ask afresh at once. It can't
			// take a good address from anybody, because we only answer while nobody else gives out addresses here.
			kind = nak
		}
		if !known && t.log != nil {
			t.log.Info("a device asks for an address", "mac", net.HardwareAddr(mac[:]).String(), "gets", give, "maker", string(opt[optMaker]), "wants", fmt.Sprint(opt[optWants]))
		}
		if kind == ack {
			t.by[mac] = lease{t.host(give), now.Add(leaseTime)}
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
			put(optLease, num(leaseTime))
			put(optRenew, num(leaseTime/2))
			put(optRebind, num(leaseTime*7/8))
		}
		if kind == ack {
			copy(r[12:16], m[12:16])
		}
		copy(r[20:24], us.AsSlice())
		put(optMask, net.CIDRMask(t.net.Bits(), 32))
		// We name ourselves as the way out, but the box passes nothing on: the adapter can only talk to us.
		put(optRouter, us.AsSlice())
		put(optDNS, us.AsSlice())
		put(optConfig, []byte(t.config))
		put(optConfigGS, []byte(t.config))
	}
	r = append(r, 255)
	for len(r) < 300 { // some old devices drop shorter messages
		r = append(r, 0)
	}
	return r
}

func (t *leases) host(a netip.Addr) int { b := a.As4(); return int(b[3]) }

func (t *leases) at(host int) netip.Addr {
	b := t.net.Masked().Addr().As4()
	b[3] = byte(host)
	return netip.AddrFrom4(b)
}

// pick keeps an asker on its address, else gives it the one it wants if that is free, else the first free one.
func (t *leases) pick(mac [6]byte, want netip.Addr, now time.Time) netip.Addr {
	if l, ok := t.by[mac]; ok {
		return t.at(l.host)
	}
	used := map[int]bool{t.host(t.net.Addr()): true}
	for m, l := range t.by {
		if now.After(l.until.Add(leaseTime)) {
			delete(t.by, m)
			continue
		}
		used[l.host] = true
	}
	if want.Is4() && t.net.Contains(want) {
		if h := t.host(want); h >= firstHost && h < firstHost+hosts && !used[h] {
			return want
		}
	}
	for h := firstHost; h < firstHost+hosts; h++ {
		if !used[h] {
			return t.at(h)
		}
	}
	return netip.Addr{}
}
