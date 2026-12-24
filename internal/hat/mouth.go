package hat

import (
	"math"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line"
)

// mouth turns what the microphones hear into the voice of a telephone: without the
// rumble of the room, without the echo of the other person, and equally loud from
// near and far.
type mouth struct {
	a1, a2 float64 // the filter against rumble
	echo   *echo
	level  level
	rest   []byte
}

func newMouth() *mouth { return &mouth{echo: newEcho(), level: level{gain: 2, floor: .01}} }

// hear takes a block and gives the frames that are ready.
func (m *mouth) hear(heard, played *[block]float64) (frames [][]byte) {
	x := *heard
	for i, v := range x { // 100 Hz and up
		w := v + 1.8890331*m.a1 - .8948743*m.a2
		x[i] = .9459769 * (w - 2*m.a1 + m.a2)
		m.a2, m.a1 = m.a1, w
	}
	x = m.echo.clean(&x, played)
	m.level.set(&x, m.echo.voice)
	for _, v := range x {
		m.rest = append(m.rest, media.Encode(int16(32767*v)))
	}
	for len(m.rest) >= line.FrameBytes {
		frames = append(frames, append([]byte(nil), m.rest[:line.FrameBytes]...))
		m.rest = m.rest[line.FrameBytes:]
	}
	return frames
}

// level brings a voice to the usual loudness of a telephone, slowly, so nobody
// hears it work.
type level struct {
	gain  float64
	loud  float64 // of the voice
	floor float64 // of the room
}

const (
	usual   = .1 // the loudness of a voice on the telephone, -20 dB
	mostUp  = 10
	mostOff = .25
)

func (l *level) set(x *[block]float64, voice bool) {
	sum := 0.
	for _, v := range x {
		sum += v * v
	}
	rms := math.Sqrt(sum / block)
	l.floor = max(1e-5, min(rms, l.floor*1.004)) // a new noise counts as a voice for some seconds
	from := l.gain
	if voice && rms > 4*l.floor && rms > .0006 {
		if l.loud == 0 {
			l.loud = rms
		}
		l.loud += .08 * (rms - l.loud)
		want := min(mostUp, max(mostOff, usual/l.loud))
		if want > l.gain {
			l.gain = min(want, l.gain*1.012)
		} else {
			l.gain = max(want, l.gain*.94)
		}
	}
	for i := range x {
		x[i] = soft(x[i] * (from + (l.gain-from)*float64(i+1)/block))
	}
}

// soft keeps loud sound below 1 without the crackle of cutting it off.
func soft(v float64) float64 {
	const knee = .6
	if a := math.Abs(v); a > knee {
		return math.Copysign(knee+(1-knee)*math.Tanh((a-knee)/(1-knee)), v)
	}
	return v
}
