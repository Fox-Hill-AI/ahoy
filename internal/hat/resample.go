package hat

import "math"

// resample changes between 8000 samples a second and a multiple of that, for
// sound cards that can't do 8000.
type resample struct {
	by   int
	taps []float64
	wave []float64 // the end of what came before, as long as taps but one, and the block that is being changed
}

func newResample(by int) *resample {
	r := &resample{by: by}
	if by > 1 { // a low pass at 3700 Hz
		n := 32*by + 1
		r.taps = make([]float64, n)
		sum := 0.
		for i := range r.taps {
			x := float64(i-n/2) / float64(by)
			v := 1.
			if x != 0 {
				v = math.Sin(math.Pi*x*.925) / (math.Pi * x * .925)
			}
			v *= .5 - .5*math.Cos(2*math.Pi*(float64(i)+.5)/float64(n))
			r.taps[i], sum = v, sum+v
		}
		for i := range r.taps {
			r.taps[i] /= sum
		}
		r.wave = make([]float64, n-1+block*by)
	}
	return r
}

// up fills out, which is by times as long as a block.
func (r *resample) up(x *[block]float64, out []float64) {
	if r.by == 1 {
		copy(out, x[:])
		return
	}
	n := len(r.taps) - 1
	clear(r.wave[n:])
	for i, v := range x {
		r.wave[n+i*r.by] = v * float64(r.by)
	}
	for i := range out[:block*r.by] {
		sum, in := 0., r.wave[i:i+n+1]
		for j := (r.by - i%r.by) % r.by; j <= n; j += r.by { // the rest is zero
			sum += in[j] * r.taps[j]
		}
		out[i] = sum
	}
	copy(r.wave, r.wave[block*r.by:])
}

// down is the other way round.
func (r *resample) down(in []float64, x *[block]float64) {
	if r.by == 1 {
		copy(x[:], in)
		return
	}
	n := len(r.taps) - 1
	copy(r.wave[n:], in[:block*r.by])
	for i := range x {
		sum, in := 0., r.wave[i*r.by:]
		in = in[:len(r.taps)]
		for j, t := range r.taps {
			sum += in[j] * t
		}
		x[i] = sum
	}
	copy(r.wave, r.wave[block*r.by:])
}
