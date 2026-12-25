package hat

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
)

func TestMirror(t *testing.T) {
	d := &desktop{next: time.Now(), voice: make([]float64, media.Rate)}
	for i := range d.voice {
		d.voice[i] = .1 * math.Sin(2*math.Pi*440*float64(i)/media.Rate)
	}
	var levels []float64
	heard := 0
	err := mirror(t.Context(), d, time.Second, func(l float64) { levels = append(levels, l) }, func(x []float64) []float64 {
		heard = len(x)
		return slices.Repeat([]float64{.25}, media.Rate/2)
	})
	if err != nil {
		t.Fatal(err)
	}
	if heard < media.Rate-block || heard > media.Rate+block {
		t.Errorf("it heard %d numbers in a second", heard)
	}
	if l := levels[len(levels)/2]; math.Abs(l-.1/math.Sqrt2) > .01 {
		t.Errorf("the voice was %.3f loud", l)
	}
	// The beep comes first, then silence while it listens, and then what change made of it.
	if l := loudness(d.heard[400:1200]); l < .15 {
		t.Errorf("the beep was %.3f loud", l)
	}
	if l := loudness(d.heard[4000:10000]); l != 0 {
		t.Errorf("it made a sound of %.3f while it listened", l)
	}
	if n := len(slices.DeleteFunc(slices.Clone(d.heard), func(v float64) bool { return v != .25 })); n != media.Rate/2 {
		t.Errorf("it played %d numbers of what it should", n)
	}
}
