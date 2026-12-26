// Package light drives the one light on the front of an Ahoy Bridge.
//
// The kernel does the blinking (the installer sets the pins up as "gpio-led" devices), so the light keeps telling the
// truth about a slow program, and a box without a light needs no special case.
package light

import (
	"os"
	"path/filepath"
)

// Sign is what the light says. Blinking, beating and steady tell the signs apart without seeing the color.
type Sign struct{ color, way string }

const (
	steady   = "none"
	blinking = "timer"     // half a second on, half a second off
	beating  = "heartbeat" // two short flashes, then a pause
)

var (
	Starting = Sign{"blue", blinking}  // starting, or looking for the internet
	Ready    = Sign{"green", steady}   // calls work
	Ringing  = Sign{"green", blinking} // somebody calls
	Trouble  = Sign{"red", beating}    // a grown-up should have a look
)

const dir = "/sys/class/leds"

// Show changes the light. It is fine to call it again with the same sign.
func Show(s Sign) error { return show(dir, s) }

func show(dir string, s Sign) error {
	var first error
	write := func(color, file, v string) {
		// The files are there already, and a box without a light has none.
		f, err := os.OpenFile(filepath.Join(dir, "ahoy-"+color, file), os.O_WRONLY|os.O_TRUNC, 0)
		if os.IsNotExist(err) {
			return
		}
		if err == nil {
			_, err = f.WriteString(v)
			if e := f.Close(); err == nil {
				err = e
			}
		}
		if err != nil && first == nil {
			first = err
		}
	}
	for _, c := range []string{"red", "green", "blue"} {
		if c != s.color {
			write(c, "trigger", steady)
			write(c, "brightness", "0")
		}
	}
	write(s.color, "trigger", s.way)
	if s.way == steady {
		write(s.color, "brightness", "1")
	}
	return first
}
