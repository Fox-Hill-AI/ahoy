package hat

import (
	"math"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
)

// asks recognizes the two sounds of an ordinary telephone that ask for something: the dial tone, and the fast
// beeping of a telephone that was left off the hook.
func asks(mulaw []byte) (toDial, toHangUp bool) {
	x := mulaw[:min(len(mulaw), 2400)]
	if len(x) < 1600 {
		return false, false
	}
	has := func(a, b float64) bool { return media.Share(x, a) > .3 && media.Share(x, b) > .3 }
	return has(350, 440), has(480, 620)
}

// loudest gives the byte with the most sound in it.
func loudest(mulaw []byte) byte {
	most := byte(0xFF)
	for _, b := range mulaw {
		if b|0x80 < most|0x80 { // the lower, the louder
			most = b
		}
	}
	return most
}

// The rhythms of the bell, in milliseconds of sound and silence. The first one is
// the usual one.
var rhythms = [5][]int{
	{1600, 2400},
	{600, 300, 600, 2500},
	{300, 200, 300, 200, 900, 2100},
	{900, 250, 300, 2550},
	{250, 150, 250, 150, 250, 150, 250, 1550}, // supper
}

// ring writes the next block of the bell, and says where the one after it starts.
// Two notes that take turns are easier to notice than one, and also come out of a
// very small speaker.
func ring(out *[block]float64, pattern, at int) int {
	r := rhythms[0]
	if pattern >= 1 && pattern <= len(rhythms) {
		r = rhythms[pattern-1]
	}
	all := 0
	for _, ms := range r {
		all += ms * media.Rate / 1000
	}
	for i := range out {
		t := (at + i) % all
		for n, ms := range r {
			long := ms * media.Rate / 1000
			if t >= long {
				t -= long
				continue
			}
			if n%2 == 0 {
				hz := 880.
				if t/400%2 == 1 { // 20 times a second
					hz = 1108.7
				}
				soft := min(1, float64(t+1)/80, float64(long-t)/80)
				v := math.Sin(2 * math.Pi * hz * float64(t%400) / media.Rate)
				edge := min(1, float64(t%400+1)/20, float64(400-t%400)/20)
				out[i] = .3 * v * soft * edge
			}
			break
		}
	}
	return (at + block) % all
}
