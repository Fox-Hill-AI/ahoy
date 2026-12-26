// Package hat makes a telephone out of a Raspberry Pi with a small board on top:
// the ReSpeaker 2-Mics Pi HAT, version 2.0. It has two microphones, a socket for
// headphones or a speaker, one button and three lights. The button is the hook
// and the dial, the lights are the bell.
//
//	it rings            press to answer
//	during a call       press to hang up
//	otherwise           press once to call the first person in the crew, twice for the second, up to nine
//	                    hold it to hear messages
//	not in a home yet   press to hear what to do next
//	                    hold it, speak after the beep, and hear yourself
//
// With a keypad next to it, it dials like any telephone. Any keypad will do that is a keyboard
// to the kernel, such as a number pad with a USB plug, see keys.go.
//
// Any other Linux computer can be the telephone as well, with whatever sound card it has: a headset, a speakerphone,
// or a speaker and a microphone. Then the keypad does everything, and there are no lights.
//
// The microphones are on only while it rings, while it is up and for that check. What
// they hear leaves this package only while it is up, so never during the ringing or the
// check, and package bridge passes it on only during a call. It never answers by itself.
//
// It talks to the kernel directly, so it needs no sound library.
package hat

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line"
)

// Config of the board.
type Config struct {
	Settings string // a file with the volume, see hat.txt; may be missing
	Sound    string // the name of the sound card in /proc/asound; empty finds the board's own
	Mic      string // the name of another one for the microphone, when it isn't the same
	Any      bool   // this is some other computer: any sound card will do, and there is neither button nor lights
	Volume   int    // from 1 to 10, 0 for what the settings say
	Button   int    // the pin of a button on any Raspberry Pi, 0 for none. The board has its own
	Log      *slog.Logger
}

// Hat is the board. It implements line.Provider with a single telephone.
type Hat struct {
	cfg    Config
	open   func() (card, error)
	button func(ctx context.Context, press func(down bool)) error
	keypad func(ctx context.Context, here func(n int), press func(key byte)) error
	lights func([3]color) error
	lookIn time.Duration // between two looks for a board that isn't there

	one   sync.Mutex // Run or Alone: whoever uses the board now
	mu    sync.Mutex
	state State
	why   string
	pads  int // keypads that are plugged in
}

// State is what the lights say while nothing else is going on.
type State int

// The states.
const (
	Starting State = iota // starting, looking for the server, or not in a home yet
	Ready                 // calls work
	Trouble               // a grown-up should have a look
	Alone                 // this computer isn't on the home network
)

// card is an open sound card that plays and listens at the same time. It keeps
// the pace: every Swap takes as long as a block of sound.
type card interface {
	// Swap hands over the next block to play. It gives back what the microphones
	// heard, and what the speaker was playing at that moment. After errHole it goes on.
	Swap(play *[block]float64) (heard, played [block]float64, err error)
	Close() error
}

var errHole = errors.New("a hole in the sound")

// New prepares the board.
func New(cfg Config) *Hat {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	h := &Hat{cfg: cfg, keypad: watchKeypads(cfg.Log), lookIn: 5 * time.Second}
	if !cfg.Any {
		h.lights = openLights(cfg.Log)
		if cfg.Button == 0 {
			h.cfg.Button = boardButton
		}
	}
	if pin := h.cfg.Button; pin > 0 {
		h.button = func(ctx context.Context, press func(bool)) error { return watchButton(ctx, pin, press) }
	}
	h.open = func() (card, error) {
		s, err := readSettings(cfg.Settings)
		if err != nil {
			cfg.Log.Warn("left out a line of the settings", "error", err)
		}
		if cfg.Volume > 0 {
			s.Volume = min(10, cfg.Volume)
		}
		return openCard(cfg, s)
	}
	return h
}

// Show changes what the lights say while nothing else is going on.
func (h *Hat) Show(s State) {
	h.mu.Lock()
	h.state = s
	h.mu.Unlock()
}

// Why says what is wrong with the sound of the board, and nothing when it works.
func (h *Hat) Why() string { h.mu.Lock(); defer h.mu.Unlock(); return h.why }

// Button says whether there is one.
func (h *Hat) Button() bool { return h.button != nil }

