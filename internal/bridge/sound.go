package bridge

import (
	"encoding/binary"
	"math"
	"net/netip"
	"slices"
	"strconv"
	"time"

	"github.com/pion/rtp"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/internal/voices"
	"github.com/Fox-Hill-AI/ahoy/line"
)

// words gives one sentence, with a breath after it. A missing one is silence.
func words(names ...string) []byte {
	var out []byte
	for _, n := range names {
		out = append(append(out, voices.Line(n)...), media.Hush(140)...)
	}
	return out
}

// The sounds of an American telephone. An old phone should sound like one.
var (
	dialTone = media.Tone(1000, .1, 350, 440)
	// Two soft ticks while the calling service tries a number. Only the
	// service's ringing response should start the familiar ringback.
	tryingLine = slices.Concat(media.Tone(90, .06, 660), media.Hush(110), media.Tone(90, .06, 660), media.Hush(3710))
	ringback   = append(media.Tone(2000, .08, 440, 480), media.Hush(4000)...)
	offHook    = append(media.Tone(500, .08, 480, 620), media.Hush(500)...)
	beep       = media.Tone(400, .2, 1000)
	knock      = append(append(media.Tone(200, .12, 440), media.Hush(200)...), media.Tone(200, .12, 440)...)
	bye        = slices.Concat(media.Tone(160, .1, 480), media.Hush(120), media.Tone(160, .1, 480), media.Hush(120), media.Tone(160, .1, 480), media.Hush(500))
	chime      = slices.Concat(media.Tone(140, .1, 784), media.Tone(140, .1, 988), media.Tone(300, .1, 1175))
)

// codeWords reads six numbers out, slowly enough to type along.
func codeWords(code string) []byte {
	var out []byte
	for i, d := range code {
		out = append(append(out, words(string(d))...), media.Hush(450)...)
		if i == 2 {
			out = append(out, media.Hush(500)...)
		}
	}
	return out
}

// addressWords reads an address such as 192.168.1.20 out, one digit at a time.
func addressWords(a netip.Addr) []byte {
	var out []byte
	for _, c := range a.String() {
		if c == '.' {
			out = append(append(out, words("dot")...), media.Hush(250)...)
			continue
		}
		out = append(append(out, words(string(c))...), media.Hush(200)...)
	}
	return out
}

// untilWords says when to try again, in quarters of an hour: "You can try again
// at three thirty in the afternoon."
func untilWords(t time.Time, now time.Time) []byte {
	if t.IsZero() || t.Sub(now) > 20*time.Hour || t.Before(now) {
		return words("later")
	}
	if q := t.Truncate(15 * time.Minute); q.Before(t) {
		t = q.Add(15 * time.Minute)
	}
	names := []string{"try-at", strconv.Itoa((t.Hour()+11)%12 + 1)}
	if t.Minute() > 0 {
		names = append(names, strconv.Itoa(t.Minute()))
	}
	switch {
	case t.Hour() < 12:
		names = append(names, "morning")
	case t.Hour() < 18:
		names = append(names, "afternoon")
	default:
		names = append(names, "evening")
	}
	if t.YearDay() != now.YearDay() {
		names = append(names, "tomorrow")
	}
	return words(names...)
}

/* ---------- the far voice ---------- */

// flow turns packets from the network into even frames for the telephone. Late
// packets are dropped and short holes filled, so time never slips.
type flow struct {
	started bool
	next    uint16
	rest    []byte
	last    []byte
}

func (f *flow) take(p *rtp.Packet, out func([]byte)) {
	if d := int16(p.SequenceNumber - f.next); f.started && d != 0 {
		if d < 0 && d > -100 {
			return // too late: its place has been filled
		}
		if d > 0 && d <= 5 && f.last != nil {
			for ; d > 0; d-- {
				f.last = quieter(f.last)
				f.rest = append(f.rest, f.last...)
			}
		}
	}
	f.started, f.next = true, p.SequenceNumber+1
	f.rest = append(f.rest, p.Payload...)
	if len(p.Payload) == line.FrameBytes {
		f.last = p.Payload
	}
	for len(f.rest) >= line.FrameBytes {
		out(append([]byte(nil), f.rest[:line.FrameBytes]...))
		f.rest = f.rest[line.FrameBytes:]
	}
}

func quieter(b []byte) []byte {
	q := make([]byte, len(b))
	for i, x := range b {
		q[i] = media.Encode(media.Decode(x) / 2)
	}
	return q
}

/* ---------- messages ---------- */

// wavFile writes a recording the way every browser can play it: 16-bit, 8 kHz.
func wavFile(mulaw []byte) []byte {
	n := len(mulaw) * 2
	b := make([]byte, 0, 44+n)
	le := binary.LittleEndian
	b = append(b, "RIFF"...)
	b = le.AppendUint32(b, uint32(36+n))
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(b, 1) // plain samples
	b = le.AppendUint16(b, 1) // one channel
	b = le.AppendUint32(b, media.Rate)
	b = le.AppendUint32(b, media.Rate*2)
	b = le.AppendUint16(b, 2)
	b = le.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = le.AppendUint32(b, uint32(n))
	for _, x := range mulaw {
		b = le.AppendUint16(b, uint16(media.Decode(x)))
	}
	return b
}

// fromWAV reads a message: mono, 8 or 16 kHz, as the server checks before it
// keeps one.
func fromWAV(b []byte) []byte {
	if len(b) < 44 || string(b[:4]) != "RIFF" {
		return nil
	}
	le := binary.LittleEndian
	format, rate, data := le.Uint16(b[20:]), le.Uint32(b[24:]), b[44:]
	if format == 7 {
		return data
	}
	x := make([]int16, len(data)/2)
	most := 1
	for i := range x {
		x[i] = int16(le.Uint16(data[2*i:]))
		most = max(most, int(math.Abs(float64(x[i]))))
	}
	up := min(4, 20000/float64(most)) // a quiet recording is hard to hear in an old handset
	every := max(1, int(rate/media.Rate))
	out := make([]byte, 0, len(x)/every)
	for i := 0; i+every <= len(x); i += every {
		sum := 0.0
		if every == 2 && i > 0 { // a simple filter before every second sample goes
			sum = (float64(x[i-1]) + 2*float64(x[i]) + float64(x[i+1])) / 4
		} else {
			sum = float64(x[i])
		}
		out = append(out, media.Encode(int16(sum*up)))
	}
	return out
}
