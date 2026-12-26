package dhcp

import (
	"encoding/binary"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestLooking(t *testing.T) {
	b := looking(net.HardwareAddr{0, 1, 2, 3, 4, 5}, 77)
	sum := uint32(0)
	for i := 0; i < 20; i += 2 {
		sum += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	if uint16(sum+sum>>16) != 0xFFFF || int(binary.BigEndian.Uint16(b[2:])) != len(b) || int(binary.BigEndian.Uint16(b[24:])) != len(b)-20 {
		t.Errorf("bad packet % x", b[:28])
	}
	// Our own server must understand it, and we its answer.
	l := testLeases()
	r := l.Answer(b[28:], time.Now())
	p := append(make([]byte, 28), r...)
	p[0], p[9], p[23] = 0x45, 17, 68
	copy(p[12:], []byte{192, 168, 1, 1})
	if a := offeredBy(p, 77); a != netip.MustParseAddr("192.168.1.1") {
		t.Errorf("answer from %v", a)
	}
	if offeredBy(p, 78).IsValid() || offeredBy(b, 77).IsValid() || offeredBy(p[:200], 77).IsValid() || offeredBy(nil, 77).IsValid() {
		t.Error("took something else for an answer")
	}
}
