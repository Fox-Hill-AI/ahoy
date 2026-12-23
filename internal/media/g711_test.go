package media

import (
	"testing"

	"github.com/pion/rtp"
)

// Every value must survive a round trip, and the two laws must agree on loudness.
func TestG711(t *testing.T) {
	near := func(a, b int16) bool {
		d, size := int(a)-int(b), max(int(a), -int(a))
		return max(d, -d) <= size/16+16
	}
	for i := range 256 {
		b := byte(i)
		if got := Encode(Decode(b)); got != b && b != 0x7F { // 0x7F is minus zero
			t.Errorf("mu-law %#x came back as %#x", b, got)
		}
		if got := encodeA(decodeA(b)); got != b {
			t.Errorf("A-law %#x came back as %#x", b, got)
		}
		if a := decodeA(toA[b]); !near(Decode(b), a) {
			t.Errorf("mu-law %#x is %d, in A-law it is %d", b, Decode(b), a)
		}
		if u := Decode(fromA[b]); !near(decodeA(b), u) {
			t.Errorf("A-law %#x is %d, in mu-law it is %d", b, decodeA(b), u)
		}
	}
	// Values from the tables in ITU-T G.711: silence and the loudest sound.
	if encodeA(0) != 0xD5 || encodeA(32767) != 0xAA || encodeA(-32768) != 0x2A {
		t.Errorf("A-law edges: %#x %#x %#x", encodeA(0), encodeA(32767), encodeA(-32768))
	}
	tone := &rtp.Packet{Payload: Tone(200, .3, 440)}
	if back := FromA(ToA(tone)); Share(back.Payload, 440) < .97 {
		t.Error("a tone does not survive the way there and back")
	}
}
