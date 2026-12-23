package hat

import (
	"math"
	"math/cmplx"
	"math/rand/v2"
)

// echo takes the voice of the far end back out of what the microphones hear. A
// handset doesn't need this. With a speaker on the table the other person would
// hear every word of their own a moment later.
//
// It works in two steps. The first learns how sound travels from the speaker to
// the microphones, through the room, and subtracts what must arrive. This is a
// Kalman filter over blocks of the spectrum, after Enzner and Vary (2006) and
// Kuech, Mabande and Enzner (2014). It keeps its own idea of how sure it is, so
// two people talking at once don't lead it astray. The second step turns down the
// frequencies in which echo is still left, and evens out the hiss of the room.
type echo struct {
	far   [parts]spectrum // what was played, newest at now
	power [parts][bins]float64
	now   int
	path  [parts]spectrum      // the room, as it was learned
	doubt [parts][bins]float64 // how wrong that may be
	near  [bins]float64        // loudness of everything that isn't echo
	last  [block]float64       // of the far sound

	before, after float64       // smoothed: how loud it is before and after subtracting
	good          bool          // subtracting has helped a lot
	rest, sure    [wide]float64 // the newest two blocks after the first step, and the echo that was subtracted
	tail          [block]float64
	left          [bins]float64         // how much of the echo the first step leaves over
	spill         [levels][bins]float64 // how much of all echo turns up here, because a small speaker adds sounds of its own, more when it is loud
	loud          [bins]float64         // smoothed: what is left
	echoes        [bins]float64         // smoothed: the echo that was subtracted
	gain          [bins]float64
	hiss          [bins]float64 // loudness of the room when nobody speaks
	low, next     [bins]float64
	blocks        int
	voice         bool // the newest block is mostly somebody in the room
	rnd           *rand.Rand
}

const (
	parts  = 14 // blocks of memory: 224 ms of the room
	keep   = .9995
	levels = 8
	most   = .5 // of the echo, that the first step is trusted to leave over at worst
)

var window = func() (w [wide]float64) { // its square adds up to one over half its width
	for i := range w {
		w[i] = math.Sin(math.Pi * (float64(i) + .5) / wide)
	}
	return w
}()

func newEcho() *echo {
	e := &echo{rnd: rand.New(rand.NewPCG(1, 2))}
	for k := range bins {
		e.gain[k], e.low[k], e.next[k] = 1, math.Inf(1), math.Inf(1)
	}
	e.unsure()
	return e
}

// unsure makes it learn as fast as it can.
func (e *echo) unsure() {
	for i := range e.doubt {
		for k := range bins {
			e.doubt[i][k] = 1
		}
	}
	for k := range bins {
		e.left[k] = most
		for l := range e.spill {
			e.spill[l][k] = most / bins
		}
	}
}

// clean takes one block from the microphones, and what the speaker played at the
// same time. It gives back the voice of the person in the room, one block later.
// Everything is between -1 and 1.
func (e *echo) clean(mic, played *[block]float64) (out [block]float64) {
	e.now = (e.now + parts - 1) % parts
	var x [wide]float64
	copy(x[:block], e.last[:])
	copy(x[block:], played[:])
	e.last = *played
	e.far[e.now] = toSpectrum(&x)
	for k, c := range e.far[e.now] {
		e.power[e.now][k] = power(c)
	}

	// Step one: what must arrive, and what is different from it.
	var must spectrum
	for i := range parts {
		far, path := &e.far[(e.now+i)%parts], &e.path[i]
		for k := range must {
			must[k] += far[k] * path[k]
		}
	}
	echo := toSound(&must)
	var other [wide]float64
	copy(e.rest[:block], e.rest[block:])
	copy(e.sure[:block], e.sure[block:])
	for i := range block {
		other[block+i] = mic[i] - echo[block+i]
		e.rest[block+i], e.sure[block+i] = other[block+i], echo[block+i]
	}
	for i := range block {
		e.before += .0003 * (mic[i]*mic[i] - e.before)
		e.after += .0003 * (other[block+i]*other[block+i] - e.after)
	}
	switch {
	case e.after < .1*e.before:
		e.good = true
	case e.good && e.after > 1.3*e.before:
		// It helped, and now it makes things worse. Somebody has moved the box. To learn the
		// room from nothing is faster than to correct a wrong picture of it.
		e.good, e.path = false, [parts]spectrum{}
		e.unsure()
		copy(e.rest[block:], mic[:])
		copy(other[block:], mic[:])
	}
	e.learn(toSpectrum(&other))
	return e.soften()
}

