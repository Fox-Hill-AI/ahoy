package twine

import "github.com/Fox-Hill-AI/ahoy/line"

// Sound comes over the internet in clumps, and after a bad moment on the Wi-Fi
// all at once. steady gives it out evenly again. It waits a little before it
// begins, so that small holes don't show. What is too old is dropped and never
// played late: people would talk over each other.
type steady struct {
	b     []byte
	going bool
	low   int // the least that was waiting lately
	beats int
}

const (
	settle = 3 * line.FrameBytes  // wait for this much before it begins
	most10 = 10 * line.FrameBytes // when more waits, there was a hole
	keep4  = 4 * line.FrameBytes  // then only this much of it is still worth hearing
	watch  = 100                  // beats between two looks at whether less would do
)

func (s *steady) put(b []byte) {
	s.b = append(s.b, b...)
	if n := len(s.b); n > most10 {
		s.b = append(s.b[:0], s.b[n-keep4:]...)
		s.low, s.beats = keep4, 0
	}
}

// next is called every 20 ms and gives one frame, or nil while there is none.
func (s *steady) next() []byte {
	if !s.going && len(s.b) < settle || len(s.b) < line.FrameBytes {
		s.going = false
		return nil
	}
	if !s.going {
		s.going, s.low, s.beats = true, len(s.b), 0
	}
	f := append([]byte(nil), s.b[:line.FrameBytes]...)
	s.b = s.b[line.FrameBytes:]
	s.low = min(s.low, len(s.b))
	if s.beats++; s.beats >= watch {
		if s.low >= settle { // it never came close to running dry, so the talk can be quicker
			s.b = s.b[line.FrameBytes:]
		}
		s.low, s.beats = len(s.b), 0
	}
	return f
}

func (s *steady) clear() { *s = steady{} }
