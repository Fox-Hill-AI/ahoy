package hat

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/voices"
)

// speech strings recorded sentences together, as loud as rms.
func speech(rms float64, names ...string) []float64 {
	var x []float64
	for _, n := range names {
		for _, b := range voices.Line(n) {
			x = append(x, float64(media.Decode(b))/32768)
		}
		x = append(x, make([]float64, 1200)...)
	}
	for i, f := 0, rms/loudness(x); i < len(x); i++ {
		x[i] *= f
	}
	return x
}

func loudness(x []float64) float64 {
	s := 0.
	for _, v := range x {
		s += v * v
	}
	return math.Sqrt(s / float64(len(x)+1))
}

func db(x float64) float64 { return 20 * math.Log10(x+1e-9) }

// room is how sound gets from a speaker to the microphones next to it: straight,
// and then from the walls, quieter and quieter.
func room(seed uint64, fade float64) []float64 {
	r := rand.New(rand.NewPCG(seed, 7))
	h := make([]float64, 2400)
	h[45], h[46], h[47] = .6, .9, -.3 // the sound chip and 15 cm of air
	for i := 60; i < len(h); i++ {
		h[i] = r.NormFloat64() * .12 * math.Exp(-6.9*float64(i-60)/(fade*8000))
	}
	return h
}

// through sends sound into the room. A small speaker bends loud sound a little.
func through(x, h []float64, bend float64) []float64 {
	y := make([]float64, len(x))
	for i, v := range x {
		if bend > 0 {
			v = math.Tanh(bend*v) / bend
		}
		if v == 0 {
			continue
		}
		for j, w := range h {
			if i+j >= len(y) {
				break
			}
			y[i+j] += v * w
		}
	}
	return y
}

func runEcho(e *echo, mic, far []float64) []float64 {
	out := make([]float64, 0, len(mic))
	for i := 0; i+block <= len(mic); i += block {
		var m, f [block]float64
		copy(m[:], mic[i:])
		copy(f[:], far[i:])
		o := e.clean(&m, &f)
		out = append(out, o[:]...)
	}
	return out[block:] // it is one block late
}

var (
	farWords  = []string{"new", "no-server", "hang-up", "school", "leave", "help", "later", "minute", "no-answer", "out"}
	nearWords = []string{"quiet", "bed", "hushed", "lost", "declined", "no-minutes"}
)

func TestEcho(t *testing.T) {
	for _, c := range []struct {
		name       string
		fade, bend float64
		level      float64 // of the echo at the microphones
		atLeast    float64
	}{
		// At a bend of 3 some 1.5% of the sound's power is the speaker's own invention. At 5 it
		// is 5%, a rattle, and only about 15 dB go away. Then the volume must come down.
		{"living room", .35, 1.5, .1, 30},
		{"bathroom", .7, 1.5, .1, 24},
		{"loud little speaker", .35, 3, .2, 24},
		{"quiet speaker", .35, 1, .02, 14},
	} {
		t.Run(c.name, func(t *testing.T) {
			far := speech(.1, append(farWords, farWords...)...)
			y := through(far, room(3, c.fade), c.bend)
			f := c.level / loudness(y)
			r := rand.New(rand.NewPCG(5, 5))
			near := make([]float64, len(y))
			voice := speech(.05, nearWords...)
			at := len(y) * 6 / 10
			copy(near[at:], voice)
			end := min(at+len(voice), len(near))
			mic := make([]float64, len(y))
			for i := range mic {
				mic[i] = y[i]*f + near[i] + r.NormFloat64()*.0006
			}
			out := runEcho(newEcho(), mic, far)
			gone := func(a, b int) float64 { return db(loudness(mic[a:b])) - db(loudness(out[a:b])) }
			first, later := gone(0, 16000), gone(24000, at)
			t.Logf("echo weaker by %.1f dB in the first two seconds, %.1f dB after three", first, later)
			if later < c.atLeast {
				t.Errorf("only %.1f dB of echo is gone, want %.0f", later, c.atLeast)
			}
			// Both speak: how much of what comes out is the voice in the room?
			sim, level := alike(near[at:end], out[at:end])
			simIn, _ := alike(near[at:end], mic[at:end])
			t.Logf("both speak: %.1f dB cleaner than %.1f dB before, voice %.1f dB", sim, simIn, level)
			if sim-simIn < 10 || level < -8 {
				t.Errorf("the voice in the room suffers when both speak: %.1f dB, %.1f dB", sim, level)
			}
		})
	}
}

