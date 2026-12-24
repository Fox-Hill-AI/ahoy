//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Fox-Hill-AI/ahoy/internal/dhcp"
	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
)

/* ---------- what the kernel knows about a network port ---------- */

// port is a network port of this computer, by its name.
type port string

func (p port) there() bool { _, err := net.InterfaceByName(string(p)); return err == nil }

// waitFor waits until a network port has come up. Some hang on USB, and the driver of the Wi-Fi takes a few seconds.
func (p port) waitFor(ctx context.Context, most time.Duration) bool {
	for end := time.Now().Add(most); ctx.Err() == nil; pause(ctx, 200*time.Millisecond) {
		if p.there() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
	return false
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// ask4 is one of the old requests about IPv4 on a network port.
func (p port) ask4(what uint, change func(*unix.Ifreq) error) error {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd) //nolint:errcheck
	r, err := unix.NewIfreq(string(p))
	if err != nil {
		return err
	}
	if err := change(r); err != nil {
		return err
	}
	return unix.IoctlIfreq(fd, what, r)
}

// up switches a network port on. Before that, nobody can see whether something is plugged in.
func (p port) up() error {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd) //nolint:errcheck
	r, err := unix.NewIfreq(string(p))
	if err != nil {
		return err
	}
	if err := unix.IoctlIfreq(fd, unix.SIOCGIFFLAGS, r); err != nil {
		return err
	}
	r.SetUint16(r.Uint16() | unix.IFF_UP)
	return unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, r)
}

// give gives a port one address and takes away all others.
func (p port) give(to netip.Prefix) error {
	if err := p.bare(to); err != nil {
		return err
	}
	if len(p.addresses()) > 0 {
		return nil // it has it already
	}
	ip := to.Addr().As4()
	if err := p.ask4(unix.SIOCSIFADDR, func(r *unix.Ifreq) error { return r.SetInet4Addr(ip[:]) }); err != nil {
		return fmt.Errorf("%s: %w", p, err)
	}
	if err := p.ask4(unix.SIOCSIFNETMASK, func(r *unix.Ifreq) error { return r.SetInet4Addr(net.CIDRMask(to.Bits(), 32)) }); err != nil {
		return fmt.Errorf("%s: %w", p, err)
	}
	return nil
}

// addresses are the port's own.
func (p port) addresses() []netip.Prefix {
	ifc, err := net.InterfaceByName(string(p))
	if err != nil {
		return nil
	}
	all, _ := ifc.Addrs()
	var list []netip.Prefix
	for _, a := range all {
		if a, err := netip.ParsePrefix(a.String()); err == nil && a.Addr().Is4() && !a.Addr().IsLinkLocalUnicast() {
			list = append(list, a)
		}
	}
	return list
}

// bare takes away all addresses of a port but one. The routes that need them go too.
func (p port) bare(but netip.Prefix) error {
	ifc, err := net.InterfaceByName(string(p))
	if err != nil {
		return err
	}
	for _, a := range p.addresses() {
		if a != but {
			err = errors.Join(err, remove(ifc.Index, a))
		}
	}
	return err
}

// promote makes the kernel keep the other addresses of a port when it forgets the first one. Without this, all those in the
// same network go with it, and the routes too.
func promote() error {
	return os.WriteFile("/proc/sys/net/ipv4/conf/all/promote_secondaries", []byte("1"), 0o644)
}

// remove asks the kernel to forget an address, RTM_DELADDR in rtnetlink(7).
func remove(index int, a netip.Prefix) error {
	ip := a.Addr().As4()
	m := []byte{unix.AF_INET, byte(a.Bits()), 0, 0} // ifaddrmsg
	m = binary.NativeEndian.AppendUint32(m, uint32(index))
	if _, err := tell(unix.NETLINK_ROUTE, unix.RTM_DELADDR, append(m, attr(unix.IFA_LOCAL, ip[:])...)); err != nil {
		return fmt.Errorf("can't remove %v: %w", a, err)
	}
	return nil
}

// steady stops the Wi-Fi from sleeping between two packets, which would delay a ring or a voice.
func (p port) steady() error {
	ifc, err := net.InterfaceByName(string(p))
	if err != nil {
		return err
	}
	n := binary.NativeEndian
	return wireless(unix.NL80211_CMD_SET_POWER_SAVE, attr(unix.NL80211_ATTR_IFINDEX, n.AppendUint32(nil, uint32(ifc.Index))),
		attr(unix.NL80211_ATTR_PS_STATE, n.AppendUint32(nil, unix.NL80211_PS_DISABLED)))
}

