package twine

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

const (
	writeIn  = 10 * time.Second
	pingEach = 20 * time.Second       // while it's quiet
	pingTalk = 100 * time.Millisecond // while sound goes out
	lostIn   = 8 * time.Second        // without an answer
	// Sound that waits somewhere on the way would be heard late, and we can't take it back. So only this much may be on
	// its way. The phone doesn't have to do anything for that: every WebSocket answers a ping by itself.
	onItsWay = 25          // frames, half a second, besides those that only take their time because it is far
	farthest = time.Second // there and back. More isn't distance
)

// str is one connection of a phone.
type str struct {
	c     *websocket.Conn
	pcm   bool
	out   chan protocol.LineDown
	sound chan []byte
	nudge chan struct{} // ping now
	sent  atomic.Int64  // frames that went out
	heard atomic.Int64  // of those, how many had arrived when the phone last answered
	trip  atomic.Int64  // nanoseconds there and back when nothing was in the way, or 0 before the first answer
	stop  context.CancelFunc
	ctx   context.Context //nolint:containedctx // it is the life of this connection
}

func newString(c *websocket.Conn, pcm bool) *str {
	s := &str{c: c, pcm: pcm, out: make(chan protocol.LineDown, 32), sound: make(chan []byte, 12), nudge: make(chan struct{}, 1)}
	s.poke() // how far is it?
	s.ctx, s.stop = context.WithCancel(context.Background())
	return s
}

// say sends one message, in order. A phone that doesn't take them any more has to come back.
func (s *str) say(m protocol.LineDown) {
	select {
	case s.out <- m:
	default:
		s.stop()
	}
}

// open says whether the phone can take one more frame now.
func (s *str) open() bool {
	far := 2 * s.trip.Load() / int64(tick) // one trip for the sound and its answer, and one because we ask only once at a time
	return s.sent.Load()-s.heard.Load() < onItsWay+far && len(s.sound) < cap(s.sound)
}

// play sends one frame of mu-law, if there is room for it.
func (s *str) play(f []byte) {
	if s.pcm {
		f = toPCM(f)
	}
	select {
	case s.sound <- f:
		if s.sent.Add(1) == s.heard.Load()+1 {
			s.poke()
		}
	default:
	}
}

func (s *str) poke() {
	select {
	case s.nudge <- struct{}{}:
	default:
	}
}

// ask comes back when the phone has everything that was said before, or is lost.
func (s *str) ask(ctx context.Context) error {
	for len(s.out) > 0 && ctx.Err() == nil {
		time.Sleep(5 * time.Millisecond)
	}
	return s.c.Ping(ctx)
}

// run passes on what the phone says until the connection ends.
func (s *str) run(ctx context.Context, tooMuch func(), hear func(protocol.LineUp), mouthful func([]byte)) {
	defer s.stop()
	defer context.AfterFunc(ctx, s.stop)()
	go s.write()
	go s.beat()
	words, bytes := bucket{most: 200, each: 20}, bucket{most: 1 << 18, each: 4 * 8000}
	for {
		kind, b, err := s.c.Read(s.ctx)
		if err != nil {
			return
		}
		now := time.Now()
		if kind == websocket.MessageText && !words.take(1, now) || !bytes.take(float64(len(b)), now) {
			tooMuch()
			refuse(s.ctx, s.c, "That is more than a phone has to say.")
			return
		}
		if kind == websocket.MessageBinary {
			if s.pcm {
				b = toUlaw(b)
			}
			mouthful(b)
			continue
		}
		var m protocol.LineUp
		if json.Unmarshal(b, &m) == nil {
			hear(m)
		}
	}
}

func (s *str) write() {
	defer s.stop()
	send := func(kind websocket.MessageType, b []byte) bool {
		ctx, done := context.WithTimeout(s.ctx, writeIn)
		defer done()
		return s.c.Write(ctx, kind, b) == nil
	}
	for {
		select {
		case <-s.ctx.Done():
			return
		case m := <-s.out:
			b, _ := json.Marshal(m) //nolint:errchkjson // plain strings and numbers
			if !send(websocket.MessageText, b) {
				return
			}
		case f := <-s.sound:
			if !send(websocket.MessageBinary, f) {
				return
			}
		}
	}
}

// beat asks again and again whether the phone is there, and notes how much sound has arrived.
func (s *str) beat() {
	defer s.stop()
	for {
		wait := pingEach
		if s.sent.Load() != s.heard.Load() {
			wait = pingTalk
		}
		select {
		case <-s.ctx.Done():
			return
		case <-s.nudge:
		case <-time.After(wait):
		}
		n, begin := s.sent.Load(), time.Now()
		ctx, done := context.WithTimeout(s.ctx, lostIn)
		err := s.c.Ping(ctx)
		done()
		if err != nil {
			return
		}
		s.heard.Store(n)
		if t := int64(min(time.Since(begin), farthest)); s.trip.Load() == 0 || t < s.trip.Load() {
			s.trip.Store(t)
		}
	}
}

// bucket fills up again with time.
type bucket struct {
	most, each float64
	used       float64
	at         time.Time
}

func (b *bucket) take(n float64, now time.Time) bool {
	b.used = max(0, b.used-now.Sub(b.at).Seconds()*b.each) + n
	b.at = now
	return b.used <= b.most
}

/* ---------- plain samples ---------- */

func toPCM(f []byte) []byte {
	b := make([]byte, 0, 2*len(f))
	for _, x := range f {
		v := uint16(media.Decode(x))
		b = append(b, byte(v), byte(v>>8))
	}
	return b
}

func toUlaw(b []byte) []byte {
	f := make([]byte, len(b)/2)
	for i := range f {
		f[i] = media.Encode(int16(uint16(b[2*i]) | uint16(b[2*i+1])<<8))
	}
	return f
}
