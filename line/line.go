// Package line is the seam between an old telephone and Ahoy.
//
// On one side sits whatever makes the telephone work: today a SIP phone
// adapter (package internal/ata), in tests a simulated one (package simline).
// On the other side sits the bridge, which knows Ahoy but nothing about
// telephones. A line reports what a hand did and makes sound; it never decides
// anything.
//
// All sound is G.711 mu-law, 8000 samples a second, one byte a sample. Browsers
// speak it too, so a call crosses the box without being converted.
package line

import (
	"context"
	"time"
)

// FrameBytes is 20 ms of sound, the size of every frame that crosses a line.
const FrameBytes = 160

// Silence is the mu-law byte for no sound.
const Silence = 0xFF

// Kind says what happened on a line.
type Kind string

// Things that happen on a line.
const (
	Lift       Kind = "lift"        // handset up while nothing rang
	Answer     Kind = "answer"      // handset up while it rang
	Digit      Kind = "digit"       // one dialed digit, tone or rotary
	Flash      Kind = "flash"       // a short tap on the hook
	Hang       Kind = "hang"        // handset down
	Ringing    Kind = "ringing"     // the bell really is ringing now
	RingFailed Kind = "ring-failed" // it could not ring; Why says why
	Lost       Kind = "lost"        // the adapter or the telephone is gone
	Away       Kind = "away"        // nobody hears it right now, but it may be back in a few seconds; Ready follows if it is
	Ready      Kind = "ready"       // it is there, or there again
	Keys       Kind = "keys"        // it has got keys or lost them, see Keyless
)

// Event is one thing that happened on a line.
type Event struct {
	Kind  Kind
	Digit byte   // '0' to '9', '*' or '#', for Digit
	Why   string // for RingFailed and Lost, for the log
}

// Caller is who is ringing, for the bell and a caller display.
type Caller struct {
	Name    string // shown on telephones with a display
	Number  string // digits only, may be empty
	Pattern int    // 1 to 5, a ring rhythm for this caller
}

// Line is one telephone socket. Its methods never block and may be called from
// any goroutine.
type Line interface {
	// ID stays the same after a restart.
	ID() string
	// Events delivers what happens, in order. It is closed when the line is
	// closed. The reader must keep up.
	Events() <-chan Event
	// Audio delivers the voice from the handset in frames of FrameBytes, only
	// while the handset is up. When the reader is slow, old frames are dropped.
	Audio() <-chan []byte

	// Ring starts the bell. Ringing or RingFailed follows.
	Ring(Caller)
	// StopRing stops the bell.
	StopRing()

	// Play queues a tone or a prompt of any length. Nothing is dropped.
	Play(mulaw []byte)
	// Queued is how much of what was given to Play is still waiting.
	Queued() time.Duration
	// Flush drops what Play queued, for example when a digit stops the dial tone.
	Flush()
	// Talk sends one frame of a live call. When more than about 120 ms waits,
	// the oldest frames are dropped, so a call never lags behind.
	Talk(frame []byte)

	// Close lets go of the line.
	Close() error
}

// Handsfree is a Line without a handset. Nobody hangs that up when they walk away, and a
// microphone in the room would go on listening. So it is never asked for a message after
// a call that nobody answered.
type Handsfree interface {
	Line
	Handsfree()
}

// Keyed is a Line with a key of its own, so that the server knows it like any other phone.
// Nobody on this side has to keep a key for it.
type Keyed interface {
	Line
	// Key is that key. known says whether the server knew it when the line was found.
	Key() (key string, known bool)
	// Name is what the telephone wants to be called in the Helm. It may be empty.
	Name() string
	// From is the address it comes from, because the server counts what each address asks for.
	From() string
}

// Keyless is a Line that can't always dial a number. While it is keyless it only calls
// the crew and plays messages, so nobody can call for help with it, and the Helm has to
// say so. Keys follows whenever that has changed.
type Keyless interface {
	Line
	Keyless() bool
}

// Provider finds telephones. Run calls found once for every line, again after a
// line was closed and has come back, and returns when ctx ends or nothing more
// can be found.
type Provider interface {
	Run(ctx context.Context, found func(Line)) error
}
