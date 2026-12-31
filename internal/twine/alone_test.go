package twine

import (
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line"
	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// Nobody hangs up a speaker. A handset stays as the hand left it.
func TestNobodyIsThere(t *testing.T) {
	was, short := dialIn, settled
	dialIn, settled = 300*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { dialIn, settled = was, short })
	dial, fast, word := media.Tone(1000, .1, 350, 440), append(media.Tone(500, .08, 480, 620), media.Hush(500)...), media.Tone(200, .3, 700)
	for _, c := range []struct {
		name    string
		speaker bool
		key     string
		play    [][]byte
		ends    bool
	}{
		{"a handset hears the dial tone after a call", false, "1", [][]byte{word, dial}, false},
		{"a speaker is done after a call", true, "1", [][]byte{word, dial}, true},
		{"a speaker is done when it beeps fast", true, "1", [][]byte{fast}, true},
		{"nobody dials on a speaker", true, "", [][]byte{dial}, true},
		{"a sentence on a speaker", true, "", [][]byte{word, word}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorkshop(t)
			kind := protocol.KindHandset
			if c.speaker {
				kind = protocol.KindSpeaker
			}
			p := w.tie(protocol.LineUp{Secret: secret, Kind: kind})
			l := w.line()
			p.say(protocol.LineUp{Type: protocol.LineLift})
			does(t, l, line.Lift)
			if c.key != "" {
				p.say(protocol.LineUp{Type: protocol.LineKey, Key: c.key})
				does(t, l, line.Digit)
			}
			for _, b := range c.play {
				l.Play(b)
			}
			if c.ends {
				does(t, l, line.Hang)
				p.gets(protocol.LineHang)
				return
			}
			select {
			case e := <-l.Events():
				t.Errorf("it did %v", e.Kind)
			case <-time.After(700 * time.Millisecond):
			}
		})
	}
}

// Whoever calls a bank has to press keys during the call.
func TestTheNotesOfTheKeys(t *testing.T) {
	w := newWorkshop(t)
	p := w.tie(protocol.LineUp{Secret: secret})
	l := w.line()
	p.say(protocol.LineUp{Type: protocol.LineLift})
	does(t, l, line.Lift)
	p.say(protocol.LineUp{Type: protocol.LineKey, Key: "5"})
	p.say(protocol.LineUp{Type: protocol.LineKey, Key: "#"})
	var said []byte
	for len(said) < 360*8 {
		select {
		case f := <-l.Audio():
			said = append(said, f...)
		case <-time.After(time.Second):
			t.Fatalf("only %d bytes of the notes", len(said))
		}
	}
	for i, want := range [][2]float64{{770, 1336}, {941, 1477}} {
		x := said[i*180*8:][:120*8]
		if media.Share(x, want[0]) < .4 || media.Share(x, want[1]) < .4 {
			t.Errorf("the notes of key %d aren't %v", i, want)
		}
	}
}