// countries makes the kernel read what each country allows. It has looked for that once, before the card was there.
func countries() error { return wireless(unix.NL80211_CMD_RELOAD_REGDB) }

// wireless is a wish for the part of the kernel that does Wi-Fi.
func wireless(command byte, attrs ...[]byte) error {
	const controller, whoIs = 16, 3 // GENL_ID_CTRL and CTRL_CMD_GETFAMILY
	const familyID, familyName = 1, 2
	a, err := tell(unix.NETLINK_GENERIC, controller, append([]byte{whoIs, 1, 0, 0}, attr(familyName, []byte("nl80211\x00"))...))
	if err != nil {
		return err
	}
	for a = a[min(4, len(a)):]; len(a) >= 4; {
		size, kind := int(binary.NativeEndian.Uint16(a)), binary.NativeEndian.Uint16(a[2:])
		if size < 4 || size > len(a) {
			break
		}
		if kind == familyID && size == 6 {
			_, err := tell(unix.NETLINK_GENERIC, binary.NativeEndian.Uint16(a[4:]), append([]byte{command, 0, 0, 0}, bytes.Join(attrs, nil)...))
			return err
		}
		a = a[min((size+3)&^3, len(a)):]
	}
	return errors.New("this kernel has no Wi-Fi")
}

// attr is one thing in a message to the kernel.
func attr(kind uint16, value []byte) []byte {
	b := binary.NativeEndian.AppendUint16(nil, uint16(4+len(value)))
	b = append(binary.NativeEndian.AppendUint16(b, kind), value...)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// tell sends the kernel one message of netlink(7), and returns what it answers, without its head.
func tell(part int, kind uint16, body []byte) ([]byte, error) {
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC, part)
	if err != nil {
		return nil, err
	}
	defer unix.Close(fd) //nolint:errcheck
	const head = 16
	n := binary.NativeEndian
	m := n.AppendUint32(nil, uint32(head+len(body)))
	m = n.AppendUint16(m, kind)
	m = n.AppendUint16(m, unix.NLM_F_REQUEST|unix.NLM_F_ACK)
	m = n.AppendUint32(m, 1) // number of this message
	m = n.AppendUint32(m, 0) // from us
	if err := unix.Sendto(fd, append(m, body...), 0, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
		return nil, err
	}
	var said []byte
	b := make([]byte, 64<<10)
	for {
		k, _, err := unix.Recvfrom(fd, b, 0)
		if err != nil {
			return nil, err
		}
		for r := b[:k]; len(r) >= head; {
			size := int(n.Uint32(r))
			if size < head || size > len(r) {
				return nil, errors.New("the kernel says something strange")
			}
			if n.Uint16(r[4:]) == unix.NLMSG_ERROR { // also the sign that all is well
				if size < head+4 {
					return nil, errors.New("the kernel says something strange")
				}
				if e := int32(n.Uint32(r[head:])); e != 0 {
					return nil, syscall.Errno(-e)
				}
				return said, nil
			}
			said = append(said, r[head:size]...)
			r = r[min((size+3)&^3, len(r)):]
		}
	}
}

/* ---------- an address from the router ---------- */

// guest keeps gokrazy's DHCP client running on a port. It ends when it hears nothing for a few seconds, so it is started
// again and again. While there is nobody at the other end it isn't: then it could be in the middle of waiting for an
// answer when the router comes back. It also writes down who knows the names of the internet.
func (p port) guest(ctx context.Context, program string, out io.Writer) (leave func()) {
	var done sync.WaitGroup
	ctx, stop := context.WithCancel(ctx)
	done.Go(func() {
		for ctx.Err() == nil {
			c := exec.CommandContext(ctx, program, "-interface="+string(p))
			c.Stdout, c.Stderr = out, out
			c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
			if err := c.Run(); ctx.Err() == nil {
				fmt.Fprintf(out, "mooring: no address on %s yet: %v\n", p, err)
			}
			for range 60 { // and once a minute all the same, should the kernel be wrong
				if pause(ctx, time.Second); ctx.Err() != nil || p.plugged() {
					break
				}
			}
		}
	})
	return func() { stop(); done.Wait() }
}

/* ---------- the socket for a cable ---------- */