// Board says whether this is the board, and not another computer with a sound card.
func (h *Hat) Board() bool { return !h.cfg.Any }

// Keypad says whether there is one now.
func (h *Hat) Keypad() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.pads > 0 }

func (h *Hat) explain(why string) { h.mu.Lock(); h.why = why; h.mu.Unlock() }

func (h *Hat) what() string {
	if h.cfg.Any {
		return "computer"
	}
	return "board"
}

const beat = 20 * time.Millisecond

// Alone only shows with the lights that there is no network, until ctx ends. Without
// one there is nobody to run the telephone for.
func (h *Hat) Alone(ctx context.Context) error {
	h.one.Lock()
	defer h.one.Unlock()
	h.shine(ctx, newPhone(h.open, h.cfg.Log), func() State { return Alone })
	return ctx.Err()
}

func (h *Hat) now() State { h.mu.Lock(); defer h.mu.Unlock(); return h.state }

// Run waits until the sound works and then offers the telephone, until ctx ends.
func (h *Hat) Run(ctx context.Context, found func(line.Line)) error {
	h.one.Lock()
	defer h.one.Unlock()
	p := newPhone(h.open, h.cfg.Log)
	p.broken = true // as long as nobody has looked. So nothing is told about a telephone that isn't offered yet.
	ctx, stop := context.WithCancel(ctx)
	var all sync.WaitGroup
	defer func() { // whoever runs it again finds the sound card, the button and the lights free
		stop()
		_ = p.Close()
		p.using.Lock()
		defer p.using.Unlock()
		all.Wait()
	}()
	all.Go(func() { h.shine(ctx, p, h.now) })
	if h.button != nil {
		all.Go(func() { h.press(ctx, p) })
	}
	all.Go(func() { h.keypads(ctx, p) })
	offered, said := false, ""
	for {
		if !offered || p.lost() {
			// A short look at the sound card, so trouble shows before the first call.
			c, err := h.open()
			switch {
			case err == nil:
				_ = c.Close()
				said = ""
				h.explain("")
				p.repaired(offered)
				if !offered {
					offered = true
					h.cfg.Log.Info("the sound works, this " + h.what() + " is a telephone now")
					found(p)
				}
			case err.Error() != said:
				said = err.Error()
				h.explain(said)
				p.breaks(err)
				h.cfg.Log.Error("the sound doesn't work, trying again every few seconds", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-p.done:
			return nil
		case <-time.After(h.lookIn):
		}
	}
}

func (h *Hat) press(ctx context.Context, p *phone) {
	said := ""
	for ctx.Err() == nil {
		err := h.button(ctx, func(down bool) { p.press(down, time.Now()) })
		if ctx.Err() != nil {
			return
		}
		if err != nil && err.Error() != said {
			said = err.Error()
			h.cfg.Log.Error("the button doesn't work, trying again every few seconds", "error", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(h.lookIn):
		}
	}
}

// keypads listens to the keys, wherever they are.
func (h *Hat) keypads(ctx context.Context, p *phone) {
	for ctx.Err() == nil {
		err := h.keypad(ctx, func(n int) {
			h.mu.Lock()
			h.pads = n
			h.mu.Unlock()
			p.plug(n > 0, time.Now())
		}, func(k byte) { p.key(k, time.Now()) })
		if ctx.Err() == nil {
			h.cfg.Log.Error("the keypad doesn't work, trying again every few seconds", "error", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(h.lookIn):
		}
	}
}

func (h *Hat) shine(ctx context.Context, p *phone, state func() State) {
	t := time.NewTicker(beat)
	defer t.Stop()
	last := [3]color{{1}} // unlike anything it can show
	for n := 0; ; n++ {
		select {
		case <-ctx.Done():
			if h.lights != nil {
				_ = h.lights([3]color{})
			}
			return
		case now := <-t.C:
			p.tick(state(), now)
			if h.lights == nil {
				continue
			}
			if is := p.look(now); is != last || n%250 == 0 {
				last = is
				_ = h.lights(is) // a board without lights works just as well
			}
		}
	}
}

/* ---------- the telephone ---------- */

const (
	pressWait = 800 * time.Millisecond  // after the last press before it calls
	holdFor   = 1200 * time.Millisecond // is not a press any more
	calmFor   = 1500 * time.Millisecond // after ringing: a press that came too late to answer calls nobody
	settle    = 1500 * time.Millisecond // after going up, before a dial tone means that it is over
	checkFor  = 4 * media.Rate          // of sound to hear oneself
	silentFor = 90 * time.Second        // without any sound before it hangs up by itself

	talkStart = 3 * line.FrameBytes // of a call that waits before it plays: 60 ms, so a late packet makes no hole
	talkMost  = 7 * line.FrameBytes // more than this is dropped
)

// phone implements line.Line.
type phone struct {
	open   func() (card, error)
	log    *slog.Logger
	events chan line.Event
	audio  chan []byte
	done   chan struct{}
	using  sync.Mutex // the sound card

	mu       sync.Mutex
	closed   bool
	broken   bool
	sounding bool   // the sound card is on, or about to be
	number   string // that brings help where the family lives, when it isn't 911

	keys     bool      // there is a keypad
	news     bool      // and whoever reads the events hasn't heard about it
	plugged  time.Time // the last one came or went
	missed   time.Time // it stopped ringing, and nobody had answered
	first    byte      // the key that lifted, if it was meant to answer. It may begin a number after all
	firstAt  time.Time
	twice    bool      // it was pressed again, and that was passed on once
	helpAt   time.Time // the last key that may be in the middle of an emergency number
	answered bool      // and it did answer
	waits    bool      // the dial tone is for somebody who hasn't dialed yet
	toned    time.Time // it began
	beeps    []byte    // the notes of the keys, for whoever presses them
	sends    []byte    // and for the other side

	state   State
	check   int    // the samples of a check of the sound that are over, 0 for none
	said    []byte // during it
	up      bool
	since   time.Time // it went up
	bell    *line.Caller
	rang    bool // Ringing was told
	bellAt  int  // samples of the ring that were played
	stopped time.Time

	isDown  bool // the button
	ignore  bool // until it is let go
	at      time.Time
	presses int

	play    []byte
	over    int // where in play the dial tone begins, or -1
	talk    []byte
	flowing bool
	talked  time.Time // last frame of a live call
	alive   time.Time // last sound of any kind
}

func newPhone(open func() (card, error), log *slog.Logger) *phone {
	return &phone{open: open, log: log, over: -1,
		events: make(chan line.Event, 256), audio: make(chan []byte, 10), done: make(chan struct{})}
}

func (p *phone) tell(e line.Event) { // hold mu
	if p.closed {
		return
	}
	select {
	case p.events <- e:
	default: // nobody has listened for 256 events
	}
}

// press is the button going down or up.
func (p *phone) press(down bool, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if down == p.isDown {
		return
	}
	p.isDown = down
	switch {
	case !down && p.ignore:
		p.ignore = false
	case !down:
		p.presses = min(9, p.presses+1)
		p.at = now
	case p.broken:
		p.ignore = true
	case p.bell != nil:
		p.ignore = true
		p.lift(line.Answer, "", now)
	case p.up:
		p.ignore = true
		p.hang(now)
	case p.check > 0:
		p.ignore = true
		p.check = 0
	case now.Sub(p.stopped) < calmFor:
		p.ignore = true
	default:
		p.at = now
	}
}

// tick lets time pass. s is how things are now.
func (p *phone) tick(s State, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state = s
	if p.news && now.Sub(p.plugged) > plugFor { // also when it is as before: somebody may have asked in between
		p.news = false
		p.tell(line.Event{Kind: line.Keys})
	}
	switch {
	case p.up:
		if now.Sub(p.alive) > silentFor || p.waits && !p.toned.IsZero() && now.Sub(p.toned) > dialFor {
			p.log.Info("nothing has happened for a while, hanging up")
			p.hang(now)
		}
	case p.isDown && !p.ignore && now.Sub(p.at) >= holdFor && p.state == Starting:
		p.ignore = true
		p.check, p.said, p.presses = 1, nil, 0
		p.sound()
	case p.isDown && !p.ignore && now.Sub(p.at) >= holdFor:
		p.ignore = true
		p.lift(line.Lift, "*", now)
	case !p.isDown && p.presses > 0 && now.Sub(p.at) >= pressWait:
		p.lift(line.Lift, string(rune('0'+p.presses))+"#", now)
	}
}

// lift takes the handset up that isn't there, and dials.
func (p *phone) lift(k line.Kind, digits string, now time.Time) { // hold mu
	p.bell, p.presses, p.check = nil, 0, 0
	p.up, p.since, p.alive = true, now, now
	p.ignore = p.isDown // a press that began before a key did this doesn't call somebody afterwards
	p.talked = time.Time{}
	p.clear()
	p.tell(line.Event{Kind: k})
	for _, d := range []byte(digits) {
		p.tell(line.Event{Kind: line.Digit, Digit: d})
	}
	p.sound()
}

func (p *phone) hang(now time.Time) { // hold mu
	p.up, p.stopped = false, now
	p.clear()
	p.tell(line.Event{Kind: line.Hang})
}

func (p *phone) clear() { // hold mu
	p.play, p.over, p.talk, p.flowing = nil, -1, nil, false
	p.waits, p.toned, p.first, p.twice, p.beeps, p.sends = false, time.Time{}, 0, false, nil, nil
	p.helpAt = time.Time{}
}

// breaks says that the sound doesn't work. The next look at it may repair that.
func (p *phone) breaks(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.broken {
		return
	}
	if p.bell != nil {
		p.tell(line.Event{Kind: line.RingFailed, Why: err.Error()})
	}
	p.broken, p.up, p.bell, p.presses, p.check = true, false, nil, 0, 0
	p.clear()
	p.tell(line.Event{Kind: line.Lost, Why: err.Error()})
}

// repaired says that the sound works. known is whether somebody has the telephone already.
func (p *phone) repaired(known bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.broken && known {
		p.tell(line.Event{Kind: line.Ready})
	}
	p.broken = false
}

func (p *phone) lost() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.broken
}

/* ---------- line.Line ---------- */

// ID is always the same: a computer is one telephone.
func (p *phone) ID() string { return "hat" }

// Handsfree makes it a line.Handsfree.
func (p *phone) Handsfree() {}

// Keyless makes it a line.Keyless: without a keypad it has only the button, if it has one.
func (p *phone) Keyless() bool { p.mu.Lock(); defer p.mu.Unlock(); return !p.keys }

func (p *phone) Events() <-chan line.Event { return p.events }

func (p *phone) Audio() <-chan []byte { return p.audio }

func (p *phone) Ring(c line.Caller) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case p.broken:
		p.tell(line.Event{Kind: line.RingFailed, Why: "the sound doesn't work"})
	case p.up:
		p.tell(line.Event{Kind: line.RingFailed, Why: "busy"})
	default:
		p.bell, p.rang, p.bellAt, p.presses, p.check = &c, false, 0, 0, 0
		p.ignore = p.isDown // a press that began before the ringing doesn't answer it
		p.sound()
	}
}

func (p *phone) StopRing() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.bell != nil {
		p.bell, p.stopped = nil, time.Now()
		p.missed = p.stopped
	}
}

