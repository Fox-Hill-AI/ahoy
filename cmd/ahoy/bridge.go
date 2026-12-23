package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line"
	"github.com/Fox-Hill-AI/ahoy/line/simline"
)

func runBridge(ctx context.Context, args []string) error {
	f := newFlags("bridge", "Makes an old telephone an Ahoy phone. Lift the handset of a new one and it reads out\nsix numbers. A captain types them in the Helm.")
	dir := f.data()
	at := f.String("server", "http://localhost:8080", "the `address` of your Ahoy server, such as https://ahoy.example.com")
	name := f.String("name", "Home phone", "what a new telephone is called in the Helm")
	pretend := f.Bool("pretend", false, "no telephone at all: lift, dial and hang up by typing, to try things out")
	debug := f.Bool("debug", false, "say more in the log")
	if err := f.parse(args); err != nil {
		return err
	}
	if f.NArg() > 0 {
		return fmt.Errorf("%q is not a setting", f.Arg(0))
	}
	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	if !*pretend {
		return errors.New("this version has no support for a telephone adapter yet. Try --pretend")
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	b, err := bridge.New(ctx, bridge.Config{Server: *at, Dir: *dir, Name: *name, App: "Ahoy Bridge " + version, Log: log, Media: media.Config{Loopback: *pretend}})
	if err != nil {
		return err
	}
	p := simline.New("pretend")
	go func() {
		defer stop()
		play(ctx, p, os.Stdin, os.Stdout)
	}()
	var phones line.Provider = simline.Phones{p}
	return b.Run(ctx, phones)
}

const howToPlay = `A pretend telephone. Type one of these and press Enter:

  lift         take the handset up
  3 or 911     dial
  hang         put the handset down
  talk 600     hum a tone of 600 Hz into it (talk 0 stops)
  hear 600     how much of what comes out of it is that tone, in percent
  loud         the loudest it was in the last two seconds, in percent
  quit

`

// play lets somebody at a keyboard be the person at a telephone.
func play(ctx context.Context, p *simline.Phone, in io.Reader, out io.Writer) {
	fmt.Fprint(out, howToPlay)
	go func() {
		rang := false
		for ctx.Err() == nil {
			c, on := p.Bell()
			if on && !rang {
				fmt.Fprintln(out, "ring ring:", c.Name)
			}
			if !on && rang {
				fmt.Fprintln(out, "the bell is quiet")
			}
			rang = on
			time.Sleep(50 * time.Millisecond)
		}
	}()
	words := make(chan string)
	go func() {
		defer close(words)
		var b [1]byte
		w := ""
		for {
			if _, err := in.Read(b[:]); err != nil {
				return
			}
			if b[0] != '\n' {
				w += string(b[:])
				continue
			}
			words <- strings.ToLower(strings.TrimSpace(w))
			w = ""
		}
	}()
	for {
		var w string
		var ok bool
		select {
		case <-ctx.Done():
			return
		case w, ok = <-words:
		}
		what, n, _ := strings.Cut(w, " ")
		hz, _ := strconv.ParseFloat(strings.TrimSpace(n), 64)
		switch {
		case !ok || what == "quit":
			return
		case what == "lift":
			p.Lift()
		case what == "hang":
			p.Hang()
		case what == "talk":
			if hz <= 0 {
				p.Say(nil)
			} else {
				p.Say(media.Tone(1000, .3, hz))
			}
		case what == "hear":
			fmt.Fprintf(out, "heard %.0f%%\n", 100*media.Share(p.Heard(500*time.Millisecond), hz))
		case what == "loud":
			most := 0
			for _, b := range p.Heard(2 * time.Second) {
				most = max(most, int(media.Decode(b)), -int(media.Decode(b)))
			}
			fmt.Fprintf(out, "loud %d%%\n", most*100/32124)
		case strings.Trim(w, "0123456789*#") == "" && w != "":
			p.Dial(w)
		case w != "":
			fmt.Fprint(out, howToPlay)
		}
	}
}
