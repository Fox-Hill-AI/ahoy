package twine

import (
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line"
)

// Nobody hangs up a phone that talks into the room. After a call it would play a dial tone to an empty kitchen, with its
// microphone open. So the sounds that ask for a hand hang it up here. The Raspberry Pi with a sound board does the same,
// see internal/hat.

var (
	dialIn   = 20 * time.Second        // of dial tone, for somebody who has just picked it up
	settled  = 1500 * time.Millisecond // after it went up, before a dial tone means that a call is over
	silentIn = 90 * time.Second        // without any sound
)

// hands is what a phone without a handset knows about the people around it.
type hands struct {
	waits bool      // somebody is about to dial
	since time.Time // it went up
	alive time.Time // the last time that something was to be heard
	toned time.Time // the dial tone began, or zero
	over  bool      // it hangs up when everything before the dial tone was heard
}

// play looks at what is to be played after so many bytes, and gives what is played instead.
func (h *hands) play(b []byte, after int, now time.Time) []byte {
	toDial, toHangUp := asks(b)
	switch {
	case toDial && h.waits:
		if h.toned.IsZero() {
			h.toned = now
		}
	case toDial || toHangUp:
		h.over = true
		return nil
	case media.Decode(loudest(b)) != 0:
		h.toned = time.Time{} // a message, for example. The dial tone comes back after it
		h.alive = now.Add(time.Duration(after+len(b)) * time.Second / 8000)
	}
	return b
}

// left says whether everybody has left. queued is how much there is still to play.
func (h *hands) left(queued int, now time.Time) bool {
	return h.over && queued == 0 && now.Sub(h.since) >= settled ||
		h.waits && !h.toned.IsZero() && now.Sub(h.toned) > dialIn ||
		now.Sub(h.alive) > silentIn
}

// asks recognizes the two sounds of an ordinary telephone that ask for something: the dial tone, and the fast beeping of a
// telephone that was left off the hook.
func asks(b []byte) (toDial, toHangUp bool) {
	x := b[:min(len(b), 2400)]
	if len(x) < 1600 {
		return false, false
	}
	has := func(hz ...float64) bool { return media.Share(x, hz[0]) > .3 && media.Share(x, hz[1]) > .3 }
	return has(350, 440), has(480, 620)
}

// loudest gives the byte with the most sound in it.
func loudest(b []byte) byte {
	most := byte(line.Silence)
	for _, x := range b {
		if x|0x80 < most|0x80 { // the lower, the louder
			most = x
		}
	}
	return most
}

/* ---------- the notes of the keys ---------- */

const (
	noteFor   = 120 // milliseconds. Telephone menus want at least 40
	noteApart = 60
	notesMost = 20 // keys that wait to be heard
)

// notes are the two notes of every key. The other side of a call hears them, because that is how one gets through a menu.
var notes = map[string][]byte{}

func init() {
	low, high := [4]float64{697, 770, 852, 941}, [3]float64{1209, 1336, 1477}
	for i, k := range []byte("123456789*0#") {
		notes[string(k)] = append(media.Tone(noteFor, .12, low[i/3], high[i%3]), media.Hush(noteApart)...)
	}
}
