package twine

import (
	"cmp"
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Fox-Hill-AI/ahoy/line"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

const (
	tick = 20 * time.Millisecond

	ringIn = 5 * time.Second // for the phone to say that it heard about the bell
	digits = "0123456789*#"
)

const (
	backIn = 10 * time.Second // a phone that was away for less only had a bad moment, and a call goes on
	// A phone that belongs to nobody has more time, as long as its six numbers are good. Somebody may have carried it to
	// another room before a captain typed them.
	stay = 10 * time.Minute
)

// phone is one homemade phone, as long as it is here or was a moment ago. It implements line.Line.
type phone struct {
	x                    *Exchange
	id, key, from        string
	name                 string
	came                 time.Time
	known, speaker, keys bool
	log                  *slog.Logger
	events               chan line.Event
	audio                chan []byte
	wake, done           chan struct{}

	mu     sync.Mutex
	on     *str // nil while it is away
	leave  *time.Timer
	state  string
	up     bool // the handset, or somebody has pressed the button to talk
	let    bool // we have hung up, and the phone hasn't said so itself yet, or may not have heard it
	bell   *line.Caller
	sounds []byte // to play, in order
	mouth  steady
	notes  []byte // of keys, on their way to the other side of the call
	hands  hands  // only for a speaker
	closed bool
}

func newPhone(x *Exchange, id string, m protocol.LineUp, from string, known bool) *phone {
	p := &phone{x: x, id: id, key: protocol.LineSecret + m.Secret, from: from, came: time.Now(), known: known, speaker: m.Kind == protocol.KindSpeaker, keys: m.Keys,
		name: cmp.Or(clean(m.Name, 24), "Homemade phone"), log: x.cfg.Log.With("line", id), state: protocol.LineNew,
		events: make(chan line.Event, 256), audio: make(chan []byte, 10), wake: make(chan struct{}, 1), done: make(chan struct{})}
	if known {
		p.state = protocol.LineWait
	}
	go p.pace()
	return p
}

// open is a phone that talks into the room.
type open struct{ *phone }

// Handsfree makes it a line.Handsfree.
func (open) Handsfree() {}

func (p *phone) line() line.Line {
	if p.speaker {
		return open{p}
	}
	return p
}

/* ---------- the string comes and goes ---------- */

// back gives the phone a new string. It is false when this isn't the same phone any more.
func (p *phone) back(m protocol.LineUp, s *str) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.speaker != (m.Kind == protocol.KindSpeaker) || p.keys != m.Keys {
		return false
	}
	if p.on != nil && p.on != s {
		p.note("it is here again, so the older connection ends")
		p.on.stop()
	}
	if p.leave != nil {
		p.leave.Stop()
		p.leave = nil
		p.tell(line.Event{Kind: line.Ready})
	}
	p.on = s
	was := p.state
	p.state = ""
	p.show(was)
	switch {
	case m.Up && p.let:
		p.tellHang() // it missed that
	case m.Up:
		p.lift()
	default:
		p.hang()
	}
	if p.bell != nil {
		p.ring()
	} else {
		s.say(protocol.LineDown{Type: protocol.LineQuiet}) // it may have missed that, too
	}
	return true
}

// gone is told that a string has ended.
func (p *phone) gone(s *str) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.on != s || p.closed {
		return
	}
	p.on = nil
	p.mouth.clear()
	p.tell(line.Event{Kind: line.Away})
	in := p.x.back
	if p.state == protocol.LineNew {
		in = stay
	}
	p.leave = time.AfterFunc(in, func() {
		p.mu.Lock()
		p.note("the homemade phone is gone")
		p.mu.Unlock()
		_ = p.Close()
	})
}

// note writes into the log. Anybody can be a new phone, and nobody should be able to fill the log, so what those do is
// only for a closer look.
func (p *phone) note(what string) { // hold mu
	level := slog.LevelInfo
	if p.state == protocol.LineNew {
		level = slog.LevelDebug
	}
	p.log.Log(context.Background(), level, what)
}

