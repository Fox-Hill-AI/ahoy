package ata

import (
	"encoding/binary"
	"net/netip"
	"testing"
	"time"
)

func ask(kind byte, mac byte, opts ...[]byte) []byte {
	m := make([]byte, 240)
	m[0], m[1], m[2] = 1, 1, 6
	copy(m[4:], []byte{1, 2, 3, mac})
	copy(m[28:], []byte{0, 0x0b, 0x82, 0, 0, mac})
	binary.BigEndian.PutUint32(m[236:], 0x63825363)
	m = append(m, optType, 1, kind)
	for _, o := range opts {
		m = append(m, o...)
	}
	return append(m, 255)
}

func options(m []byte) map[byte]string {
	o := map[byte]string{}
	for b := m[240:]; b[0] != 255; b = b[2+int(b[1]):] {
		o[b[0]] = string(b[2 : 2+int(b[1])])
	}
	return o
}

func testLeases() *leases {
	return &leases{net: netip.MustParsePrefix("10.77.0.1/24"), config: "http://10.77.0.1", by: map[[6]byte]lease{}}
}

func TestDHCP(t *testing.T) {
	l, now := testLeases(), time.Now()
	r := l.answer(ask(discover, 1), now)
	if r[0] != 2 || [4]byte(r[4:8]) != [4]byte{1, 2, 3, 1} || [4]byte(r[16:20]) != [4]byte{10, 77, 0, 10} || len(r) < 300 {
		t.Fatalf("offer: % x", r[:44])
	}
	o := options(r)
	if o[optType] != "\x02" || o[optServer] != "\x0a\x4d\x00\x01" || o[optMask] != "\xff\xff\xff\x00" || o[optConfig] != "http://10.77.0.1" {
		t.Errorf("offer options %q", o)
	}
	want := []byte{optAddress, 4, 10, 77, 0, 10}
	us := []byte{optServer, 4, 10, 77, 0, 1}
	r = l.answer(ask(request, 1, want, us), now)
	if options(r)[optType] != "\x05" || r[19] != 10 {
		t.Errorf("request: %q", options(r))
	}
	// A second adapter gets another address, even if it asks for the same.
	r = l.answer(ask(discover, 2, want), now)
	if r[19] != 11 {
		t.Errorf("second adapter got .%d", r[19])
	}
	// We don't say no to devices we don't know about an address of ours.
	if l.answer(ask(request, 2, want), now) != nil {
		t.Error("a stranger got an answer about a taken address")
	}
	l.answer(ask(request, 2), now)
	if o := options(l.answer(ask(request, 2, want), now)); o[optType] != "\x06" || o[optConfig] != "" {
		t.Errorf("taken address: %q", o)
	}
	// The first one comes back after a power cut and wants its old address.
	if r = l.answer(ask(request, 1, want), now.Add(time.Minute)); options(r)[optType] != "\x05" {
		t.Error("old address refused")
	}
	// We have restarted and know nothing, it still may keep its address.
	if r = testLeases().answer(ask(request, 1, want), now); options(r)[optType] != "\x05" || r[19] != 10 {
		t.Error("address refused after our restart")
	}
	// It was on the home network before: the "no" makes it ask afresh.
	if r = l.answer(ask(request, 3, []byte{optAddress, 4, 192, 168, 1, 5}), now); options(r)[optType] != "\x06" || options(r)[optConfig] != "" {
		t.Errorf("an address of another network: %q", options(r))
	}
	// Renewing: the answer goes to the address it has.
	m := ask(request, 1)
	copy(m[12:], []byte{10, 77, 0, 10})
	if r = l.answer(m, now); options(r)[optType] != "\x05" || [4]byte(r[12:16]) != [4]byte{10, 77, 0, 10} {
		t.Errorf("renewing: % x", r[:44])
	}
	m = ask(inform, 1)
	copy(m[12:], []byte{10, 77, 0, 10})
	if r = l.answer(m, now); options(r)[optConfig] == "" || options(r)[optLease] != "" || [4]byte(r[12:16]) != [4]byte{10, 77, 0, 10} {
		t.Errorf("inform: % x", r[:44])
	}
	for name, m := range map[string][]byte{
		"for another server": ask(request, 1, []byte{optServer, 4, 10, 77, 0, 9}),
		"release":            ask(release, 1),
		"inform from nobody": ask(inform, 1),
		"an answer":          append([]byte{2}, ask(discover, 1)[1:]...),
		"short":              ask(discover, 1)[:240],
		"broken option":      append(ask(discover, 1)[:243], 50, 200, 1),
		"nothing":            nil,
	} {
		if l.answer(m, now) != nil {
			t.Errorf("answered %s", name)
		}
	}
	// It never runs out for long: 50 at a time, and old ones are given again.
	l = testLeases()
	for i := range 50 {
		if l.answer(ask(request, byte(i)), now) == nil {
			t.Fatalf("no address for device %d", i)
		}
	}
	if l.answer(ask(discover, 99), now) != nil {
		t.Error("gave an address that is taken")
	}
	if l.answer(ask(discover, 99), now.Add(3*time.Hour)) == nil {
		t.Error("old addresses are not given again")
	}
}

func FuzzDHCP(f *testing.F) {
	f.Add(ask(discover, 1))
	f.Add(ask(request, 1, []byte{optAddress, 4, 10, 77, 0, 10}, []byte{optServer, 4, 10, 77, 0, 1}))
	f.Fuzz(func(t *testing.T, m []byte) { testLeases().answer(m, time.Now()) })
}
