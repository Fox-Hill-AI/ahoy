package media

import "github.com/pion/rtp"

// Telephones in most countries outside North America and Japan speak A-law, the
// sister of mu-law. Browsers know both, but one table lookup per sample is easier
// than offering both everywhere.
var toA, fromA = func() (to, from [256]byte) {
	for i := range 256 {
		to[i], from[i] = encodeA(Decode(byte(i))), Encode(decodeA(byte(i)))
	}
	return
}()

func encodeA(s int16) byte {
	x, mask := int(s)>>3, byte(0xD5)
	if x < 0 {
		x, mask = -x-1, 0x55
	}
	seg := 0
	for seg < 8 && x > 0x20<<seg-1 {
		seg++
	}
	if seg == 8 {
		return 0x7F ^ mask
	}
	return byte(seg<<4|(x>>max(1, seg))&0x0F) ^ mask
}

func decodeA(b byte) int16 {
	b ^= 0x55
	x, seg := int(b&0x0F)<<4+8, b>>4&7
	if seg > 0 {
		x = (x + 0x100) << (seg - 1)
	}
	if b&0x80 == 0 {
		x = -x
	}
	return int16(x)
}

// ToA gives a copy of a mu-law packet in A-law.
func ToA(p *rtp.Packet) *rtp.Packet { return convert(p, &toA) }

// FromA gives a copy of an A-law packet in mu-law.
func FromA(p *rtp.Packet) *rtp.Packet { return convert(p, &fromA) }

func convert(p *rtp.Packet, table *[256]byte) *rtp.Packet {
	q := *p
	q.Payload = make([]byte, len(p.Payload))
	for i, b := range p.Payload {
		q.Payload[i] = table[b]
	}
	return &q
}
