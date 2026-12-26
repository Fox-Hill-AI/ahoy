package hat

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line"
)

// A keypad sends 0 to 9, * and #, like a telephone. Many have more keys than that, and two of those are the handset.
const (
	pickUp  = 'P' // answer, or call the number at once
	putDown = 'D'
)

// Nobody loses the first digit of these, wherever the family lives. The server says if another number brings help there.
var help = []string{"911", "112", "999"}

var errKeyboard = errors.New("somebody typed a letter, so this is the keyboard of the computer")

const (
	keyFor   = 120                    // milliseconds of its two notes. Telephone menus want at least 40
	keyApart = 60                     // before those of the next key
	keysMost = 20                     // that wait to be heard
	dialFor  = 20 * time.Second       // of dial tone without a number. Nobody puts a handset down here
	soon     = 700 * time.Millisecond // between two keys of one number, when somebody knows it by heart
	startFor = 5 * time.Second        // a key that was meant to answer may still be the first of a number
	plugFor  = time.Second            // a loose plug comes and goes, and not all of that is news
)

// The two notes of every key. The other side of a call hears them too, because that is how one gets through a menu.
var notes = map[byte][]byte{}

func init() {
	low, high := [4]float64{697, 770, 852, 941}, [3]float64{1209, 1336, 1477}
	for i, k := range []byte("123456789*0#") {
		notes[k] = append(media.Tone(keyFor, .12, low[i/3], high[i%3]), media.Hush(keyApart)...)
	}
}

// plug says whether there is a keypad now.
func (p *phone) plug(in bool, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if in != p.keys {
		p.keys, p.plugged, p.news = in, now, true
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
			p.first, p.firstAt, p.answered = k, now, true
		}
	case p.up && k == putDown:
		p.hang(now)
	case p.up:
		first, twice, after := p.first, p.twice, now.Sub(p.firstAt)
		p.first, p.twice = 0, false
		switch {
		case k == pickUp:
			p.tell(line.Event{Kind: line.Digit, Digit: '#'}) // without its notes: it is not for the other side
			return
		case first == 0 || after > startFor:
		case twice && !p.helps(first, first, k): // it was another try, 9 9 1 1 for example
		case !p.answered && isDigit(k) && after < soon:
			p.dial(first)
		case first != k && p.helps(first, k) || twice: // 911, 112 or 999. Nobody may lose the first digit of those
			p.helpAt = now
			if p.answered {
				p.tell(line.Event{Kind: line.Digit, Digit: first}) // without its notes too: this may be a call
			} else {
				p.dial(first)
			}
		case first == k && p.helps(first, k) && after < 3*time.Second: // the next key says if this is 112 or 999
			p.first, p.firstAt, p.twice = k, now, true
			if strings.HasPrefix(p.number, string([]byte{k, k})) {
				p.helpAt = now
			}
		}
		p.dial(k)
	case p.check > 0:
		p.check = 0
	case k == putDown:
	case k == pickUp || k == '#':
		p.lift(line.Lift, "", now)
		p.waits = true
	case k >= '1' && k <= '9' && now.Sub(p.missed) < calmFor:
		// Too late to answer, most likely. So it calls nobody and gives a dial tone.
		// Zero is never late: it calls for help.
		p.lift(line.Lift, "", now)
		p.first, p.firstAt, p.answered, p.waits = k, now, false, true
	default:
		p.lift(line.Lift, "", now)
		p.dial(k)
	}
}

// helps says whether an emergency number begins with these keys.
func (p *phone) helps(keys ...byte) bool { // hold mu
	begins := func(number string) bool { return strings.HasPrefix(number, string(keys)) }
	return slices.ContainsFunc(help, begins) || begins(p.number)
}

// Emergency is told the number that brings help where the family lives.
func (p *phone) Emergency(number string) { p.mu.Lock(); p.number = number; p.mu.Unlock() }

func isDigit(k byte) bool { return k >= '0' && k <= '9' }

// dial passes one key on, and lets it be heard.
func (p *phone) dial(k byte) { // hold mu
	if k != '#' {
		p.waits = false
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