func (p *phone) tooMuch() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.note("a homemade phone says too much at once")
}

// settled says whether the phone belongs to somebody.
func (p *phone) settled() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.state != protocol.LineNew }

func (p *phone) away() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.on == nil }

// show says how the phone is doing, if that has changed.
func (p *phone) show(state string) { // hold mu
	if p.state != state {
		if p.leave != nil && p.state == protocol.LineNew {
			p.leave.Reset(p.x.back) // it belongs to somebody now, and who calls them shouldn't wait for a phone that isn't there
		}
		p.state = state
		m := protocol.LineDown{Type: protocol.LineIs, State: state, At: p.x.cfg.At}
		if state != protocol.LineNew { // strangers needn't know where the box is
			m.Near = p.x.cfg.Near()
		}
		p.say(m)
	}
}

func (p *phone) say(m protocol.LineDown) { // hold mu
	if p.on != nil {
		p.on.say(m)
	}
}

/* ---------- what the phone says ---------- */

func (p *phone) hear(m protocol.LineUp) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch m.Type {
	case protocol.LineLift:
		p.lift()
	case protocol.LineHang:
		p.hang()
	case protocol.LineKey:
		if p.up && len(m.Key) == 1 && strings.Contains(digits, m.Key) {
			if m.Key != "#" {
				p.hands.waits = false
			}
			p.hands.alive = time.Now()
			p.tell(line.Event{Kind: line.Digit, Digit: m.Key[0]})
			if n := notes[m.Key]; len(p.notes) < notesMost*len(n) {
				p.notes = append(p.notes, n...)
			}
		}
	}
}

func (p *phone) lift() { // hold mu
	p.let = false
	if p.up || p.closed {
		return
	}
	now := time.Now()
	p.hands = hands{waits: p.bell == nil, since: now, alive: now}
	k := line.Lift
	if p.bell != nil {
		k = line.Answer
		p.say(protocol.LineDown{Type: protocol.LineQuiet})
	}
	p.up, p.bell = true, nil
	p.tell(line.Event{Kind: k})
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *phone) hang() { // hold mu
	p.let = false
	if p.up {
		p.up, p.sounds, p.notes = false, nil, nil
		p.mouth.clear()
		p.tell(line.Event{Kind: line.Hang})
	}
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

func (p *phone) mouthful(b []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.up {
		p.mouth.put(b)
	}
}

/* ---------- the pace ---------- */

// pace moves sound along while the handset is up, 20 ms at a time.
func (p *phone) pace() {
	for {
		select {
		case <-p.done:
			return
		case <-p.wake:
		}
		t := time.NewTicker(tick / 2)
		begin, moved := time.Now(), 0
		for going := true; going; {
			select {
			case <-p.done:
				going = false
			case <-t.C:
			}
			// The count follows the clock, not the ticks, so a late tick never slows the sound down.
			due := int(time.Since(begin)/tick) + 1
			moved = max(moved, due-10)
			for ; going && moved < due; moved++ {
				going = p.beat()
			}
		}
		t.Stop()
	}
}

func (p *phone) beat() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.up || p.closed {
		return false
	}
	if p.speaker && p.hands.left(len(p.sounds), time.Now()) {
		p.note("nobody seems to be there any more, so the phone hangs up")
		p.release()
		return false
	}
	f := p.mouth.next()
	if len(p.notes) > 0 {
		f = p.notes[:line.FrameBytes]
		p.notes = p.notes[line.FrameBytes:]
	}
	if f != nil {
		for sent := false; !sent; {
			select {
			case p.audio <- f:
				sent = true
			default:
				select {
				case <-p.audio: // nobody listens fast enough: the oldest goes
				default:
				}
			}
		}
	}
	if len(p.sounds) > 0 && p.on != nil && p.on.open() { // otherwise it waits: nothing of a sentence gets lost
		f := make([]byte, line.FrameBytes)
		n := copy(f, p.sounds)
		for i := n; i < len(f); i++ {
			f[i] = line.Silence
		}
		if p.sounds = p.sounds[n:]; len(p.sounds) == 0 {
			p.sounds = nil
		}
		p.on.play(f)
	}
	return true
}