// berth finds out what is on the other end of the network cable, and does what is right there: a guest in the home
// network, or alone with the phone adapter. The box must never take one for the other. If it gave out addresses in the
// home network, other computers there would lose their way.
type berth struct {
	port   port
	client string // gokrazy's DHCP client
	file   string // remembers whether there was a router last time
	out    io.Writer

	mu sync.Mutex
	is mooring.Cable
}

func (b *berth) now() mooring.Cable { b.mu.Lock(); defer b.mu.Unlock(); return b.is }

func (b *berth) say(is mooring.Cable) {
	b.mu.Lock()
	was := b.is
	b.is = is
	b.mu.Unlock()
	if was != is {
		fmt.Fprintf(b.out, "mooring: %s is now %q, it was %q\n", b.port, is, was)
	}
}

func (p port) plugged() bool {
	c, err := os.ReadFile("/sys/class/net/" + string(p) + "/carrier")
	return err == nil && strings.TrimSpace(string(c)) == "1"
}

func (b *berth) run(ctx context.Context) {
	for ctx.Err() == nil {
		if b.port.there() {
			if err := b.port.up(); err != nil {
				fmt.Fprintln(b.out, "mooring:", err)
			} else if err := b.once(ctx); err != nil && ctx.Err() == nil {
				fmt.Fprintln(b.out, "mooring:", string(b.port)+":", err)
			}
		}
		b.say(mooring.Out)
		pause(ctx, time.Second)
	}
}

// once looks after one cable for as long as it stays plugged in. The adapter's address stays until there is a router:
// an adapter that starts again finds everything as it was, and Ahoy keeps its place.
func (b *berth) once(ctx context.Context) error {
	for !b.port.plugged() {
		if ctx.Err() != nil || !b.port.there() {
			return ctx.Err()
		}
		pause(ctx, 300*time.Millisecond)
	}
	b.say(mooring.Looking)
	plugs := dhcp.Plugs(string(b.port))
	same := func() bool { return ctx.Err() == nil && dhcp.Plugs(string(b.port)) == plugs }
	// A router that starts needs a few minutes before it gives out addresses. Where there was one the last time, we give it
	// that long, also when it wasn't a power cut. An adapter there that hears from us in the meantime would take our address
	// on the cable, and not find us at home later. So somebody who moves the cable over to the adapter has to wait as well.
	last, _ := os.ReadFile(b.file)
	wait := time.Now()
	if string(last) == string(mooring.Router) {
		wait = wait.Add(routerNeeds)
	}
	var router netip.Addr
	for first := true; !router.IsValid() && same() && (first || time.Now().Before(wait)); first = false {
		var err error
		if router, err = dhcp.Look(ctx, string(b.port)); err != nil {
			return err
		}
	}
	if !same() {
		return nil
	}
	if router.IsValid() {
		if err := b.port.bare(netip.Prefix{}); err != nil {
			return err
		}
		return b.home(ctx, same)
	}
	b.remember(mooring.Adapter)
	if err := b.port.give(mooring.Phone); err != nil {
		return err
	}
	b.say(mooring.Adapter)
	for next := time.Now().Add(lookAgain); same(); pause(ctx, 500*time.Millisecond) {
		if time.Now().Before(next) {
			continue
		}
		var err error
		if router, err = dhcp.Look(ctx, string(b.port)); err != nil {
			return err
		}
		if router.IsValid() && same() {
			if err := b.port.bare(netip.Prefix{}); err != nil {
				return err
			}
			return b.home(ctx, same)
		}
		next = time.Now().Add(lookAgain)
	}
	return nil
}

const (
	routerNeeds = 4 * time.Minute
	lookAgain   = 30 * time.Second
)

func (b *berth) remember(is mooring.Cable) {
	if last, err := os.ReadFile(b.file); err == nil && string(last) == string(is) {
		return
	}
	if err := save(b.file, []byte(is)); err != nil {
		fmt.Fprintln(b.out, "mooring:", err)
	}
}

func (b *berth) home(ctx context.Context, same func() bool) error {
	leave := b.port.guest(ctx, b.client, b.out)
	defer func() { leave(); _ = b.port.bare(netip.Prefix{}) }()
	b.remember(mooring.Router)
	b.say(mooring.Router)
	for one := (oneAddress{}); same(); pause(ctx, 500*time.Millisecond) {
		one.of(b.port)
	}
	return nil
}
