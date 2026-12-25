package hat

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Card is a sound card of this computer.
type Card struct {
	ID      string // short, and the name to choose it by
	Name    string
	USB     bool
	Board   bool // the 2-Mics Pi HAT
	Out, In int  // which of its parts plays and which listens, -1 for none. A screen doesn't count
	Number  string
}

// list reads what the kernel says about its sound cards: /proc/asound/cards, and /proc/asound/pcm.
func list(cards, parts string, usb func(number string) bool) (all []Card) {
	for l := range strings.Lines(cards) {
		n, rest, ok := strings.Cut(strings.TrimSpace(l), " [")
		id, name, named := strings.Cut(rest, "]: ")
		if !ok || !named || strings.Trim(n, "0123456789") != "" {
			continue // the second line of a card
		}
		if _, long, ok := strings.Cut(name, " - "); ok {
			name = long
		}
		id = strings.TrimSpace(id)
		all = append(all, Card{ID: id, Name: strings.TrimSpace(name), Number: n, USB: usb(n), Board: strings.HasPrefix(id, "seeed2mic"), Out: -1, In: -1})
	}
	for l := range strings.Lines(parts) { // 01-00: USB Audio : USB Audio : playback 1 : capture 1
		at, rest, _ := strings.Cut(l, ": ")
		var number, part int
		if n, _ := fmt.Sscanf(at, "%d-%d", &number, &part); n != 2 {
			continue
		}
		i := slices.IndexFunc(all, func(c Card) bool { return c.Number == fmt.Sprint(number) })
		if i < 0 {
			continue
		}
		c := &all[i]
		if s := strings.ToLower(rest + c.ID); strings.Contains(s, "hdmi") || strings.Contains(s, "displayport") {
			continue // the speakers of a screen, which may be off
		}
		if c.Out < 0 && strings.Contains(rest, ": playback") {
			c.Out = part
		}
		if c.In < 0 && strings.Contains(rest, ": capture") {
			c.In = part
		}
	}
	return all
}

// place is where the telephone gets its sound.
type place struct{ speaker, mic Card }

func (c Card) path(way string) string {
	part := c.Out
	if way == "c" {
		part = c.In
	}
	return fmt.Sprintf("/dev/snd/pcmC%sD%d%s", c.Number, part, way)
}

// cardOf is the number of the sound card in a path.
func cardOf(path string) string {
	n, _, _ := strings.Cut(strings.TrimPrefix(path, "/dev/snd/pcmC"), "D")
	return n
}

// choose finds the sound cards that c wants.
func choose(c Config, all []Card) (at place, err error) {
	if c.Sound == "" && !c.Any { // only the board will do
		c.Sound = board
	}
	if at.speaker, err = pick(c.Sound, all, "speaker", func(x Card) int { return x.Out }, func(x Card) bool { return x.In >= 0 }); err != nil {
		return at, err
	}
	if c.Mic == "" && at.speaker.In >= 0 {
		at.mic = at.speaker
		return at, nil
	}
	at.mic, err = pick(c.Mic, all, "microphone", func(x Card) int { return x.In }, func(Card) bool { return true })
	return at, err
}

const board = "seeed2micvoicec"

// pick gives the card with this name, or the best one.
func pick(name string, all []Card, what string, part func(Card) int, both func(Card) bool) (Card, error) {
	name, want, _ := strings.Cut(name, ":") // "Loopback:1" is its second part
	best, most := Card{}, 0
	for _, c := range all {
		points := 1
		switch {
		case name == board && c.Board, name != "" && strings.EqualFold(c.ID, name):
			points = 100
		case name != "" && strings.Contains(strings.ToLower(c.Name), strings.ToLower(name)):
			points = 50
		case name != "":
			continue
		case part(c) < 0, c.ID == "Loopback", c.ID == "Dummy": // the last two only pretend
			continue
		}
		if both(c) {
			points += 4
		}
		if part(c) < 0 && want == "" { // the name fits, but another card with such a name may do
			points -= 10
		}
		if c.Board {
			points += 3
		} else if c.USB { // somebody has plugged it in for this
			points += 2
		}
		if points > most {
			best, most = c, points
		}
	}
	switch {
	case most == 0 && len(all) == 0:
		return best, errors.New("this computer has no sound card")
	case most == 0 && name == board:
		return best, fmt.Errorf("no 2-Mics Pi HAT, only %s", names(all))
	case most == 0 && name != "":
		return best, fmt.Errorf("no sound card called %q, only %s", name, names(all))
	case most == 0:
		return best, fmt.Errorf("no sound card with a %s, only %s", what, names(all))
	}
	if want != "" {
		n := 0
		if _, err := fmt.Sscan(want, &n); err != nil {
			return best, errors.New("after the colon comes the number of a part of the sound card")
		}
		best.Out, best.In = n, n
	}
	if part(best) < 0 {
		return best, fmt.Errorf("the sound card %s has no %s", best.ID, what)
	}
	return best, nil
}

func names(all []Card) string {
	var n []string
	for _, c := range all {
		n = append(n, c.ID)
	}
	return strings.Join(n, ", ")
}
