// Command linetest is the Phone Check: it tries out a home phone and its adapter, without any Ahoy server.
//
// It finds the adapter on the home network and sets it up. Then it plays a dial tone when somebody lifts the handset, shows
// every key, says it back in beeps, and rings the phone after 1 to 5 and hanging up, each with its own rhythm. After 0
// you hear yourself, and after 6 it ends the call, as if the other side had hung up.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/ata"
	"github.com/Fox-Hill-AI/ahoy/internal/light"
	"github.com/Fox-Hill-AI/ahoy/line"
)

func main() {
	cable := flag.String("cable", "", "network port of this computer that the adapter is plugged into, for example eth0 (Linux only)")
	addr := flag.String("net", "", "our own address and network, for example 192.168.1.20/24 (found by itself if left out)")
	store := flag.String("store", "", "file for the adapter's names and passwords (left out: adapters.json in a folder of our own)")
	about := flag.String("phone", "phone.txt", "file with what the phone needs, if there is one")
	volts := flag.Int("ring", 0, "how hard to ring the phone: 45, 50 or 55 volts, whatever the file says")
	first := flag.Bool("dial-first", false, "let the adapter play its own dial tone and collect the number, whatever the file says")
	loud := flag.Bool("v", false, "show all details in the window")
	flag.Parse()
	typed := lines(os.Stdin)
	if err := run(typed, *cable, *addr, *store, *about, *volts, *first, *loud); err != nil {
		fmt.Fprintln(os.Stderr, "\nThe phone check has stopped:", err)
		switch {
		case inUse(err):
			fmt.Fprintln(os.Stderr, "Another program on this computer is in the way. Is the phone check still open in another window? Close that one and start again. If there is none, restart the computer.")
		case errors.Is(err, ata.ErrMoved):
			fmt.Fprintln(os.Stderr, "Open the phone check again, then unplug the adapter's power and plug it back in.")
		}
		if runtime.GOOS == "windows" { // started with a double click, the window would close at once
			fmt.Fprintln(os.Stderr, "Press Enter to close this window.")
			<-typed
		}
		os.Exit(1)
	}
}

// inUse tells whether another program already listens where we want to. Windows has its own numbers for that.
func inUse(err error) bool {
	var no syscall.Errno
	return errors.Is(err, syscall.EADDRINUSE) || errors.As(err, &no) && runtime.GOOS == "windows" && (no == 10048 || no == 10013)
}

// ownFolder is where our files are. A person may start this program from anywhere, and the adapter's new password must
// still be there the next time.
func ownFolder() string {
	if _, err := os.Stat("adapters.json"); err == nil || runtime.GOOS == "linux" {
		return "."
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "."
	}
	dir = filepath.Join(dir, "Ahoy")
	if os.MkdirAll(dir, 0o700) != nil {
		return "."
	}
	return dir
}

// details gives where the log goes: into a file, so that a person sees only plain words in the window.
func details(dir string) io.Writer {
	p := filepath.Join(dir, "phone-check-log.txt")
	how := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if i, err := os.Stat(p); err == nil && i.Size() > 1<<20 {
		how |= os.O_TRUNC
	}
	f, err := os.OpenFile(p, how, 0o600)
	if err != nil {
		return io.Discard
	}
	return f
}

