// Package simline is a pretend old telephone. It keeps real time, so a bridge
// can be tried and tested without any hardware: a hand lifts it, dials and
// hangs up, an ear remembers what it heard, and a mouth can talk.
package simline

import (
	"context"
	"sync"
	"time"

	"github.com/Fox-Hill-AI/ahoy/line"
)

const (
	step    = 20 * time.Millisecond
	talkMax = 6 * line.FrameBytes           // about 120 ms of a live call may wait
	earMax  = 120 * 8000                    // two minutes of what was heard
	digitIn = 70 * time.Millisecond         // between two dialed digits
	bellOn  = 60 * time.Millisecond         // from Ring to the bell really ringing
	_       = uint(line.FrameBytes/160 - 1) // a frame is 20 ms
)

// Phone is one pretend telephone. It implements line.Line.
type Phone struct {
	id     string
	events chan line.Event
	audio  chan []byte
	done   chan struct{}

	mu     sync.Mutex
	up     bool
	bell   *line.Caller
	broken string // why the bell can't ring, for tests
	play   []byte
	talk   []byte
	ear    []byte
	mouth  []byte // said over and over
	at     int
	closed bool
}

// New makes a telephone with the handset down.
func New(id string) *Phone {
	p := &Phone{id: id, events: make(chan line.Event, 256), audio: make(chan []byte, 10), done: make(chan struct{})}
	go p.run()
	return p
}

/* ---------- what a person does ---------- */

// Lift takes the handset up.
func (p *Phone) Lift() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.up {
		return
	}
	p.up = true
	k := line.Lift
	if p.bell != nil {
		k, p.bell = line.Answer, nil
	}
	p.tell(line.Event{Kind: k})
}

// Hang puts the handset down.
func (p *Phone) Hang() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.up {
		return
	}
	p.up, p.play, p.talk = false, nil, nil
	p.tell(line.Event{Kind: line.Hang})
}

// Dial presses the keys, one after the other. The handset must be up.
func (p *Phone) Dial(digits string) {
	for _, d := range []byte(digits) {
		p.mu.Lock()
		if p.up {
			p.tell(line.Event{Kind: line.Digit, Digit: d})
		}
		p.mu.Unlock()
		time.Sleep(digitIn)
	}
}

// Say makes the person talk: this mu-law sound, over and over. nil is silence.
func (p *Phone) Say(mulaw []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mouth, p.at = mulaw, 0
}

// Heard is the newest sound at the ear, at most this much of it.
func (p *Phone) Heard(d time.Duration) []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := min(len(p.ear), int(d/step)*line.FrameBytes)
	return append([]byte(nil), p.ear[len(p.ear)-n:]...)
}

// Forget empties the memory of the ear.
func (p *Phone) Forget() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ear = nil
}

// Bell says who is ringing now, if anybody.
func (p *Phone) Bell() (line.Caller, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.bell == nil {
		return line.Caller{}, false
	}
	return *p.bell, true
}

// Unplug takes the telephone away, and Plug brings it back.
func (p *Phone) Unplug() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.up, p.bell, p.play, p.talk = false, nil, nil, nil
	p.tell(line.Event{Kind: line.Lost, Why: "unplugged"})
}

// Away is a moment on bad WiFi. Plug ends it, too.
func (p *Phone) Away() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tell(line.Event{Kind: line.Away})
}

// Plug brings an unplugged telephone back.
func (p *Phone) Plug() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tell(line.Event{Kind: line.Ready})
}

// BreakBell makes the bell fail with this reason. "" repairs it.
func (p *Phone) BreakBell(why string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.broken = why
}

/* ---------- line.Line ---------- */

// ID is the name it was made with.
func (p *Phone) ID() string { return p.id }

// Events delivers what the hand does.
func (p *Phone) Events() <-chan line.Event { return p.events }

// Audio delivers what the mouth says.
func (p *Phone) Audio() <-chan []byte { return p.audio }

func (p *Phone) tell(e line.Event) { // hold mu
	if p.closed {
		return
	}
	select {
	case p.events <- e:
	default: // nobody has listened for 256 events
	}
}

// Ring starts the bell.
func (p *Phone) Ring(c line.Caller) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.broken != "" || p.up {
		why := p.broken
		if why == "" {
			why = "the handset is up"
		}
		p.tell(line.Event{Kind: line.RingFailed, Why: why})
		return
	}
	p.bell = &c
	time.AfterFunc(bellOn, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.bell == &c {
			p.tell(line.Event{Kind: line.Ringing})
		}
	})
}

// StopRing stops the bell.
func (p *Phone) StopRing() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.bell = nil
}

// Play queues a sound for the ear.
func (p *Phone) Play(mulaw []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.up {
		p.play = append(p.play, mulaw...)
	}
}

// Queued is how much of it is still to come.
func (p *Phone) Queued() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return time.Duration(len(p.play)) * time.Second / 8000
}

// Flush forgets what was queued.
func (p *Phone) Flush() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.play = nil
}

// Talk takes a frame of a live call.
func (p *Phone) Talk(frame []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.up {
		return
	}
	p.talk = append(p.talk, frame...)
	if n := len(p.talk) - talkMax; n > 0 {
		p.talk = p.talk[n:]
	}
}

// Close lets go of the telephone.
func (p *Phone) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.closed = true
		close(p.done)
		close(p.events)
	}
	return nil
}

// run moves sound along, 20 ms at a time.
func (p *Phone) run() {
	t := time.NewTicker(step)
	defer t.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-t.C:
		}
		p.mu.Lock()
		if !p.up {
			p.mu.Unlock()
			continue
		}
		f := make([]byte, line.FrameBytes)
		n := copy(f, p.play)
		p.play = p.play[n:]
		if n == 0 {
			n = copy(f, p.talk)
			p.talk = p.talk[n:]
		}
		for i := n; i < len(f); i++ {
			f[i] = line.Silence
		}
		if p.ear = append(p.ear, f...); len(p.ear) > earMax {
			p.ear = append([]byte(nil), p.ear[len(p.ear)-earMax/2:]...)
		}
		m := make([]byte, line.FrameBytes)
		for i := range m {
			m[i] = line.Silence
			if len(p.mouth) > 0 {
				m[i] = p.mouth[p.at%len(p.mouth)]
				p.at++
			}
		}
		p.mu.Unlock()
		for sent := false; !sent; {
			select {
			case p.audio <- m:
				sent = true
			default: // the reader is slow: the oldest frame goes
				select {
				case <-p.audio:
				default:
				}
			}
		}
	}
}

// Phones is a line.Provider that finds these telephones.
type Phones []*Phone

// Run reports every telephone and waits.
func (l Phones) Run(ctx context.Context, found func(line.Line)) error {
	for _, p := range l {
		found(p)
	}
	<-ctx.Done()
	return ctx.Err()
}
