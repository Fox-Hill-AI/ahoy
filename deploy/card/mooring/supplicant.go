//go:build linux

package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/Fox-Hill-AI/ahoy/internal/mooring"
)

// supplicant is a running wpa_supplicant, the program that nearly every Linux computer uses for its Wi-Fi. It can also
// open a network of its own.
type supplicant struct {
	events chan string   // without their level, such as "CTRL-EVENT-CONNECTED - Connection to ..."
	ended  chan struct{} // the program isn't there any more
	mu     sync.Mutex
	ctl    *net.UnixConn
	hear   *net.UnixConn
	stop   func()
	wpa3   bool // this Wi-Fi can do it
}

// start runs the program for one network port. Its socket and settings go into dir, which only root can open. We don't say
// which country this is, because we don't know. The rules for the whole world do for our own Wi-Fi, and at home the router
// says it.
func start(program, port, dir string, out io.Writer) (*supplicant, error) {
	if err := os.RemoveAll(dir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	conf := filepath.Join(dir, "conf")
	if err := os.WriteFile(conf, []byte("ctrl_interface="+dir+"\n"), 0o600); err != nil {
		return nil, err
	}
	c := exec.Command(program, "-i", port, "-D", "nl80211", "-c", conf)
	c.Stdout, c.Stderr = out, out
	c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := c.Start(); err != nil {
		return nil, err
	}
	ended := make(chan struct{})
	go func() { _ = c.Wait(); close(ended) }()
	stop := func() {
		_ = c.Process.Signal(syscall.SIGTERM)
		select {
		case <-ended:
		case <-time.After(3 * time.Second):
			_ = c.Process.Kill()
			<-ended
		}
	}
	for range 50 {
		s, err := talk(filepath.Join(dir, port), dir, ended)
		if err == nil {
			s.stop = stop
			return s, nil
		}
		select {
		case <-ended:
			return nil, errors.New("wpa_supplicant has ended at once")
		case <-time.After(200 * time.Millisecond):
		}
	}
	stop()
	return nil, errors.New("wpa_supplicant doesn't answer")
}

// talk connects to the program's socket twice: to ask, and to hear what happens.
func talk(at, dir string, ended chan struct{}) (*supplicant, error) {
	dial := func(name string) (*net.UnixConn, error) {
		own := filepath.Join(dir, name)
		_ = os.Remove(own)
		return net.DialUnix("unixgram", &net.UnixAddr{Name: own, Net: "unixgram"}, &net.UnixAddr{Name: at, Net: "unixgram"})
	}
	ctl, err := dial("ask")
	if err != nil {
		return nil, err
	}
	hear, err := dial("hear")
	if err != nil {
		_ = ctl.Close()
		return nil, err
	}
	s := &supplicant{events: make(chan string, 100), ended: ended, ctl: ctl, hear: hear, stop: func() {}}
	if err := command(hear, "ATTACH"); err != nil {
		s.close()
		return nil, err
	}
	can, err := question(ctl, "GET_CAPABILITY auth_alg")
	if err != nil {
		s.close()
		return nil, err
	}
	s.wpa3 = slices.Contains(strings.Fields(can), "SAE")
	go func() {
		b := make([]byte, 8192)
		for {
			n, err := hear.Read(b)
			if err != nil {
				return
			}
			e := string(b[:n])
			if strings.HasPrefix(e, "<") {
				_, e, _ = strings.Cut(e, ">")
			}
			select {
			case s.events <- e:
			default: // nobody has listened for a long time
			}
		}
	}()
	return s, nil
}

func (s *supplicant) close() {
	_ = s.ctl.Close()
	_ = s.hear.Close()
	s.stop()
}

const patience = 5 * time.Second

func command(c *net.UnixConn, text string) error {
	a, err := question(c, text)
	if err == nil && a != "OK" {
		err = fmt.Errorf("wpa_supplicant says %s", a)
	}
	return err
}

func question(c *net.UnixConn, text string) (string, error) {
	_ = c.SetDeadline(time.Now().Add(patience))
	defer c.SetDeadline(time.Time{}) //nolint:errcheck // the next one sets it again
	if _, err := c.Write([]byte(text)); err != nil {
		return "", err
	}
	b := make([]byte, 8192)
	for {
		n, err := c.Read(b)
		if err != nil {
			return "", err
		}
		if a := string(b[:n]); !strings.HasPrefix(a, "<") { // an event between question and answer
			return strings.TrimSpace(a), nil
		}
	}
}

func (s *supplicant) ask(text string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return question(s.ctl, text)
}

// do gives commands one after the other. The error names the command without what comes with it, which may be a password.
func (s *supplicant) do(commands ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range commands {
		if err := command(s.ctl, c); err != nil {
			w := strings.Fields(c)
			return fmt.Errorf("%s: %w", strings.Join(w[:min(3, len(w))], " "), err)
		}
	}
	return nil
}

// only makes one network the only one that the program knows, and goes there.
func (s *supplicant) only(settings map[string]string) error {
	if err := s.do("REMOVE_NETWORK all"); err != nil {
		return err
	}
	s.forget()
	id, err := s.ask("ADD_NETWORK")
	if err != nil {
		return err
	}
	if _, err := strconv.Atoi(id); err != nil {
		return fmt.Errorf("ADD_NETWORK: wpa_supplicant says %s", id)
	}
	all := make([]string, 0, len(settings)+1)
	for k, v := range settings {
		all = append(all, "SET_NETWORK "+id+" "+k+" "+v)
	}
	slices.Sort(all)
	return s.do(append(all, "SELECT_NETWORK "+id)...)
}

// forget drops the events of the past.
func (s *supplicant) forget() {
	for {
		select {
		case <-s.events:
		default:
			return
		}
	}
}

// scan returns who is in reach.
func (s *supplicant) scan(ctx context.Context) ([]heard, error) {
	s.forget()
	// It says no while it is scanning already, and then there will be an answer just as well.
	if err := s.do("SCAN"); err != nil && !strings.Contains(err.Error(), "BUSY") {
		return nil, err
	}
	end := time.After(12 * time.Second)
wait:
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.ended:
			return nil, errEnded
		case <-end:
			break wait // what it knows already is better than nothing
		case e := <-s.events:
			if strings.HasPrefix(e, "CTRL-EVENT-SCAN-RESULTS") {
				break wait
			}
			if strings.HasPrefix(e, "CTRL-EVENT-SCAN-FAILED") {
				return nil, errors.New(e)
			}
		}
	}
	var all []heard
	for next := "FIRST"; len(all) < 1000; {
		a, err := s.ask("BSS " + next)
		if err != nil {
			return nil, err
		}
		h, ok := hearing(a)
		if !ok {
			break
		}
		all = append(all, h)
		next = "NEXT-" + h.id
	}
	return all, nil
}

