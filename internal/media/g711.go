package media

import "math"

// Rate is the sample rate of all sound here, and Frame the samples (and bytes)
// in 20 ms of it.
const (
	Rate  = 8000
	Frame = 160
)

// Encode turns one 16-bit sample into G.711 mu-law.
func Encode(s int16) byte {
	const bias, most = 0x84, 32635
	x := int(s)
	sign := 0
	if x < 0 {
		x, sign = -x, 0x80
	}
	x = min(x, most) + bias
	exp := 7
	for mask := 0x4000; x&mask == 0 && exp > 0; mask >>= 1 {
		exp--
	}
	return ^byte(sign | exp<<4 | (x>>(exp+3))&0x0f)
}

// Decode turns one G.711 mu-law byte into a 16-bit sample.
func Decode(b byte) int16 {
	b = ^b
	x := ((int(b&0x0f)<<3 + 0x84) << (b >> 4 & 7)) - 0x84
	if b&0x80 != 0 {
		x = -x
	}
	return int16(x)
}

// Tone makes mu-law sound of the given length from sine waves. amp is the
// loudness of each, from 0 to 1. The ends are rounded off so nothing clicks.
func Tone(ms int, amp float64, hz ...float64) []byte {
	b := make([]byte, ms*Rate/1000)
	const soft = Rate / 200
	for i := range b {
		var v float64
		for _, f := range hz {
			v += math.Sin(2 * math.Pi * f * float64(i) / Rate)
		}
		v *= amp * min(1, float64(i+1)/soft, float64(len(b)-i)/soft)
		b[i] = Encode(int16(32767 * max(-1, min(1, v))))
	}
	return b
}

// Hush makes silence of the given length.
func Hush(ms int) []byte {
	b := make([]byte, ms*Rate/1000)
	for i := range b {
		b[i] = 0xFF
	}
	return b
}

// Mix adds two frames together.
func Mix(a, b []byte) []byte {
	n := make([]byte, len(a))
	for i := range a {
		s := int(Decode(a[i]))
		if i < len(b) {
			s += int(Decode(b[i]))
		}
		n[i] = Encode(int16(max(-32768, min(32767, s))))
	}
	return n
}

// Share says how much of a sound's energy sits at hz, from 0 to 1. Tests use
// it to recognize a tone.
func Share(mulaw []byte, hz float64) float64 {
	c := 2 * math.Cos(2*math.Pi*hz/Rate)
	var s1, s2, e float64
	for _, m := range mulaw {
		v := float64(Decode(m))
		s1, s2 = v+c*s1-s2, s1
		e += v * v
	}
	if e == 0 {
		return 0
	}
	return 2 * (s1*s1 + s2*s2 - c*s1*s2) / (float64(len(mulaw)) * e)
}
