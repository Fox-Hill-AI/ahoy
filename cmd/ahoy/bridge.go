package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/ata"
	"github.com/Fox-Hill-AI/ahoy/internal/bridge"
	"github.com/Fox-Hill-AI/ahoy/internal/hat"
	"github.com/Fox-Hill-AI/ahoy/internal/light"
	"github.com/Fox-Hill-AI/ahoy/internal/media"
	"github.com/Fox-Hill-AI/ahoy/line/simline"
)

func runBridge(ctx context.Context, args []string) error {
	f := newFlags("bridge", "Makes this computer an Ahoy phone, or an old telephone on a phone adapter, a small box with a\nphone socket. A new phone reads out six numbers when you pick it up. A captain types them in\nthe Helm.")
	dir := f.data()
	at := f.String("server", "", "the `address` of your Ahoy server, such as https://ahoy.example.com")
	name := f.String("name", "Home phone", "what a new telephone is called in the Helm")
	cable := f.String("cable", "", "the network `port` of this computer that the adapter is plugged into, such as eth0. It then sets the adapter up by itself (Linux). Leave it out when the adapter is on your home network")
	own := f.String("net", "", "our own `address` towards the adapter (default 10.77.0.1/24 on a cable, otherwise the address of this computer)")
	card := f.String("card", "", "a `folder` with ahoy.txt and phone.txt, settings that a person can change with any computer")
	self := f.self()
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
	if *card != "" && *at == "" {
		where, err := serverOn(filepath.Join(*card, "ahoy.txt"))
		if err != nil {
			log.Warn("can't read the settings on the card", "error", err)
		}
		*at = where
	}
	if *at == "" {
		if !*pretend {
			log.Warn("nobody has said where your Ahoy server is, so it must be on this computer. Say it with --server, or in ahoy.txt on the memory card")
		}
		*at = "http://localhost:8080"
	}
	is, err := self(*card, log)
	if err != nil {
		return err
	}
	if is != nil && (*pretend || *cable != "") {
		return errors.New("--phone and --hat go with neither --cable nor --pretend")
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	front := &front{}
	var top *hat.Hat
	if is != nil {
		top = front.hat(*is)
	}
	b, err := bridge.New(ctx, bridge.Config{Server: *at, Dir: *dir, Name: *name, App: "Ahoy Bridge " + version, Log: log, Show: front.sign, Media: media.Config{Loopback: *pretend}})
	if err != nil {
		return err
	}
	if *pretend {
		p := simline.New("pretend")
		go func() {
			defer stop()
			play(ctx, p, os.Stdin, os.Stdout)
		}()
		return b.Run(ctx, simline.Phones{p})
	}

	if top != nil {
		return b.Run(ctx, top)
	}

	// A phone adapter: the box is its telephone exchange, and gives it its settings.
	if *own == "" && *cable != "" {
		*own = "10.77.0.1/24"
	}
	var us netip.Prefix
	if *own != "" {
		us, err = netip.ParsePrefix(*own)
	} else {
		us, err = home()
	}
	if err != nil {
		return fmt.Errorf("--net: %w", err)
	}
	adapters, err := ata.OpenStore(filepath.Join(*dir, "adapters.json"))
	if err != nil {
		return err
	}
	phone, err := ata.ReadPhone(filepath.Join(*card, "phone.txt"))
	if err != nil {
		log.Warn("left out a line about the phone", "error", err)
	}
	sip := netip.AddrPortFrom(us.Addr(), 5060)
	conf := ata.Config{Listen: sip, Store: adapters, Log: log}
	if *cable == "" { // a new adapter asks around at home for its settings
		conf.Settings = "http://" + us.Addr().String() + "/"
	}
	lines := ata.New(conf)
	link := &ata.Cable{Interface: *cable, Net: us, SIP: sip, Store: adapters, Phone: phone, Log: log, Trouble: front.cable,
		Where: lines.Where, Zone: func() *time.Location { return time.Local }}
	if *cable == "" {
		log.Info("a new adapter comes by itself in a few minutes. If it doesn't, open its own settings page and give it this address as its Config Server Path", "address", us.Addr())
	}
	served := make(chan error, 1)
	go func() {
		defer stop()
		served <- link.Serve(ctx)
	}()
	err = b.Run(ctx, lines) // it also ends when this computer has got another address. Then somebody has to start us again
	stop()
	if e := <-served; err == nil && !errors.Is(e, context.Canceled) {
		err = e
	}
	return err
}

// front is the light on the box.
type front struct {
	mu      sync.Mutex
	last    bridge.Sign
	trouble bool // the cable goes to the wrong place
	other   *hat.Hat
}

// self are the settings of a computer that is a telephone itself. What it gives back tells them once they are read, and
// nil when this computer isn't one.
func (f flags) self() func(card string, log *slog.Logger) (*hat.Config, error) {
	board := f.Bool("hat", false, "this is a Raspberry Pi with a ReSpeaker 2-Mics Pi HAT, version 2.0: its button calls, answers and hangs up, and so does a USB number pad, so it needs no old telephone")
	computer := f.Bool("phone", false, "this computer is a phone itself, with a headset, a speakerphone or whatever sound card it has, and a USB number pad to dial (Linux)")
	sound := f.String("sound", "", "with --phone or --hat: the `name` of the sound card to use. ahoy sound shows them all")
	mic := f.String("mic", "", "with --phone or --hat: the `name` of another sound card for the microphone")
	volume := f.Int("volume", 0, "with --phone or --hat: how loud, `from 1 to 10`. Without it, 6, or what hat.txt on the memory card says")
	button := f.Int("button", 0, "with --phone: the GPIO `number` of a button on a Raspberry Pi, such as 17. It calls, answers and hangs up. Its other leg goes to ground")
	return func(card string, log *slog.Logger) (*hat.Config, error) {
		c := hat.Config{Sound: *sound, Mic: *mic, Any: *computer, Volume: *volume, Button: *button, Log: log}
		if card != "" {
			c.Settings = filepath.Join(card, "hat.txt")
		}
		switch {
		case *board && *computer:
			return nil, errors.New("--hat is for the sound board, and --phone for any other sound card. Choose one")
		case *volume < 0 || *volume > 10:
			return nil, errors.New("--volume goes from 1 to 10")
		case *board && *button != 0:
			return nil, errors.New("the board has its own button. Leave out --button, or use --phone")
		case !*board && !*computer:
			return nil, nil
		}
		return &c, nil
	}
}

// hat is this computer as a telephone. A board on top has lights of its own.
func (f *front) hat(c hat.Config) *hat.Hat {
	f.other = hat.New(c)
	return f.other
}

func (f *front) sign(s bridge.Sign) { f.show(func() { f.last = s }) }

func (f *front) cable(why string) { f.show(func() { f.trouble = why != "" }) }

func (f *front) show(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
	is := light.Starting
	switch {
	case f.trouble || f.last == bridge.Trouble:
		is = light.Trouble
	case f.last == bridge.Ready:
		is = light.Ready
	case f.last == bridge.Ringing:
		is = light.Ringing
	}
	if f.other != nil { // the board has its own lights, and shows by itself when it rings
		switch is {
		case light.Trouble:
			f.other.Show(hat.Trouble)
		case light.Starting:
			f.other.Show(hat.Starting)
		default:
			f.other.Show(hat.Ready)
		}
		return
	}
	_ = light.Show(is) // a box without a light works just as well
}

// serverOn reads the address from a text file that somebody filled in on any
// kind of computer. It is a line like: server = https://ahoy.example.com
func serverOn(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for l := range strings.Lines(strings.TrimPrefix(string(b), "\ufeff")) {
		if k, v, ok := strings.Cut(l, "="); ok && strings.EqualFold(strings.TrimSpace(k), "server") {
			v = strings.TrimSpace(v)
			if v != "" && !strings.Contains(v, "://") {
				v = "https://" + v
			}
			return v, nil
		}
	}
	return "", nil
}

// home is the address of this computer in the home network.
func home() (netip.Prefix, error) {
	c, err := net.Dial("udp4", "192.0.2.1:9") // nothing is sent to find it
	if err != nil {
		return netip.Prefix{}, errors.New("this computer is on no network")
	}
	ip := c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
	_ = c.Close()
	all, _ := net.InterfaceAddrs()
	for _, a := range all {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr() == ip {
			return p, nil
		}
	}
	return netip.PrefixFrom(ip, 24), nil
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