// alike compares sound with what it should be: how far everything else is below
// it, and how loud it is itself, both in dB.
func alike(want, got []float64) (float64, float64) {
	var ab, aa float64
	for i := range want {
		ab += want[i] * got[i]
		aa += want[i] * want[i]
	}
	k := ab / aa
	rest := make([]float64, len(want))
	for i := range want {
		rest[i] = got[i] - k*want[i]
	}
	return db(math.Abs(k)*loudness(want)) - db(loudness(rest)), db(math.Abs(k))
}

// A short beep now and then teaches little about the room. It must go away all the
// same, however long it takes to come back.
func TestBeeps(t *testing.T) {
	for _, delay := range []int{100, 450, 800, 1200} {
		for _, loud := range []float64{.1, .5} {
			far := make([]float64, 10*8000)
			for i := range far {
				if i%4000 < 160 {
					far[i] = loud * float64(1-i%4000/10%2*2)
				}
			}
			mic := noise(len(far))
			for i := range mic {
				mic[i] *= .00005
				if i >= delay+72 {
					mic[i] += .3*far[i-delay] + .1*far[i-delay-72]
				}
			}
			m := newMouth()
			var out []float64
			for i := 0; i+block <= len(mic); i += block {
				var a, b [block]float64
				copy(a[:], mic[i:])
				copy(b[:], far[i:])
				a = m.echo.clean(&a, &b)
				m.level.set(&a, m.echo.voice)
				out = append(out, a[:]...)
			}
			before, after := db(loudness(mic[24000:])), db(loudness(out[24000:]))
			if before-after < 15 {
				t.Errorf("beeps of %.1f that come back after %d ms: from %.0f to only %.0f dB", loud, delay/8, before, after)
			}
		}
	}
}

func noise(n int) []float64 {
	r := rand.New(rand.NewPCG(5, 5))
	x := make([]float64, n)
	for i := range x {
		x[i] = r.NormFloat64()
	}
	return x
}

// Somebody moves the box in the middle of a sentence.
func TestMoved(t *testing.T) {
	far := speech(.1, append(farWords, farWords...)...)
	a, b := through(far, room(3, .35), 1.5), through(far, room(8, .5), 1.5)
	r, at := noise(len(far)), len(far)/2
	mic := make([]float64, len(far))
	for i := range mic {
		if mic[i] = a[i]; i > at {
			mic[i] = b[i]
		}
		mic[i] += r[i] * .0006
	}
	out := runEcho(newEcho(), mic, far)
	for s := range 8 {
		x, y := at+s*4000, at+s*4000+4000
		gone := db(loudness(mic[x:y])) - db(loudness(out[x:y]))
		t.Logf("%.1f seconds after it moved the echo is weaker by %.1f dB", float64(s)/2, gone)
		if s >= 4 && gone < 24 {
			t.Error("that is too little")
		}
	}
}

// With headphones there is no echo to take away. While both speak, the voice in the
// room must stay whole.
func TestHeadphones(t *testing.T) {
	near := speech(.05, append(nearWords, farWords...)...)
	far := speech(.1, append(farWords, farWords...)...)[:len(near)]
	r := noise(len(near))
	mic := make([]float64, len(near))
	for i := range mic {
		mic[i] = near[i] + r[i]*.0006
	}
	out := runEcho(newEcho(), mic, far)
	sim, level := alike(near[8000:len(out)], out[8000:])
	t.Logf("%.1f dB clean, %.1f dB loud", sim, level)
	if sim < 14 || level < -1.5 {
		t.Errorf("a voice is damaged with headphones: %.1f dB clean, %.1f dB loud", sim, level)
	}
}

// Without echo a voice must come through as it is.
func TestNoEcho(t *testing.T) {
	near := speech(.05, append(nearWords, farWords...)...)
	r := rand.New(rand.NewPCG(5, 5))
	mic := make([]float64, len(near))
	for i := range mic {
		mic[i] = near[i] + r.NormFloat64()*.0006
	}
	out := runEcho(newEcho(), mic, make([]float64, len(mic)))
	sim, level := alike(near[8000:len(out)], out[8000:])
	t.Logf("%.1f dB clean, %.1f dB loud", sim, level)
	if sim < 14 || level < -1.5 {
		t.Errorf("a voice alone is damaged: %.1f dB clean, %.1f dB loud", sim, level)
	}
}

func BenchmarkEcho(b *testing.B) {
	e := newEcho()
	x := speech(.1, farWords...)
	i := 0
	for b.Loop() {
		var m, f [block]float64
		copy(m[:], x[i+500:])
		copy(f[:], x[i:])
		if i += block; i > len(x)/2 {
			i = 0
		}
		e.clean(&m, &f)
	}
}
