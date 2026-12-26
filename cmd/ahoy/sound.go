package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/hat"
	"github.com/Fox-Hill-AI/ahoy/internal/media"
)

// sound helps somebody who builds a telephone to find out what their computer hears and says.
func sound(ctx context.Context, args []string) error {
	f := newFlags("sound", "Shows the sound cards and keypads of this computer, and which of them a phone would use.\nWith --try it beeps, listens to you for a few seconds, and plays back what it heard.")
	try := f.Bool("try", false, "beep, listen, and play it back")
	long := f.Int("seconds", 4, "with --try: how long it listens, `from 1 to 60`")
	samples := f.Int("samples", media.Rate, "with --try: how many numbers make one second of sound, `from 100 to 8000`. A phone uses 8000. Try 2000")
	bits := f.Int("bits", 16, "with --try: how exact each of those numbers is, `from 1 to 16`. Try 4")
	self := f.self()
	fromSettings("/etc/ahoy/box.conf", "/etc/ahoy/phone.conf")
	if err := f.parse(args); err != nil {
		return err
	}
	switch {
	case f.NArg() > 0:
		return fmt.Errorf("%q is not a setting", f.Arg(0))
	case *long < 1 || *long > 60:
		return errors.New("--seconds goes from 1 to 60")
	case *samples < 100 || *samples > media.Rate:
		return fmt.Errorf("--samples goes from 100 to %d", media.Rate)
	case *bits < 1 || *bits > 16:
		return errors.New("--bits goes from 1 to 16")
	}
	c, err := self("", slog.New(slog.DiscardHandler))
	if err != nil {
		return err
	}
	if c == nil {
		c = &hat.Config{Sound: f.Lookup("sound").Value.String(), Mic: f.Lookup("mic").Value.String(), Settings: "/boot/firmware/hat.txt"}
		_, _ = fmt.Sscan(f.Lookup("volume").Value.String(), &c.Volume)
		if _, _, err := hat.Find(*c); err != nil || c.Sound != "" || c.Mic != "" { // not the board that has settings of its own
			c.Any, c.Settings = true, ""
		}
	}
	if !*try {
		return showSound(os.Stdout, *c)
	}
	n := 0
	err = hat.Mirror(ctx, *c, time.Duration(*long)*time.Second, func() {
		fmt.Print("Speak after the beep.\n\n")
	}, func(loud float64) {
		if n++; n%4 == 0 {
			fmt.Print("\r  ", meter(loud))
		}
	}, func(x []float64) []float64 {
		x = coarse(x, *samples, *bits)
		fmt.Print("\n\nNow listen to yourself.\n\n", numbers(x, *samples))
		return x
	})
	if errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("you may not use the sound card. Put sudo in front (%w)", err)
	}
	if errors.Is(err, syscall.EBUSY) {
		return fmt.Errorf("%w. It may be the phone itself: wait until it is quiet", err)
	}
	return err
}

// fromSettings makes this command use the sound card and the volume that the services of the package use. They get these
// files from systemd. What is in the environment already counts more, and the command line counts most.
func fromSettings(files ...string) {
	for _, path := range files {
		b, err := os.ReadFile(path)
		if errors.Is(err, os.ErrPermission) {
			fmt.Fprintf(os.Stderr, "Without sudo, the settings in %s don't count here.\n\n", path)
		}
		for l := range strings.Lines(string(b)) {
			k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
			switch k {
			case "AHOY_SOUND", "AHOY_MIC", "AHOY_VOLUME":
				if _, ok := os.LookupEnv(k); !ok {
					_ = os.Setenv(k, strings.Trim(v, `"'`))
				}
			}
		}
	}
}

func showSound(w io.Writer, c hat.Config) error {
	cards, err := hat.Cards()
	if err != nil {
		return err
	}
	speaker, mic, why := hat.Find(c)
	fmt.Fprintln(w, "Sound cards")
	for _, x := range cards {
		can := []string{}
		if x.Out >= 0 {
			can = append(can, "plays")
		}
		if x.In >= 0 {
			can = append(can, "listens")
		}
		if len(can) == 0 {
			can = append(can, "only for a screen")
		}
		use := ""
		switch {
		case why != nil:
		case x.ID == speaker.ID && x.ID == mic.ID:
			use = "   <- the phone uses this one"
		case x.ID == speaker.ID:
			use = "   <- the phone plays here"
		case x.ID == mic.ID:
			use = "   <- the phone listens here"
		}
		fmt.Fprintf(w, "  %-16s %-40s %s%s\n", x.ID, x.Name, strings.Join(can, " and "), use)
	}
	if len(cards) == 0 {
		fmt.Fprintln(w, "  none. Plug in a headset or a speakerphone with a USB plug.")
	} else if why != nil {
		fmt.Fprintf(w, "\nThis isn't enough for a phone: %v.\n", why)
	}
	pads, err := hat.Keypads()
	fmt.Fprintln(w, "\nKeypads")
	for _, name := range pads {
		fmt.Fprintf(w, "  %s\n", name)
	}
	switch {
	case errors.Is(err, os.ErrPermission):
		fmt.Fprintln(w, "  you may not look at them all. Put sudo in front.")
	case len(pads) == 0:
		fmt.Fprintln(w, "  none. Any number pad with a USB plug will do.")
	}
	fmt.Fprint(w, "\nTry the sound:         ahoy sound --try\nUse another card:      ahoy sound --try --sound NAME\n")
	return nil
}

// meter draws how loud it is. Each star is 3 dB, because ears count like that.
func meter(loud float64) string {
	const most = 16
	n := 0
	if loud > 0 {
		n = max(0, min(most, most+int(20*math.Log10(loud)/3)))
	}
	return "[" + strings.Repeat("*", n) + strings.Repeat(" ", most-n) + "]"
}

// coarse makes the sound out of fewer numbers, and each of them less exact.
func coarse(x []float64, samples, bits int) []float64 {
	steps := math.Pow(2, float64(bits-1))
	for i := range x {
		// Every number stays until it's time for the next one.
		from := i * samples / media.Rate
		x[i] = x[(from*media.Rate+samples-1)/samples]
	}
	for i, v := range x {
		if bits == 1 {
			x[i] = math.Copysign(.2, v)
		} else {
			x[i] = max(-1, min(1, math.Round(v*steps)/steps))
		}
	}
	return x
}

// numbers shows what sound is to a computer.
func numbers(x []float64, samples int) string {
	loudest := 0
	for i, v := range x {
		if math.Abs(v) > math.Abs(x[loudest]) {
			loudest = i
		}
	}
	if len(x) == 0 || math.Abs(x[loudest]) < .001 {
		return "It heard nothing at all. Is there a microphone, and is it switched on? Another card: --mic NAME\n"
	}
	var some []string
	step := media.Rate / samples
	for i := max(0, loudest-5*step); i < len(x) && len(some) < 10; i += step {
		some = append(some, strconv.Itoa(int(32767*x[i])))
	}
	return fmt.Sprintf("To the computer, what you said is %d numbers. Here are ten of them, where you were loudest:\n%s\n",
		len(x)*samples/media.Rate, strings.Join(some, " "))
}
