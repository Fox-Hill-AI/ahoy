package hat

import "math"

// resample changes between 8000 samples a second and a multiple of that, for
// sound cards that can't do 8000.
type resample struct {
	by   int
	taps []float64
	past []float64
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
		r.past = make([]float64, n-1)
	}
	return r
}

func toInt(v float64) int16 { return int16(math.Round(32767 * max(-1, min(1, v)))) }

// up fills out, both channels.
func (r *resample) up(x *[block]float64, out []int16) {
	if r.by == 1 {
		for i, v := range x {
			out[2*i] = toInt(v)
			out[2*i+1] = out[2*i]
		}
		return
	}
	in := append([]float64(nil), r.past...)
	for _, v := range x {
		in = append(in, v*float64(r.by))
		in = append(in, make([]float64, r.by-1)...)
	}
	for i := range block * r.by {
		sum := 0.
		for j := (r.by - (i+len(r.past)-len(r.taps)+1)%r.by) % r.by; j < len(r.taps); j += r.by { // the rest is zero
			sum += in[i+j] * r.taps[j]
		}
		out[2*i] = toInt(sum)
		out[2*i+1] = out[2*i]
	}
	copy(r.past, in[len(in)-len(r.past):])
}

// down takes both channels together.
func (r *resample) down(in []int16, x *[block]float64) {
	one := func(i int) float64 { return (float64(in[2*i]) + float64(in[2*i+1])) / 65536 }
	if r.by == 1 {
		for i := range x {
			x[i] = one(i)
		}
		return
	}
	all := append([]float64(nil), r.past...)
	for i := range block * r.by {
		all = append(all, one(i))
	}
	for i := range x {
		sum := 0.
		for j, t := range r.taps {
			sum += all[i*r.by+j] * t
		}
		x[i] = sum
	}
	copy(r.past, all[len(all)-len(r.past):])
}
