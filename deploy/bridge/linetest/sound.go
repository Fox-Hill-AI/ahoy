package main

import (
	"math"
	"math/bits"
	"time"

	"github.com/Fox-Hill-AI/ahoy/line"
)

// tone makes a sound of up to two pitches as mu-law, with soft ends so it doesn't click.
func tone(d time.Duration, level float64, pitches ...float64) []byte {
	b := make([]byte, int(d*8000/time.Second))
	for i := range b {
		v := 0.0
		for _, f := range pitches {
			v += level * math.Sin(2*math.Pi*f*float64(i)/8000)
		}
		edge := math.Min(float64(i), float64(len(b)-i)) / 80
		b[i] = mulaw(int(v * math.Min(edge, 1)))
	}
	return b
}

func silence(d time.Duration) []byte {
	b := make([]byte, int(d*8000/time.Second))
	for i := range b {
		b[i] = line.Silence
	}
	return b
}

// dialTone is the North American one, 350 and 440 Hz.
func dialTone(d time.Duration) []byte { return tone(d, 2500, 350, 440) }

func beeps(n int) []byte {
	var b []byte
	for range n {
		b = append(append(b, tone(120*time.Millisecond, 5000, 880)...), silence(130*time.Millisecond)...)
	}
	return b
}

func mulaw(v int) byte {
	sign := 0
	if v < 0 {
		v, sign = -v, 0x80
	}
	v = min(v, 32635) + 132
	e := bits.Len(uint(v)) - 8
	return ^byte(sign | e<<4 | v>>(e+3)&15)
}

func linear(u byte) int {
	u = ^u
	v := (int(u&15)<<3+132)<<(u>>4&7) - 132
	if u&0x80 != 0 {
		return -v
	}
	return v
}