func run(typed <-chan string, cable, addr, storePath, about string, volts int, first, loud bool) error {
	level, out, dir := slog.LevelInfo, io.Writer(os.Stdout), ownFolder()
	if loud {
		level = slog.LevelDebug
	} else if cable == "" {
		out = details(dir)
	}
	log := slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: level}))
	if storePath == "" {
		storePath = filepath.Join(dir, "adapters.json")
	}
	store, err := ata.OpenStore(storePath)
	if err != nil {
		return err
	}
	phone, err := ata.ReadPhone(about)
	if err != nil {
		log.Warn("a line in the file about the phone is left out", "err", err)
		fmt.Println("\nWe left out what we don't understand.", err)
	}
	if volts != 0 {
		phone.RingVolts = volts
	}
	phone.DialFirst = phone.DialFirst || first
	log.Info("the phone", "ring", phone.RingVolts, "dial first", phone.DialFirst)
	if addr == "" && cable != "" {
		addr = "10.77.0.1/24"
	}
	own, err := netip.ParsePrefix(addr)
	if addr == "" {
		own, err = ownAddress(typed)
	}
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM) // the second one is also a closed window
	defer stop()
	sip := netip.AddrPortFrom(own.Addr(), 5060)
	light.Show(light.Starting)
	ends := make(chan error, 2)
	conf := ata.Config{Listen: sip, Store: store, Log: log}
	link := &ata.Cable{Interface: cable, Net: own, SIP: sip, Store: store, Phone: phone, Log: log,
		Zone: func() *time.Location { return time.Local },
		Trouble: func(why string) {
			if why != "" {
				light.Show(light.Trouble)
			} else {
				light.Show(light.Starting)
			}
		}}
	if cable != "" {
		box := ata.New(conf)
		link.Where = box.Where
		go func() { ends <- box.Run(ctx, func(l line.Line) { go try(l, os.Stdout, loud) }) }()
		go func() { ends <- link.Serve(ctx) }()
		fmt.Println("Plug in the adapter's power now. It should show up here within two minutes. Stop with Ctrl-C.")
	} else {
		web, err := net.Listen("tcp4", netip.AddrPortFrom(own.Addr(), 80).String())
		if err != nil { // another program has it. The adapter can ask at any other
			if web, err = net.Listen("tcp4", netip.AddrPortFrom(own.Addr(), 0).String()); err != nil {
				return err
			}
		}
		conf.Settings = "http://" + strings.TrimSuffix(web.Addr().String(), ":80") + "/"
		box := ata.New(conf)
		link.Where = box.Where
		settings := link.Settings()
		srv := &http.Server{Handler: settings, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second,
			ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelDebug)}
		context.AfterFunc(ctx, func() { srv.Close() })
		ready := make(chan struct{})
		var once sync.Once
		go func() {
			ends <- box.Run(ctx, func(l line.Line) {
				once.Do(func() { close(ready) })
				go try(l, os.Stdout, loud)
			})
		}()
		go func() {
			err := srv.Serve(web)
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			ends <- err
		}()
		fmt.Printf(welcome, own.Addr())
		h := helper{find: settings.Find, install: settings.Install, out: os.Stdout, ready: ready, every: 10 * time.Second, patience: 5 * time.Minute, file: storePath}
		go h.run(ctx, typed)
	}
	err = <-ends
	if ctx.Err() != nil {
		<-ends // the phone has stopped ringing by then
		return nil
	}
	return err
}

const welcome = `
Phone check. This computer is %s. Keep this window open.

 1. Plug the phone into the narrow socket of the adapter.
 2. Plug the adapter into your router with its network cable.
 3. Plug in the adapter's power. Use the plug that came with it.

If Windows asks, allow this program on private networks. Your network has to be a "Private network" in Windows too.
A new adapter needs a few minutes. We look for it now. To stop, close this window.

`

// lines gives what somebody types, line by line.
func lines(in io.Reader) <-chan string {
	c := make(chan string)
	go func() {
		defer close(c)
		for s := bufio.NewScanner(in); s.Scan(); {
			c <- strings.TrimSpace(s.Text())
		}
	}()
	return c
}

// ownAddress finds the address of this computer in the home network, and asks if there is more than one candidate: a VPN
// or a virtual machine has addresses too, and the adapter can't reach those.
func ownAddress(typed <-chan string) (netip.Prefix, error) {
	var best netip.Addr // the one towards the internet. Nothing is sent to find it
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		best = c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
		c.Close()
	}
	ifs, err := net.Interfaces()
	if err != nil {
		return netip.Prefix{}, err
	}
	var found []choice
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			p, err := netip.ParsePrefix(a.String())
			if err != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() > 30 {
				continue
			}
			c := choice{i.Name, p}
			if p.Addr() == best {
				found = append([]choice{c}, found...)
			} else {
				found = append(found, c)
			}
		}
	}
	return choose(found, typed, os.Stdout)
}

type choice struct {
	name string
	net  netip.Prefix
}

