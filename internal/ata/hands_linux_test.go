package ata

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/voices"
)

// TestPlayByHand is a new adapter on a cable of its own (Linux, as root): it gets everything from the box at the other
// end, as a real one does, and then waits for somebody's hands. AHOY_HANDS is the socket where they work: rang, lift,
// hang, dial?key=1 and says?words=wifi-join, which is whether it has heard that line since the last ring or lift.
func TestPlayByHand(t *testing.T) {
	sock := os.Getenv("AHOY_HANDS")
	if sock == "" {
		t.Skip("only by hand")
	}
	is, _ := net.Interfaces()
	port := is[len(is)-1]
	mac := strings.ReplaceAll(port.HardwareAddr.String(), ":", "")
	t.Log("I am", mac, "on", port.Name)
	at, us, where := netip.Prefix{}, netip.Addr{}, ""
	for start := time.Now(); !at.IsValid(); {
		if at, us, where = lease(t, port); time.Since(start) > 3*time.Minute {
			t.Fatal("nobody gives me an address")
		}
	}
	t.Log("I am", at, "and the box is", us, "and my settings are at", where)
	for _, a := range [][]string{{"addr", "replace", at.String(), "dev", port.Name}, {"route", "replace", "default", "via", us.String()}} {
		if b, err := exec.Command("ip", a...).CombinedOutput(); err != nil {
			t.Fatal(string(b))
		}
	}
	p := readSettings(t, fetchText(t, strings.TrimSuffix(where, "/")+"/cfg"+mac+".xml"))
	f := newFakeAt(t, at.Addr(), netip.MustParseAddrPort(p["P47"]), Port{User: p["P35"], Password: p["P34"]})
	go func() {
		last := ""
		for {
			got := f.register(60)
			if got != last {
				fmt.Println(time.Now().Format(time.TimeOnly), "register:", got)
				last = got
			}
			if got == "SIP/2.0 200 OK" {
				time.Sleep(20 * time.Second)
			}
			time.Sleep(time.Second)
		}
	}()
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	say := func(what string, f func(r *http.Request) any) {
		http.HandleFunc("/"+what, func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, f(r)) })
	}
	say("rang", func(*http.Request) any {
		n, on := 0, false
		f.get(func() { n, on = f.rang, f.call != nil && f.call.invite != "" })
		return strconv.Itoa(n) + " " + strconv.FormatBool(on)
	})
	say("lift", func(*http.Request) any { return f.lift() })
	say("hang", func(*http.Request) any { return f.hang() })
	say("dial", func(r *http.Request) any { f.dial(r.FormValue("key")[0]); return "ok" })
	say("says", func(r *http.Request) any {
		b := voices.Line(r.FormValue("words"))
		if len(b) == 0 {
			return "no such line"
		}
		yes := false
		f.get(func() { yes = bytes.Contains(f.heard, b[:min(len(b), 6000)]) })
		return yes
	})
	fmt.Println("ready")
	http.Serve(ln, nil)
}

// lease asks for an address, written from the standard and not from our own server.
func lease(t *testing.T, port net.Interface) (at netip.Prefix, us netip.Addr, where string) {
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		return c.Control(func(fd uintptr) {
			syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, port.Name)
			syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
		})
	}}
	c, err := lc.ListenPacket(context.Background(), "udp4", ":68")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b := make([]byte, 1500)
	kind, more := byte(1), []byte(nil)
	for range 4 {
		m := make([]byte, 240)
		m[0], m[1], m[2], m[7], m[10] = 1, 1, 6, 9, 0x80
		copy(m[28:], port.HardwareAddr)
		binary.BigEndian.PutUint32(m[236:], 0x63825363)
		m = append(m, 53, 1, kind, 60, 9)
		m = append(append(m, "HT8XX V2A"...), 55, 6, 1, 3, 6, 42, 66, 160)
		m = append(append(m, more...), 255)
		_, _ = c.WriteTo(m, &net.UDPAddr{IP: net.IPv4bcast, Port: 67})
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _, err := c.ReadFrom(b)
		if err != nil || n < 244 {
			continue
		}
		o := map[byte][]byte{}
		for r := b[240:n]; len(r) > 2 && r[0] != 255; r = r[2+int(r[1]):] {
			o[r[0]] = r[2 : 2+int(r[1])]
		}
		if o[53][0] == 2 {
			kind, more = 3, append(append([]byte{50, 4}, b[16:20]...), append([]byte{54, 4}, o[54]...)...)
			continue
		}
		if o[53][0] == 5 {
			bits, _ := net.IPMask(o[1]).Size()
			us, _ = netip.AddrFromSlice(append([]byte(nil), o[3]...))
			return netip.PrefixFrom(netip.AddrFrom4([4]byte(b[16:20])), bits), us, string(o[66])
		}
	}
	return
}
