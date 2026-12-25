package hat

import (
	"encoding/binary"
	"math"
)

// form is how a sound card wants its numbers, one of the kernel's formats. All of them have the lowest byte first.
type form struct {
	number int // of the kernel
	bytes  int // in one number
	bits   int // of them that count, the lowest ones
}

// forms are those we speak, the usual one first. The second is what most microphones and amplifiers for makers want.
var forms = []form{{2, 2, 16}, {10, 4, 32}, {6, 4, 24}, {32, 3, 24}}

// put writes one number, which is between -1 and 1.
func (f form) put(b []byte, v float64) {
	most := float64(int64(1)<<(f.bits-1) - 1)
	n := uint32(int32(math.Round(most * max(-1, min(1, v)))))
	switch f.bytes {
	case 2:
		binary.LittleEndian.PutUint16(b, uint16(n))
	case 3:
		b[0], b[1], b[2] = byte(n), byte(n>>8), byte(n>>16)
	default:
		binary.LittleEndian.PutUint32(b, n)
	}
}

// get reads one.
func (f form) get(b []byte) float64 {
	var n uint32
	switch f.bytes {
	case 2:
		n = uint32(binary.LittleEndian.Uint16(b))
	case 3:
		n = uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16
	default:
		n = binary.LittleEndian.Uint32(b)
	}
	// Whatever stands above the bits that count is pushed out, and the sign comes to the top.
	return float64(int32(n<<(32-f.bits))) / (1 << 31)
}

// spread writes the same sound to every channel.
func (f form) spread(from []float64, b []byte, channels int) {
	for i, v := range from {
		one := b[i*channels*f.bytes:]
		f.put(one, v)
		for c := 1; c < channels; c++ {
			copy(one[c*f.bytes:], one[:f.bytes])
		}
	}
}

// gather takes the first two channels together. A card with more of them has the voice there, and what lies on the
// others is anybody's guess.
func (f form) gather(b []byte, channels int, to []float64) {
	use := min(channels, 2)
	for i := range to {
		sum := 0.
		for c := range use {
			sum += f.get(b[(i*channels+c)*f.bytes:])
		}
		to[i] = sum / float64(use)
	}
}