// heard is one sender of a network.
type heard struct {
	id, name, flags string
	level, mhz      int
}

func hearing(answer string) (h heard, ok bool) {
	for l := range strings.Lines(answer) {
		k, v, _ := strings.Cut(strings.TrimSuffix(l, "\n"), "=")
		switch k {
		case "id":
			h.id = v
		case "level":
			h.level, _ = strconv.Atoi(v)
		case "freq":
			h.mhz, _ = strconv.Atoi(v)
		case "flags":
			h.flags = v
		case "ssid":
			h.name = plain(v)
		}
	}
	return h, h.id != ""
}

// plain undoes how the program writes names with special letters in them.
func plain(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'e':
			b.WriteByte(27)
		case 'x':
			if c, err := hex.DecodeString(s[i+1 : min(i+3, len(s))]); err == nil && len(c) == 1 {
				b.WriteByte(c[0])
				i += 2
			}
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// near makes the list for people: each network once, the strongest first, without those that don't say their name. raw has
// the names that aren't in UTF-8 as they really are. Those are mostly from old routers in Europe.
func near(all []heard, wpa3 bool) (list []mooring.Network, raw map[string]string) {
	raw = map[string]string{}
	slices.SortStableFunc(all, func(a, b heard) int { return b.level - a.level })
	for _, h := range all {
		if strings.Trim(h.name, "\x00") == "" || h.name == mooring.Name {
			continue
		}
		n := mooring.Network{Name: h.name, Bars: 1}
		if !utf8.ValidString(h.name) {
			letters := make([]rune, len(h.name))
			for i := range len(h.name) {
				letters[i] = rune(h.name[i])
			}
			n.Name = string(letters)
			raw[n.Name] = h.name
		}
		for _, atLeast := range []int{-80, -70, -60} {
			if h.level >= atLeast {
				n.Bars++
			}
		}
		n.Locked = strings.Contains(h.flags, "WPA") || strings.Contains(h.flags, "RSN") || strings.Contains(h.flags, "WEP")
		known := strings.Contains(h.flags, "PSK") || wpa3 && strings.Contains(h.flags, "SAE")
		n.Hard = n.Locked && !known
		// A router with two or three senders can ask for WPA3 on one of them only.
		if i := slices.IndexFunc(list, func(o mooring.Network) bool { return o.Name == n.Name }); i >= 0 {
			list[i].Hard = list[i].Hard && !known
			continue
		}
		list = append(list, n)
	}
	return list[:min(len(list), 30)], raw
}

var errEnded = errors.New("wpa_supplicant has ended")

// homeNetwork is how the program is told about a network with one password for all, or with none.
func homeNetwork(name, password string, wpa3 bool) map[string]string {
	m := map[string]string{"ssid": hex.EncodeToString([]byte(name)), "scan_ssid": "1"} // it may hide its name
	if password == "" {
		m["key_mgmt"] = "NONE"
		return m
	}
	m["key_mgmt"] = "WPA-PSK WPA-PSK-SHA256"
	if wpa3 {
		m["key_mgmt"] += " SAE"
	}
	m["ieee80211w"] = "1" // WPA3 wants it, and WPA2 may
	m["psk"] = `"` + password + `"`
	return m
}

// ownNetwork is the one that the box opens.
func ownNetwork(name string, channel int) map[string]string {
	return map[string]string{"ssid": hex.EncodeToString([]byte(name)), "mode": "2", "key_mgmt": "NONE", "frequency": strconv.Itoa(2407 + 5*channel)}
}

// quiet is the channel of 1, 6 and 11 with the least noise from others. Every cell phone finds these three.
func quiet(all []heard) int {
	best, least := 6, math.Inf(1)
	for _, c := range []int{6, 1, 11} {
		noise := 0.0
		for _, h := range all {
			if d := h.mhz - (2407 + 5*c); d > -25 && d < 25 {
				noise += math.Pow(10, float64(h.level)/10)
			}
		}
		if noise < least {
			best, least = c, noise
		}
	}
	return best
}
