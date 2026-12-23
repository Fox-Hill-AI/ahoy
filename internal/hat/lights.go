package hat

import (
	"math"
	"time"
)

// color is red, green and blue, from 0 to 255.
type color [3]byte

var (
	red    = color{160, 0, 0}
	green  = color{0, 140, 0}
	dim    = color{0, 14, 0}
	blue   = color{0, 0, 160}
	white  = color{110, 110, 110}
	orange = color{170, 70, 0}
	pink   = color{160, 0, 90}
	counts = [3]color{white, orange, pink} // 1 to 3, 4 to 6, 7 to 9
)

// look is what the three lights show now:
//
//	one light, dim green     calls work
//	one light, slow blue     starting, or not in a home yet
//	one light, slow orange   no home network
//	all green, blinking      somebody calls
//	white, one, two, three   presses so far, then orange, then pink
//	blue, running            calling, or somebody speaks to you
//	all green                a call: the other side can hear you
//	all pink, one white      the check of the sound: speak now, and hear yourself
//	one light, slow red      something is broken
func (p *phone) look(now time.Time) (is [3]color) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ms := now.UnixMilli()
	pulse := func(c color) color { // two seconds up and down
		f := .5 - .5*math.Cos(math.Pi*float64(ms%2000)/1000)
		for i := range c {
			c[i] = byte(float64(c[i]) * f)
		}
		return c
	}
	switch {
	case p.bell != nil:
		if ms%400 < 200 {
			return [3]color{green, green, green}
		}
	case p.up && now.Sub(p.talked) < time.Second:
		return [3]color{green, green, green}
	case p.up:
		is[ms/200%3] = blue
	case p.check > checkFor:
		is[1] = white
	case p.check > 0:
		return [3]color{pink, pink, pink}
	case p.presses > 0:
		for i := range (p.presses-1)%3 + 1 {
			is[i] = counts[(p.presses-1)/3]
		}
	case p.isDown && !p.ignore:
		is[0] = white
	case p.broken || p.state == Trouble:
		is[1] = pulse(red)
	case p.state == Alone:
		is[1] = pulse(orange)
	case p.state == Ready:
		is[1] = dim
	default:
		is[1] = pulse(blue)
	}
	return is
}

// apa102 is what the lights understand: a start, four bytes for each light, and
// enough clock beats at the end.
func apa102(is [3]color) []byte {
	b := make([]byte, 4, 20)
	for _, c := range is {
		b = append(b, 0xE0|6, c[2], c[1], c[0]) // 6 of 31: they are very bright
	}
	return append(b, 0xFF, 0xFF, 0xFF, 0xFF)
}