func choose(found []choice, typed <-chan string, out io.Writer) (netip.Prefix, error) {
	switch len(found) {
	case 0:
		return netip.Prefix{}, errors.New("this computer is not on a home network. Connect it to the router that the adapter is plugged into. If a VPN is on, turn it off")
	case 1:
		return found[0].net, nil
	}
	fmt.Fprintln(out, "This computer has more than one address. Which one is on the router that the adapter is plugged into?")
	for i, c := range found {
		fmt.Fprintf(out, " %d  %-18s %s\n", i+1, c.net.Addr(), c.name)
	}
	fmt.Fprint(out, "Type its number and press Enter. Enter alone takes 1: ")
	for s := range typed {
		if s == "" {
			return found[0].net, nil
		}
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(found) {
			return found[n-1].net, nil
		}
		fmt.Fprintf(out, "A number from 1 to %d, please: ", len(found))
	}
	return found[0].net, nil
}

// try answers the phone. With loud, it also shows how loud the microphone is.
func try(l line.Line, out io.Writer, loud bool) {
	say := func(s string) { fmt.Fprintf(out, "%s  %s\n", time.Now().Format("15:04:05"), s) }
	audio := l.Audio()
	var level float64
	frames := 0
	next := 0     // the ring that was asked for with 1 to 5
	echo := false // after 0
	ended := false
	var ring, quiet, over *time.Timer
	calm := func() { // forget what was planned for the last call
		for _, t := range []*time.Timer{ring, quiet, over} {
			if t != nil {
				t.Stop()
			}
		}
	}
	defer calm()
	was := line.Kind("")
	for {
		select {
		case b := <-audio:
			for _, u := range b {
				level = math.Max(level, math.Abs(float64(linear(u))))
			}
			if echo {
				l.Talk(b)
			}
			if frames++; frames%100 == 0 {
				if loud {
					say(fmt.Sprintf("the loudest sound in the last 2 seconds was %.0f%%", level/327.68))
				}
				level = 0
			}
		case e, ok := <-l.Events():
			if !ok {
				return
			}
			switch e.Kind {
			case line.Lost:
				light.Show(light.Trouble)
			case line.Ringing:
				light.Show(light.Ringing)
			default:
				light.Show(light.Ready)
			}
			switch e.Kind {
			case line.Lift, line.Answer:
				calm()
				next, echo, ended = 0, false, false
				if e.Kind == line.Lift {
					say("The handset is up. Press a key.")
					l.Play(dialTone(20 * time.Second))
				} else {
					say("You picked up. You hear three beeps.")
					l.Play(beeps(3))
				}
			case line.Digit:
				l.Flush()
				echo = e.Digit == '0'
				n := int(e.Digit - '0')
				switch {
				case n == 0:
					n = 10
					say("You pressed 0. After ten beeps you hear yourself.")
				case n >= 1 && n <= 5:
					next = n
					say(fmt.Sprintf("You pressed %d. Hang up now, and the phone rings.", n))
				case n == 6:
					next = 0
					say("You pressed 6. We end the call in a few seconds, on purpose.")
					if x, ok := l.(interface{ Release() }); ok {
						ended = true
						over = time.AfterFunc(4*time.Second, x.Release)
					}
				default:
					say(fmt.Sprintf("You pressed %c.", e.Digit))
				}
				if n >= 1 && n <= 10 {
					l.Play(beeps(n))
				}
			case line.Hang:
				calm()
				echo = false
				switch n := next; {
				case ended:
					say("The call is over. If the handset is still up, put it down.")
				case n == 0:
					say("The handset is down.")
				default:
					say("The handset is down. The phone rings in two seconds.")
					ring = time.AfterFunc(2*time.Second, func() { l.Ring(line.Caller{Name: fmt.Sprintf("Pattern %d", n), Number: "2469", Pattern: n}) })
					quiet = time.AfterFunc(22*time.Second, func() { l.StopRing(); light.Show(light.Ready) })
				}
				next, ended = 0, false
			case line.Ringing:
				say("The phone is ringing.")
			case line.RingFailed:
				if e.Why == "busy" {
					say("The phone can't ring, because the handset is up.")
				} else {
					say("The phone can't ring. The adapter doesn't answer.")
				}
			case line.Flash:
				say("A short tap on the hook.")
			case line.Lost:
				calm()
				say("The adapter is gone. Check its power and its network cable.")
			case line.Ready:
				if was != "" {
					say("The adapter is back.")
				}
			}
			was = e.Kind
		}
	}
}