func (p *phone) Play(mulaw []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.up {
		return
	}
	toDial, toHangUp := asks(mulaw)
	if toDial && time.Since(p.helpAt) < startFor {
		p.waits = true // the other side has hung up, and the rest of the number is still to come
	}
	switch {
	case toDial && p.waits: // somebody is about to
		if p.toned.IsZero() {
			p.toned = time.Now()
		}
	case toDial || toHangUp:
		// On an ordinary telephone somebody puts the handset down now. Here nobody has one
		// in the hand, so it happens by itself when everything before it was heard.
		if p.over < 0 {
			p.over = len(p.play)
		}
		mulaw = media.Hush(len(mulaw) * 1000 / media.Rate)
	case p.over < 0 && media.Decode(loudest(mulaw)) != 0:
		p.toned = time.Time{} // a message, for example. The dial tone comes back after it
		p.alive = time.Now().Add(time.Duration(len(p.play)+len(mulaw)) * time.Second / media.Rate)
	}
	p.play = append(p.play, mulaw...)
}

func (p *phone) Queued() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return time.Duration(len(p.play)) * time.Second / media.Rate
}

func (p *phone) Flush() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.play, p.over = nil, -1
}

func (p *phone) Talk(frame []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.up {
		return
	}
	p.talked = time.Now()
	p.alive = p.talked
	p.talk = append(p.talk, frame...)
	if len(p.talk) > talkMost {
		p.talk = p.talk[len(p.talk)-talkStart:]
	}
}