// learn moves the picture of the room toward what would have explained the rest.
func (e *echo) learn(rest spectrum) {
	var all [bins]float64
	for k := range bins {
		sum := 0.
		for i := range parts {
			sum += e.power[(e.now+i)%parts][k] * e.doubt[i][k]
		}
		e.near[k] = .8*e.near[k] + .2*power(rest[k])
		all[k] = .5*sum + e.near[k] + 1e-7
	}
	for i := range parts {
		far, pow := &e.far[(e.now+i)%parts], &e.power[(e.now+i)%parts]
		path, doubt := &e.path[i], &e.doubt[i]
		var step spectrum
		for k := range bins {
			g := doubt[k] / all[k]
			step[k] = complex(g, 0) * cmplx.Conj(far[k]) * rest[k]
			// By the book it would be .5. But a short sound teaches less than its loudness
			// promises, and with too little doubt left the rest would never be learned.
			doubt[k] = keep*keep*(1-.25*g*pow[k])*doubt[k] + (1-keep*keep)*power(path[k])
		}
		s := toSound(&step) // only the first half belongs to this part of the room
		clear(s[block:])
		step = toSpectrum(&s)
		for k := range bins {
			path[k] += step[k]
		}
	}
}

// soften is step two.
func (e *echo) soften() (out [block]float64) {
	var a, b [wide]float64
	for i := range wide {
		a[i], b[i] = e.rest[i]*window[i], e.sure[i]*window[i]
	}
	rest, sure := toSpectrum(&a), toSpectrum(&b)

	e.blocks++
	all, sum := 0., 0.
	for k := range bins {
		p, y := power(rest[k]), power(sure[k])
		e.loud[k] = .6*e.loud[k] + .4*p
		e.echoes[k] = max(.6*e.echoes[k]+.4*y, .85*e.echoes[k]) // echo in a room fades slowly
		all, sum = all+e.echoes[k], sum+e.loud[k]
		// The quietest moments of the last seconds tell how loud the room is by itself.
		e.next[k] = min(e.next[k], e.loud[k])
		if e.low[k] = min(e.low[k], e.loud[k]); e.blocks%100 == 0 {
			e.low[k], e.next[k] = e.next[k], e.loud[k]
		}
		e.hiss[k] = 1.6 * e.low[k]
	}
	spill := &e.spill[min(levels-1, max(0, int(5+math.Log2(all+1e-9)/2)))] // 6 dB each
	sumR := 0.
	alone := sum < .12*all // only the far end speaks
	var want [bins]float64
	for k := range bins {
		// When only the far end speaks, the rest is all echo. That shows how much is left over.
		over := max(0, e.loud[k]-e.hiss[k])
		follow(&e.left[k], over, e.echoes[k], e.hiss[k], alone)
		follow(&spill[k], over, all, e.hiss[k]*20, alone)
		r := 3 * max((e.left[k]+.002)*e.echoes[k], spill[k]*all)
		sumR += r
		g := 1 - (r+.7*e.hiss[k])/(e.loud[k]+1e-12)
		want[k] = max(g, 0)
	}
	// When nearly everything is echo, the few frequencies that slip through sound like
	// chirping. Then all of it goes.
	calm := min(1, max(0, (sum/(sumR+1e-9)-1)/2))
	e.voice = calm > .9
	for k := range bins {
		g := want[k]
		if k > 0 && k < block { // neighbors move together
			g = .25*want[k-1] + .5*want[k] + .25*want[k+1]
		}
		g *= math.Sqrt(calm)
		if g > e.gain[k] {
			e.gain[k] = .3*e.gain[k] + .7*g
		} else {
			e.gain[k] = .5*e.gain[k] + .5*g
		}
		g = e.gain[k]
		// A little of the hiss stays, always the same, so the line never sounds dead.
		h := .35 * math.Sqrt(e.hiss[k]*(1-g*g))
		rest[k] = rest[k]*complex(g, 0) + cmplx.Rect(h, 2*math.Pi*e.rnd.Float64())
	}
	s := toSound(&rest)
	for i := range block {
		out[i] = s[i]*window[i] + e.tail[i]
		e.tail[i] = s[block+i] * window[block+i]
	}
	return out
}

// follow learns which part of the echo is left over. Voices in the room make it
// look like more, so unless the far end speaks alone it goes up only slowly.
func follow(part *float64, over, echo, hiss float64, alone bool) {
	if echo < 4*hiss+1e-9 {
		return // nothing to learn from
	}
	r := min(most, over/echo)
	switch {
	case alone:
		*part += .08 * (r - *part)
	case r < *part:
		*part += .02 * (r - *part)
	default:
		*part = min(r, *part*1.005)
	}
}
