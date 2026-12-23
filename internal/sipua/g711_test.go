package sipua

import "math"

// MuLaw encodes one 16-bit sample. Only our own tones need it; calls are never transcoded.
func MuLaw(s int16) byte {
	const bias, clip = 0x84, 32635
	v, sign := int(s), byte(0)
	if v < 0 {
		v, sign = -v, 0x80
	}
	v = min(v, clip) + bias
	exp := 7
	for m := 0x4000; v&m == 0 && exp > 0; m >>= 1 {
		exp--
	}
	return ^(sign | byte(exp<<4) | byte(v>>(exp+3))&0x0f)
}

// MuLawDecode is the inverse.
func MuLawDecode(b byte) int16 {
	b = ^b
	v := ((int(b&0x0f)<<3 + 0x84) << (b >> 4 & 7)) - 0x84
	if b&0x80 != 0 {
		v = -v
	}
	return int16(v)
}

// Tone returns successive 20 ms mu-law frames of a sine wave.
func Tone(hz, amp float64) func() []byte {
	n := 0
	return func() []byte {
		b := make([]byte, frame)
		for i := range b {
			b[i] = MuLaw(int16(amp * math.Sin(2*math.Pi*hz*float64(n)/8000)))
			n++
		}
		return b
	}
}

// Goertzel gives the share (0..1) of the signal's energy that sits at hz.
func Goertzel(ulaw []byte, hz float64) float64 {
	if len(ulaw) == 0 {
		return 0
	}
	c := 2 * math.Cos(2*math.Pi*hz/8000)
	var s1, s2, e float64
	for _, b := range ulaw {
		x := float64(MuLawDecode(b))
		e += x * x
		s1, s2 = x+c*s1-s2, s1
	}
	if e == 0 {
		return 0
	}
	return 2 * (s1*s1 + s2*s2 - c*s1*s2) / (e * float64(len(ulaw)))
}
