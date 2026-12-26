package hat

import (
	"slices"
	"strings"
)

// control is one thing that can be set on a sound card, as the kernel tells it.
type control struct {
	name     string
	index    uint32
	yes      bool // it is on or off, and not a number
	min, max int
	// What a number means in decibels, if the sound card says so.
	db     bool
	lo, hi float64 // at min and max
}

// at gives the number for a loudness, as close as the control can.
func (c control) at(db float64) int {
	if !c.db || c.hi <= c.lo {
		return c.max
	}
	part := max(0, min(1, (db-c.lo)/(c.hi-c.lo)))
	return c.min + int(part*float64(c.max-c.min)+.5)
}

// share gives the number at a part of the way from the lowest to the highest.
func (c control) share(part float64) int {
	return c.min + int(max(0, min(1, part))*float64(c.max-c.min)+.5)
}

// The controls that come before every way out, the best first. The one without a name is a chip's own.
var fronts = []string{"Master", "PCM", "", "Digital", "DAC", "DAC1"}

// Names that lead from a microphone or a socket straight to the speaker.
var inwards = []string{"Mic", "Line In", "Aux", "CD", "Sidetone", "Capture", "ADC", "Direct Monitor", "Input Monitor", "Bypass"}

// Switches that aren't about letting sound through. Power for the microphones of a studio, for one, is not ours to turn on.
var others = []string{"Beep", "Loopback", "Phantom", "Pad", "Air"}

// tune says what to set on a sound card that we know nothing about. Its maker has chosen the names, but the kernel
// asks for "Capture" in those of a microphone, and for "Playback" in those of a speaker.
//
//	The volume hangs on the control that comes before every way out, and those let through what comes. Without one, it
//	hangs on all of them: nobody should get full loudness in the headphones because there is a speaker, too.
//	The microphone stands where the settings say, and the voice is evened out later anyway.
//	Nobody hears their own microphone in the speaker: with a speaker on the table it would howl.
//	The card doesn't change the loudness of the microphone by itself, which would confuse the echo filter.
func tune(all []control, s settings) map[int]int {
	set := map[int]int{}
	inward := func(way string) bool {
		return way == "Line" || slices.ContainsFunc(inwards, func(in string) bool { return strings.Contains(way, in) })
	}
	about := func(c control, what string) (way string, ok bool) {
		way, ok = strings.CutSuffix(c.name, what)
		words := strings.Fields(way)
		return strings.TrimSpace(way), ok && !slices.ContainsFunc(others, func(o string) bool { return slices.Contains(words, o) })
	}
	loud := func(c control) int {
		if c.db {
			return c.at(min(0, c.hi) + float64(s.speaker()))
		}
		return c.share(float64(s.Volume) / 10)
	}
	front, best := -1, len(fronts)
	var ways []int
	for i, c := range all {
		if way, ok := about(c, "Playback Volume"); ok && !c.yes && !inward(way) {
			ways = append(ways, i)
			if rank := slices.Index(fronts, way); rank >= 0 && rank < best {
				front, best = i, rank
			}
		}
		if way, ok := about(c, "Playback Switch"); ok && c.yes {
			set[i] = 1
			if inward(way) || strings.Contains(way, "Mute") || strings.Contains(way, "Dim") {
				set[i] = 0
			}
		}
		if _, ok := about(c, "Capture Switch"); ok && c.yes {
			set[i] = 1
		}
		if c.yes && (strings.Contains(c.name, "Auto Gain") || strings.HasPrefix(c.name, "AGC")) {
			set[i] = 0
		}
		if !c.yes && strings.HasSuffix(c.name, "Capture Volume") {
			set[i] = c.share(float64(s.Microphone) / 10)
			if c.db { // many can be turned down until nothing is left. Only the last 30 dB are of use
				low := max(c.lo, c.hi-30)
				set[i] = c.at(low + (c.hi-low)*float64(s.Microphone)/10)
			}
		}
	}
	for _, i := range ways {
		if set[i] = loud(all[i]); front >= 0 && i != front {
			set[i] = all[i].at(0)
		}
	}
	return set
}
