package ata

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Found is a phone adapter on our network, or something else of the same maker.
type Found struct {
	MAC  string // 12 small hex digits. They are on its label too
	Addr netip.Addr
	Ours bool // we have already given it its settings, at least once
}

// Find looks for phone adapters on our network. It takes about two seconds. The maker also builds office phones and
// Wi-Fi boxes, so the person has to compare the hardware address with the label.
func (s *Settings) Find(ctx context.Context) ([]Found, error) {
	if err := knock(ctx, s.From); err != nil {
		return nil, err
	}
	table, err := neighbors(ctx)
	if err != nil {
		return nil, err
	}
	fs := []Found{}
	for _, f := range readNeighbors(table) {
		if !s.From.Contains(f.Addr) || len(fs) >= maxHails {
			continue
		}
		f.Ours = s.Store.has(f.MAC)
		// The list also has the address from before, if the router has given out a new one. Only one of them answers.
		if i := slices.IndexFunc(fs, func(x Found) bool { return x.MAC == f.MAC }); i < 0 {
			fs = append(fs, f)
		} else if !s.answers(ctx, fs[i].Addr) {
			fs[i] = f
		}
	}
	return fs, nil
}

// answers tells whether there is a web page at this address.
func (s *Settings) answers(ctx context.Context, at netip.Addr) bool {
	ctx, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	for i, usual := range [2]int{443, 80} {
		c, err := new(net.Dialer).DialContext(ctx, "tcp4", net.JoinHostPort(at.String(), strconv.Itoa(cmp.Or(s.webPorts[i], usual))))
		if err == nil {
			c.Close()
			return true
		}
	}
	return false
}

// knock sends a word to every address of our network. Nobody has to answer it: the computer has to find out the
// hardware address first, and that is what we want to know.
func knock(ctx context.Context, n netip.Prefix) error {
	c, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return err
	}
	defer c.Close()
	n = n.Masked()
	i := 0
	for a := n.Addr(); n.Contains(a) && i < 1024; a = a.Next() { // homes have 254 addresses
		if i++; i%32 == 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(20 * time.Millisecond): // the table for unanswered questions is small
			}
		}
		c.WriteToUDPAddrPort([]byte{0}, netip.AddrPortFrom(a, 9)) // the port for things nobody wants
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(1200 * time.Millisecond):
		return nil
	}
}

// neighbors is the computer's own list of who is where.
func neighbors(ctx context.Context) (string, error) {
	switch runtime.GOOS {
	case "linux":
		b, err := os.ReadFile("/proc/net/arp")
		return string(b), err
	case "windows", "darwin":
		ctx, stop := context.WithTimeout(ctx, 10*time.Second)
		defer stop()
		b, err := exec.CommandContext(ctx, "arp", "-a").Output()
		return string(b), err
	}
	return "", errors.New("can't look for adapters on this kind of computer")
}

var (
	anIP  = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	anMAC = regexp.MustCompile(`(?i)\b[0-9a-f]{1,2}(?:[:-][0-9a-f]{1,2}){5}\b`)
)

// readNeighbors picks the adapters' maker out of the list. Linux, Windows and macOS each write it their own way, but
// always one line for one device.
func readNeighbors(table string) (fs []Found) {
	for l := range strings.Lines(table) {
		a, err := netip.ParseAddr(anIP.FindString(l))
		m := ""
		for _, d := range strings.FieldsFunc(anMAC.FindString(l), func(r rune) bool { return r == ':' || r == '-' }) {
			m += strings.Repeat("0", 2-len(d)) + strings.ToLower(d) // macOS leaves out zeros
		}
		if err != nil || !makers.MatchString(m) || slices.Contains(strings.Fields(l), "0x0") { // Linux: it doesn't answer any more
			continue
		}
		if f := (Found{MAC: m, Addr: a}); !slices.Contains(fs, f) {
			fs = append(fs, f)
		}
	}
	return fs
}
