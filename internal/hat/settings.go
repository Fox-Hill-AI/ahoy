package hat

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// settings are what a person may want to change, each from 1 to 10.
type settings struct {
	Volume     int
	Microphone int
}

// The usual volume is made for headphones: a voice in them is about as loud as on
// a telephone. A bare speaker needs 9 or 10.
var usualSettings = settings{Volume: 6, Microphone: 6}

// readSettings reads a file that somebody filled in on any kind of computer, with
// lines like "volume = 7". A line that makes no sense is left out.
func readSettings(path string) (settings, error) {
	s := usualSettings
	if path == "" {
		return s, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	var wrong []error
	for l := range strings.Lines(strings.TrimPrefix(string(b), "\ufeff")) {
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		var is *int
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "volume":
			is = &s.Volume
		case "microphone":
			is = &s.Microphone
		default:
			continue
		}
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 10 {
			wrong = append(wrong, fmt.Errorf("%s must be a number from 1 to 10, not %q", strings.TrimSpace(k), v))
		} else {
			*is = n
		}
	}
	return s, errors.Join(wrong...)
}

// A step of the volume is 3 dB, and so is one of the microphone.
func (s settings) speaker() int { return -3 * (10 - s.Volume) } // dB, from -27 to 0
func (s settings) mics() int    { return 12 + 3*s.Microphone }  // dB, from 15 to 42
