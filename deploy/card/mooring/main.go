//go:build linux

// Command mooring looks after the networks of the box on the memory card: the Wi-Fi, and the cable to the phone adapter.
//
// The box has no screen and no keys. So when it knows no home network, it opens a Wi-Fi of its own. A grown-up joins that
// with a cell phone, picks the home Wi-Fi on Ahoy's page and types its password, and the box changes over. Ahoy decides
// when, and this program does it, because it takes rights that a server on the internet shouldn't have.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
)

func main() {
	var (
		wifi    = flag.String("wifi", "wlan0", "network `port` of the Wi-Fi")
		cable   = flag.String("cable", "eth0", "network `port` for a cable")
		dir     = flag.String("dir", "/perm/mooring", "`folder` for what is remembered")
		program = flag.String("supplicant", "/usr/lib/mooring/wpa_supplicant", "the `program` that does the Wi-Fi")
		client  = flag.String("client", "/gokrazy/dhcp", "the `program` that asks a router for an address")
		who     = flag.Int("user", 1000, "`number` of the user that may ask")
		at      = flag.String("socket", mooring.Socket, "`path` where we listen")
	)
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	out := io.Writer(os.Stderr)
	if c, err := os.OpenFile("/dev/console", os.O_WRONLY|syscall.O_NOCTTY, 0); err == nil { // a screen on the box, for whoever has one
		out = io.MultiWriter(os.Stderr, c)
	}
	run := filepath.Dir(*at)
	if err := os.MkdirAll(run, 0o755); err != nil {
		fmt.Fprintln(out, "mooring:", err)
	}

	if err := promote(); err != nil {
		fmt.Fprintln(out, "mooring:", err)
	}
	b := &berth{port: port(*cable), client: *client, file: filepath.Join(*dir, "cable"), out: out}
	air := port(*wifi)
	r := &radio{port: air, file: filepath.Join(*dir, "wifi.json"), cable: b.now, out: out, orders: make(chan order, 1)}
	r.launch = func() (*supplicant, error) {
		return start(*program, *wifi, filepath.Join(run, "wpa"), out)
	}
	r.guest = func(ctx context.Context) func() { return air.guest(ctx, *client, out) }
	r.host = func(ctx context.Context) (func(), error) { return beHost(ctx, *wifi) }

	var all sync.WaitGroup
	defer all.Wait()
	all.Go(func() { b.run(ctx) })
	all.Go(func() { drivers(ctx, air, out); r.run(ctx) })
	for ctx.Err() == nil {
		if err := listen(ctx, *at, *who, mooring.Handler(both{b, r})); err != nil && ctx.Err() == nil {
			fmt.Fprintln(out, "mooring:", err)
			pause(ctx, time.Second)
		}
	}
}

// both is what Ahoy talks to.
type both struct {
	*berth
	*radio
}

func (x both) State(context.Context) (mooring.State, error) {
	s := x.radio.now()
	s.Cable = x.berth.now()
	return s, nil
}

func (x both) Open(context.Context) error { return x.want(order{open: true}) }

func (x both) Join(_ context.Context, name, password string) error {
	return x.want(order{join: &known{Name: name, Password: password}})
}

// listen answers on a socket that only root and one user can open.
func listen(ctx context.Context, at string, user int, h http.Handler) error {
	if err := os.Remove(at); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	was := syscall.Umask(0o177)
	ln, err := net.Listen("unix", at)
	syscall.Umask(was)
	if err != nil {
		return err
	}
	defer ln.Close()
	if err := os.Chown(at, user, user); err != nil {
		return err
	}
	s := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
	defer context.AfterFunc(ctx, func() { _ = s.Close() })()
	return s.Serve(ln)
}

// modules is what a Raspberry Pi needs for its Wi-Fi, in this order. gokrazy's kernel has it as modules, and nobody else
// loads them. The first setting stops the Wi-Fi from changing to another sender by itself, and the second one leaves WPA2
// to wpa_supplicant. Raspberry Pi OS does both, against crashes and trouble with routers that offer WPA2 and WPA3.
var modules = [][2]string{
	{"brcmutil/brcmutil.ko"}, {"brcmfmac/brcmfmac.ko", "roamoff=1 feature_disable=0x282000"},
	{"brcmfmac/wcc/brcmfmac-wcc.ko"}, {"brcmfmac/cyw/brcmfmac-cyw.ko"}, {"brcmfmac/bca/brcmfmac-bca.ko"},
}

// drivers wakes up the Wi-Fi.
func drivers(ctx context.Context, wifi port, out io.Writer) {
	if err := countries(); err != nil {
		fmt.Fprintln(out, "mooring: can't read what each country allows:", err)
	}
	var u unix.Utsname
	if err := unix.Uname(&u); err != nil {
		fmt.Fprintln(out, "mooring:", err)
		return
	}
	dir := filepath.Join("/lib/modules", unix.ByteSliceToString(u.Release[:]), "kernel/drivers/net/wireless/broadcom/brcm80211")
	for _, m := range modules {
		if err := load(filepath.Join(dir, m[0]), m[1]); err != nil {
			fmt.Fprintf(out, "mooring: %s: %v\n", m[0], err)
		}
	}
	wifi.waitFor(ctx, 20*time.Second)
}

func load(file, settings string) error {
	f, err := os.Open(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil // a kernel that has it built in, or another computer
	} else if err != nil {
		return err
	}
	defer f.Close()
	if err := unix.FinitModule(int(f.Fd()), settings, 0); err != nil && !errors.Is(err, unix.EEXIST) {
		return err
	}
	return nil
}
