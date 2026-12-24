package hat

import (
	"math"
	"math/bits"
	"math/cmplx"
)

const (
	block = 128       // samples that are handled at a time: 16 ms
	wide  = 2 * block // samples in a spectrum
	bins  = block + 1 // different frequencies in it, 31.25 Hz apart
)

type spectrum [bins]complex128

var (
	turns [wide / 2]complex128 // the steps around the circle
	swaps [wide]uint8
)

func init() {
	for i := range turns {
		turns[i] = cmplx.Rect(1, -2*math.Pi*float64(i)/wide)
	}
	for i := range swaps {
		swaps[i] = bits.Reverse8(uint8(i))
	}
}

// transform is a plain radix-2 Fourier transform of 256 points, in place.
func transform(x *[wide]complex128) {
	for i, j := range swaps {
		if int(j) > i {
			x[i], x[j] = x[j], x[i]
		}
	}
	for half := 1; half < wide; half *= 2 {
		step := wide / 2 / half
		for at := 0; at < wide; at += 2 * half {
			for k := range half {
				a, b := x[at+k], x[at+k+half]*turns[k*step]
				x[at+k], x[at+k+half] = a+b, a-b
			}
		}
	}
}

// toSpectrum finds the frequencies in real sound.
func toSpectrum(x *[wide]float64) (s spectrum) {
	var c [wide]complex128
	for i, v := range x {
		c[i] = complex(v, 0)
	}
	transform(&c)
	copy(s[:], c[:bins])
	return s
}

// toSound is the way back.
func toSound(s *spectrum) (x [wide]float64) {
	var c [wide]complex128
	c[0], c[block] = complex(real(s[0]), 0), complex(real(s[block]), 0)
	for i := 1; i < block; i++ { // conjugate, so that the same transform goes backwards
		c[i], c[wide-i] = cmplx.Conj(s[i]), s[i]
	}
	transform(&c)
	for i := range x {
		x[i] = real(c[i]) / wide
	}
	return x
}

func power(c complex128) float64 { return real(c)*real(c) + imag(c)*imag(c) }