// Release hangs up when nobody is there to do it.
func (p *phone) Release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.up {
		p.hang(time.Now())
	}
}

func (p *phone) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.up, p.bell, p.check, p.closed = false, nil, 0, true
		close(p.done)
		close(p.events)
	}
	return nil
}

/* ---------- sound ---------- */

// sound switches the sound card on, if it isn't. It goes off by itself.
func (p *phone) sound() { // hold mu
	if p.sounding || p.closed {
		return
	}
	p.sounding = true
	go func() {
		p.using.Lock()
		defer p.using.Unlock()
		c, err := p.open()
		if err != nil {
			p.off()
			p.log.Error("the sound doesn't work", "error", err)
			p.breaks(err)
			return
		}
		defer c.Close() //nolint:errcheck // it is over either way
		var voice *mouth
		for {
			out, listen, on := p.next()
			if !on {
				return
			}
			heard, played, err := c.Swap(&out)
			if errors.Is(err, errHole) {
				if voice != nil {
					voice.echo = newEcho() // the delay may be another one now
				}
				continue
			}
			if err != nil {
				p.off()
				p.log.Error("the sound has stopped", "error", err)
				p.breaks(err)
				return
			}
			if !listen {
				voice = nil // what it hears while ringing goes nowhere
				continue
			}
			if voice == nil {
				voice = newMouth()
			}
			for _, f := range voice.hear(&heard, &played) {
				if p.checked(f) {
					continue
				}
				p.keyed(f)
				select {
				case p.audio <- f:
				default: // the reader is slow: a hole is better than a delay
				}
			}
		}
	}()
}