/* ---------- line.Line ---------- */

func (p *phone) ID() string { return p.id }

// Key makes it a line.Keyed, together with Name and From.
func (p *phone) Key() (key string, known bool) { return p.key, p.known }

func (p *phone) Name() string { return p.name }

func (p *phone) From() string { return p.from }

// Keyless says that it can't dial just any number, so nobody should count on it for a call for help.
func (p *phone) Keyless() bool { return !p.keys }

func (p *phone) Events() <-chan line.Event { return p.events }

func (p *phone) Audio() <-chan []byte { return p.audio }

func (p *phone) Ring(c line.Caller) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.up || p.let && !p.speaker { // a handset that lies next to the phone. Without one, it is down as soon as we say so
		p.tell(line.Event{Kind: line.RingFailed, Why: "busy"})
		return
	}
	p.bell = &c
	p.ring()
}

// ring tells the phone, and the bridge once the phone has heard it. While the phone is away it is told when it is back.
func (p *phone) ring() { // hold mu
	c, s := p.bell, p.on
	if s == nil || p.closed {
		return
	}
	s.say(protocol.LineDown{Type: protocol.LineRing, Name: c.Name, Number: c.Number, Pattern: c.Pattern})
	go func() {
		ctx, done := context.WithTimeout(s.ctx, ringIn)
		defer done()
		if s.ask(ctx) != nil {
			s.stop() // it may be back in a moment, and hears it then
			return
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.bell == c {
			p.tell(line.Event{Kind: line.Ringing})
		}
	}()
}

func (p *phone) StopRing() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.bell != nil {
		p.bell = nil
		p.say(protocol.LineDown{Type: protocol.LineQuiet})
	}
}

func (p *phone) Play(mulaw []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.up {
		return
	}
	if p.speaker {
		mulaw = p.hands.play(mulaw, len(p.sounds), time.Now())
	}
	p.sounds = append(p.sounds, mulaw...)
}

func (p *phone) Queued() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return time.Duration(len(p.sounds)) * time.Second / 8000
}

func (p *phone) Flush() { p.mu.Lock(); defer p.mu.Unlock(); p.sounds, p.hands.over = nil, false }

// Talk sends a frame on at once. The phone evens it out, because only there all delays are known. When the string is
// slow the frame is dropped.
func (p *phone) Talk(frame []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.up {
		return
	}
	p.hands.alive = time.Now()
	if len(p.sounds) == 0 && p.on != nil && p.on.open() {
		p.on.play(frame)
	}
}

// Release hangs up when nobody is there to do it.
func (p *phone) Release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.release()
}

func (p *phone) release() { // hold mu
	if p.up {
		p.hang()
		p.let = true
		p.tellHang()
	}
}

// tellHang tells the phone that we have hung up. A handset says so itself once somebody puts it down. A phone without one is
// down as soon as it hears that. Until then its string may be dead without anybody knowing, and when it comes back it
// still says that it is up. That must not answer a call into an empty room.
func (p *phone) tellHang() { // hold mu
	p.say(protocol.LineDown{Type: protocol.LineHang})
	if s := p.on; s != nil && p.speaker {
		go func() {
			ctx, done := context.WithTimeout(s.ctx, ringIn)
			defer done()
			if s.ask(ctx) == nil {
				p.mu.Lock()
				defer p.mu.Unlock()
				p.let = false
			}
		}()
	}
}

func (p *phone) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed, p.up = true, false
	if p.leave != nil {
		p.leave.Stop()
	}
	if p.on != nil {
		p.on.stop()
	}
	close(p.done)
	close(p.events)
	p.mu.Unlock()
	p.x.forget(p)
	return nil
}
