package ata

import (
	"testing"

	"github.com/pion/rtp"
)

func TestKeyPresses(t *testing.T) {
	type pk struct {
		ssrc, time uint32
		key        byte
		end        bool
		length     uint16
	}
	for name, c := range map[string]struct {
		in   []pk
		want string
	}{
		"one press":            {[]pk{{1, 0, 5, false, 160}, {1, 0, 5, false, 320}, {1, 0, 5, true, 480}, {1, 0, 5, true, 480}}, "5"},
		"the same key again":   {[]pk{{1, 0, 5, false, 160}, {1, 0, 5, true, 480}, {1, 900, 5, false, 160}}, "55"},
		"first packets lost":   {[]pk{{1, 0, 5, true, 480}, {1, 900, 6, true, 480}}, "56"},
		"late":                 {[]pk{{1, 900, 5, true, 480}, {1, 0, 4, true, 480}, {1, 1800, 6, true, 480}}, "56"},
		"ten seconds":          {[]pk{{1, 7, 1, false, 160}, {1, 7, 1, false, 0xFFFF}, {1, 7 + 0xFFFF, 1, false, 160}, {1, 7 + 0xFFFF, 1, true, 14000}}, "1"},
		"twenty seconds":       {[]pk{{1, 7, 1, false, 65440}, {1, 7 + 65440, 1, false, 160}, {1, 7 + 65440, 1, false, 65440}, {1, 7 + 2*65440, 1, false, 160}, {1, 7 + 2*65440, 1, true, 14000}}, "1"},
		"long, then once more": {[]pk{{1, 7, 1, false, 0xFFFF}, {1, 7, 1, true, 0xFFFF}, {1, 7 + 0xFFFF + 500, 1, false, 160}}, "11"},
		"another stream":       {[]pk{{1, 900, 5, true, 480}, {2, 3, 5, false, 480}}, "55"},
		"clock set far back":   {[]pk{{1, 900000, 5, true, 480}, {1, 3, 6, false, 480}}, "56"},
		"clock past its end":   {[]pk{{1, 0xFFFFFF00, 5, true, 480}, {1, 900, 6, false, 480}}, "56"},
	} {
		var k keyPresses
		got := ""
		for _, p := range c.in {
			e := byte(10)
			if p.end {
				e |= 0x80
			}
			if key, ok := k.next(&rtp.Packet{Header: rtp.Header{SSRC: p.ssrc, Timestamp: p.time}, Payload: []byte{p.key, e, byte(p.length >> 8), byte(p.length)}}); ok {
				got += string('0' + key)
			}
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestOrder(t *testing.T) {
	var o order
	for i, c := range []struct {
		ssrc uint32
		seq  uint16
		want bool
	}{{1, 65534, true}, {1, 65535, true}, {1, 65535, false}, {1, 0, true}, {1, 2, true}, {1, 1, false}, {1, 3, true}, {1, 3, false}, {1, 4, true},
		{2, 9, true}, {2, 10, true}, {2, 5, false}, {2, 6, true}, {2, 7, true}, {2, 7, false}} {
		if got := o.next(&rtp.Packet{Header: rtp.Header{SSRC: c.ssrc, SequenceNumber: c.seq}}); got != c.want {
			t.Errorf("step %d, number %d: %v", i, c.seq, got)
		}
	}
}