func (p *phone) off() {
	p.mu.Lock()
	p.sounding = false
	p.mu.Unlock()
}

// next is the next block for the speaker. listen is true while somebody needs what
// the microphones hear, and on is false when the sound card is no longer needed.
func (p *phone) next() (out [block]float64, listen, on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case p.up:
		if p.over >= 0 && p.over < block && time.Since(p.since) >= settle {
			p.hang(time.Now())
			return out, false, true
		}
		from := p.play
		if n := len(from); n > 0 {
			n = min(n, block)
			p.play = p.play[n:]
			if p.over >= 0 {
				p.over = max(0, p.over-n)
			}
			from = from[:n]
		} else {
			from = p.voice()
		}
		for i, b := range from {
			out[i] = float64(media.Decode(b)) / 32768
		}
		n := min(len(p.beeps), block)
		for i, b := range p.beeps[:n] {
			out[i] += float64(media.Decode(b)) / 32768
		}
		p.beeps = p.beeps[n:]
	case p.bell != nil:
		if !p.rang {
			p.rang = true
			p.tell(line.Event{Kind: line.Ringing})
		}
		p.bellAt = ring(&out, p.bell.Pattern, p.bellAt)
	case p.check > 0:
		b := p.said
		if at := p.check - 1; at < len(beep) {
			b = beep[at:]
		} else if at < checkFor {
			b = nil
		} else {
			b = b[min(len(b), at-checkFor):]
		}
		for i := range min(block, len(b)) {
			out[i] = float64(media.Decode(b[i])) / 32768
		}
		if p.check += block; p.check > 2*checkFor {
			p.check = 0
		}
		return out, true, true
	default:
		p.sounding = false
		return out, false, false
	}
	return out, p.up, true
}

var beep = media.Tone(250, .2, 1000)

// checked keeps a frame for the check of the sound, if there is one now.
func (p *phone) checked(f []byte) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.up {
		return false
	}
	if at := p.check - 1; at > len(beep)+media.Rate/5 && at < checkFor {
		p.said = append(p.said, f...)
	}
	return true
}

// voice is the next block of a live call. After a pause it waits until a little is
// there again, because one late packet is often followed by the next.
func (p *phone) voice() []byte { // hold mu
	if !p.flowing {
		if len(p.talk) < talkStart {
			return nil
		}
		p.flowing = true
	}
	n := min(block, len(p.talk))
	v := p.talk[:n]
	p.talk = p.talk[n:]
	if len(p.talk) == 0 {
		p.flowing = false
	}
	return v
}
