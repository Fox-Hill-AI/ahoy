package hat

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
)

// Find says which sound cards a telephone with this configuration uses.
func Find(c Config) (speaker, mic Card, err error) {
	at, err := find(c)
	return at.speaker, at.mic, err
}

// Mirror beeps, listens for a while, and plays what it has heard. It is for trying the sound without a call. Before the
// beep it calls ready. While it listens, level hears how loud it is, from 0 to 1. After that, change may do something to the sound: there are
// media.Rate numbers for every second, from -1 to 1.
func Mirror(ctx context.Context, c Config, long time.Duration, ready func(), level func(float64), change func([]float64) []float64) error {
	h := New(c)
	s, err := h.open()
	if err != nil {
		return err
	}
	defer s.Close()
	ready()
	return mirror(ctx, s, long, level, change)
}

func mirror(ctx context.Context, s card, long time.Duration, level func(float64), change func([]float64) []float64) error {
	pass := func(play []float64, each func(heard []float64)) error {
		for ; len(play) > 0; play = play[min(block, len(play)):] {
			var out [block]float64
			copy(out[:], play)
			heard, _, err := s.Swap(&out)
			if err != nil && !errors.Is(err, errHole) {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if each != nil {
				each(heard[:])
			}
		}
		return nil
	}
	const after = media.Rate / 4 // until the beep has left the sound card, and the room
	beep := make([]float64, media.Rate/5, media.Rate/5+after)
	for i := range beep {
		edge := min(1, float64(min(i, len(beep)-i))/80) // without one it would click
		beep[i] = .3 * edge * math.Sin(2*math.Pi*1000*float64(i)/media.Rate)
	}
	if err := pass(beep[:cap(beep)], nil); err != nil {
		return err
	}
	var all []float64
	if err := pass(make([]float64, int(long.Seconds()*media.Rate)), func(heard []float64) {
		all = append(all, heard...)
		sum := 0.
		for _, v := range heard {
			sum += v * v
		}
		level(math.Sqrt(sum / float64(len(heard))))
	}); err != nil {
		return err
	}
	return pass(append(change(all), make([]float64, after)...), nil)
}
