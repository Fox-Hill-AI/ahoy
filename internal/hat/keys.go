package hat

import (
	"errors"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line"
)

// A keypad sends 0 to 9, * and #, like a telephone. Many have more keys than that, and two of those are the handset.
const (
	pickUp  = 'P' // answer, or call the number at once
	putDown = 'D'
)

var errKeyboard = errors.New("somebody typed a letter, so this is the keyboard of the computer")

const (
	keyFor   = 120              // milliseconds of its two notes. Telephone menus want at least 40
	keyApart = 60               // before those of the next key
	keysMost = 20               // that wait to be heard
	dialFor  = 20 * time.Second // of dial tone without a number. Nobody puts a handset down here
)

// The two notes of every key. The other side of a call hears them too, because that is how one gets through a menu.
var notes = map[byte][]byte{}

func init() {
	low, high := [4]float64{697, 770, 852, 941}, [3]float64{1209, 1336, 1477}
	for i, k := range []byte("123456789*0#") {
		notes[k] = append(media.Tone(keyFor, .12, low[i/3], high[i%3]), media.Hush(keyApart)...)
	}
}

// key is a key of a keypad, going down.
func (p *phone) key(k byte, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case p.broken || p.closed:
	case p.bell != nil:
		if k != putDown { // whoever hurries to a ringing telephone presses anything
			p.lift(line.Answer, "", now)
		}
	case p.up && k == putDown:
		p.hang(now)
	case p.up && k == pickUp:
		p.tell(line.Event{Kind: line.Digit, Digit: '#'}) // without its notes: it is not for the other side
	case p.up:
		if l := p.late; l != 0 && !(k == l && again(k, now.Sub(p.lateAt))) {
			p.dial(l)
		}
		p.dial(k)
	case p.check > 0:
		p.check = 0
	case k == putDown:
	case k == pickUp || k == '#':
		p.lift(line.Lift, "", now)
		p.waits = p.state == Ready
	case k >= '1' && k <= '9' && now.Sub(p.missed) < calmFor:
		// Too late to answer, most likely. So it calls nobody and gives a dial tone. But if more keys follow,
		// somebody dials, and it may be 911. Zero is never late: it calls for help.
		p.lift(line.Lift, "", now)
		p.waits = p.state == Ready
		p.late, p.lateAt = k, now
	default:
		p.lift(line.Lift, "", now)
		p.dial(k)
	}
}

// again is whether somebody tries the same key once more, and doesn't dial a number that begins with it twice.
func again(k byte, after time.Duration) bool {
	if k == '1' || k == '9' {
		return after > 3*time.Second // never lose a digit of 112 or 999
	}
	return after > 700*time.Millisecond
}

// dial passes one key on, and lets it be heard.
func (p *phone) dial(k byte) { // hold mu
	if k != '#' {
		p.waits, p.late = false, 0
	}
	p.tell(line.Event{Kind: line.Digit, Digit: k})
	if n := notes[k]; len(p.beeps) < keysMost*len(n) {
		p.beeps = append(p.beeps, n...)
		p.sends = append(p.sends, n...)
	}
}

// keyed puts the notes of the keys in the place of what the microphones heard.
func (p *phone) keyed(f []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sends = p.sends[copy(f, p.sends):]
}
