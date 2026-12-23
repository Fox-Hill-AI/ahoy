// Command linetest tries out an old home phone and its adapter, without any Ahoy server.
//
// It plays a dial tone when you lift the handset, shows every digit you dial, says it back in beeps, and rings the
// phone after you dialed 1 to 5 and hung up, each with its own ringing pattern. After 0 you hear yourself.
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
	"net/netip"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/ata"
	"github.com/Fox-Hill-AI/ahoy/internal/light"
	"github.com/Fox-Hill-AI/ahoy/line"
)

func main() {
	cable := flag.String("cable", "", "network port of this computer that the adapter is plugged into, for example eth0 (Linux only)")
	addr := flag.String("net", "", "our own address and network, for example 192.168.1.20/24 (found by itself if left out)")
	store := flag.String("store", "adapters.json", "file for the adapter's names and passwords")
	about := flag.String("phone", "phone.txt", "file with what the phone needs, it is made if there is none")
	volts := flag.Int("ring", 0, "how hard to ring the bell: 45, 50 or 55 volts, whatever the file says")
	first := flag.Bool("dial-first", false, "let the adapter play its own dial tone and collect the number, whatever the file says")
	loud := flag.Bool("v", false, "show more")
	flag.Parse()
	if err := run(*cable, *addr, *store, *about, *volts, *first, *loud); err != nil {
		fmt.Fprintln(os.Stderr, "linetest:", err)
		if inUse(err) {
			fmt.Fprintln(os.Stderr, "Another program on this computer is in the way. Is the line test still open in another window? Close that one and start again.")
		}
		if runtime.GOOS == "windows" { // started with a double click, the window would close at once
			fmt.Fprintln(os.Stderr, "Press Enter to close.")
			fmt.Scanln()
		}
		os.Exit(1)
	}
}

// inUse tells whether another program already listens where we want to. Windows has its own number for that.
func inUse(err error) bool {
	var no syscall.Errno
	return errors.Is(err, syscall.EADDRINUSE) || errors.As(err, &no) && runtime.GOOS == "windows" && no == 10048
}

func run(cable, addr, storePath, about string, volts int, first, loud bool) error {
	level := slog.LevelInfo
	if loud {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	store, err := ata.OpenStore(storePath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(about); errors.Is(err, os.ErrNotExist) {
		os.WriteFile(about, ata.PhoneFile, 0o644) // only a help: without it the phone is an ordinary one
	}
	phone, err := ata.ReadPhone(about)
	if err != nil {
		log.Warn("a line in the file about the phone is left out", "err", err)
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
		own, err = ownAddress()
	}
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	sip := netip.AddrPortFrom(own.Addr(), 5060)
	box := ata.New(ata.Config{Listen: sip, Store: store, Log: log})
	link := &ata.Cable{Interface: cable, Net: own, SIP: sip, Store: store, Phone: phone, Log: log,
		Trouble: func(why string) {
			if why != "" {
				light.Show(light.Trouble)
			} else {
				light.Show(light.Starting)
			}
		}}
	light.Show(light.Starting)
	ends := make(chan error, 2)
	go func() { ends <- box.Run(ctx, func(l line.Line) { go try(l) }) }()
	go func() { ends <- link.Serve(ctx) }()
	if cable == "" {
		fmt.Printf(byHand, own.Addr())
	} else {
		fmt.Println("Plug in the adapter's power now. It should show up here within two minutes. Stop with Ctrl-C.")
	}
	err = <-ends
	if ctx.Err() != nil {
		<-ends
		return nil
	}
	return err
}

const byHand = `
Line test. This computer is %[1]s. Keep this window open.

 1. Plug the old phone into the adapter's phone socket, the adapter into your router, and then its power.
 2. Find the adapter's address: with a touch-tone phone, lift the handset and dial *** 02. If the phone is silent or has
    a dial, look in your router. A new adapter may switch its phone socket on only after step 5.
 3. Open that address in a browser. If no page comes, put https:// in front. The browser may warn you about the page:
    the adapter made its own certificate, so go on. The name is admin, the password is on the sticker.
 4. Open Maintenance, Upgrade, Config File. Under "Configure via Network", set "Config Upgrade Via" to HTTP and
    "Config Server Path" to %[1]s
 5. Save, apply, and restart the adapter. It then fetches everything else from here, and "ready" appears below.

If "ready" doesn't come within two minutes: this network has to be a "Private network" in the settings of Windows, and
if Windows asks, allow this program on private networks. Then restart the adapter.
If the bell is weak, or your digits don't show up here, change phone.txt next to this program, close this window and
start the program again. Then restart the adapter.
The adapter's web password changes with this. The new one is in adapters.json, next to this program too.
Stop with Ctrl-C.

`

// ownAddress finds the address of this computer in the home network, and asks if there is more than one candidate: a VPN
// or a virtual machine has addresses too, and the adapter can't reach those.
func ownAddress() (netip.Prefix, error) {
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
	return choose(found, os.Stdin, os.Stdout)
}

type choice struct {
	name string
	net  netip.Prefix
}

func choose(found []choice, in io.Reader, out io.Writer) (netip.Prefix, error) {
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
	lines := bufio.NewScanner(in)
	for lines.Scan() {
		s := strings.TrimSpace(lines.Text())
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

func try(l line.Line) {
	next := 0
	echo := false
	say := func(s string, a ...any) {
		fmt.Printf("%s  %s\n", time.Now().Format("15:04:05.0"), fmt.Sprintf(s, a...))
	}
	audio := l.Audio()
	var level float64
	frames := 0
	var ring, quiet *time.Timer
	calm := func() { // forget a ring that is planned or going on
		if ring != nil {
			ring.Stop()
			quiet.Stop()
		}
	}
	defer calm()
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
				say("loudest sound in the last 2 seconds: %.0f%%", level/327.68)
				level = 0
			}
		case e, ok := <-l.Events():
			if !ok {
				return
			}
			switch e.Kind {
			case line.Lost:
				calm()
				light.Show(light.Trouble)
			case line.Ringing:
				light.Show(light.Ringing)
			default:
				light.Show(light.Ready)
			}
			switch e.Kind {
			case line.Lift:
				calm()
				say("handset up: dial something")
				l.Play(dialTone(20 * time.Second))
			case line.Answer:
				calm()
				say("answered")
				l.Play(beeps(3))
			case line.Digit:
				l.Flush()
				say("digit %c", e.Digit)
				echo = e.Digit == '0'
				if n := int(e.Digit - '0'); n >= 0 && n <= 9 {
					if n == 0 {
						say("you hear yourself now")
						n = 10
					} else if n <= 5 {
						next = n
					}
					l.Play(beeps(n))
				}
			case line.Hang:
				say("handset down")
				echo = false
				if next > 0 {
					n := next
					next = 0
					calm()
					ring = time.AfterFunc(2*time.Second, func() { l.Ring(line.Caller{Name: fmt.Sprintf("Pattern %d", n), Number: "2469", Pattern: n}) })
					quiet = time.AfterFunc(22*time.Second, func() { l.StopRing(); light.Show(light.Ready) })
				}
			default:
				say("%s %s", e.Kind, e.Why)
			}
		}
	}
}
