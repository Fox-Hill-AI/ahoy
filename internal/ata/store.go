package ata

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// Adapter is one phone adapter we have set up.
type Adapter struct {
	MAC   string `json:"mac"`             // 12 small hex digits
	Admin string `json:"admin"`           // password of its own web page
	Taken bool   `json:"taken,omitempty"` // that password has been on its way there, so it may be in use
	// At is where the adapter was when it got its settings, on a network that isn't only ours.
	At    netip.Addr `json:"at,omitzero"`
	Ports []Port     `json:"ports"`
}

// Port is one phone socket: its SIP name and password.
type Port struct {
	ID       string `json:"id"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// Store keeps the adapters in one file that only the box's own user can read.
type Store struct {
	path string
	mu   sync.Mutex
	list []*Adapter
	late bool // the file is older than the list
}

// OpenStore reads the file, or starts empty if there is none. An empty path keeps everything in memory.
func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	if path == "" {
		return s, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.list); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

var macForm = regexp.MustCompile(`^[0-9a-f]{12}$`)

func cleanMAC(s string) (string, error) {
	m := strings.ToLower(strings.NewReplacer(":", "", "-", "", ".", "").Replace(s))
	if !macForm.MatchString(m) {
		return "", fmt.Errorf("%q is not a hardware address", s)
	}
	return m, nil
}

// Adapter returns the adapter with this hardware address and makes its names and passwords the first time.
func (s *Store) Adapter(mac string, ports int) (Adapter, error) { return s.adapter(mac, ports, 0) }

var errFull = errors.New("too many adapters")

// adapter makes no new one if there are max already, unless max is 0.
func (s *Store) adapter(mac string, ports, max int) (Adapter, error) {
	m, err := cleanMAC(mac)
	if err != nil {
		return Adapter{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var a *Adapter
	for _, x := range s.list {
		if x.MAC == m {
			a = x
		}
	}
	if a == nil {
		if max > 0 && len(s.list) >= max {
			return Adapter{}, errFull
		}
		// The adapter wants big and small letters and a digit.
		t := rand.Text()
		a = &Adapter{MAC: m, Admin: "Ay7" + t[:8] + strings.ToLower(t[8:16])}
		s.list = append(s.list, a)
		s.late = true
	}
	for i := len(a.Ports); i < ports; i++ {
		id := fmt.Sprintf("%s-%d", m, i+1)
		a.Ports = append(a.Ports, Port{ID: id, User: id, Password: rand.Text()})
		s.late = true
	}
	if s.late { // no password leaves before it is safe, or it would be another one after a restart
		if err := s.save(); err != nil {
			return Adapter{}, err
		}
		s.late = false
	}
	c := *a
	c.Ports = append([]Port(nil), a.Ports...)
	return c, nil
}

// save is called with s.mu held. The new file replaces the old one in one step, so a power cut can't leave half a file.
func (s *Store) save() error {
	if s.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(s.list, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".adapters-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0o600); err == nil {
		if _, err = f.Write(append(b, '\n')); err == nil {
			err = f.Sync()
		}
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), s.path)
	}
	for i := 0; i < 5 && err != nil && runtime.GOOS == "windows"; i++ { // a virus scanner may be reading it right now
		time.Sleep(100 * time.Millisecond)
		err = os.Rename(f.Name(), s.path)
	}
	if err == nil && runtime.GOOS != "windows" { // the new name is only safe when its folder is
		var d *os.File
		if d, err = os.Open(filepath.Dir(s.path)); err == nil {
			err = errors.Join(d.Sync(), d.Close())
		}
	}
	return err
}

func (s *Store) has(mac string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.list, func(a *Adapter) bool { return a.MAC == mac })
}

// Empty says whether there is no adapter at all.
func (s *Store) Empty() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.list) == 0 }

func (s *Store) port(user string) *Port {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.list {
		for _, p := range a.Ports {
			if p.User == user {
				q := p
				return &q
			}
		}
	}
	return nil
}

// get gives an adapter that we know.
func (s *Store) get(mac string) (a Adapter, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.list {
		if x.MAC == mac {
			a, ok = *x, true
			a.Ports = slices.Clone(x.Ports)
		}
	}
	return a, ok
}

// at tells where an adapter got its settings the last time.
func (s *Store) at(mac string) netip.Addr { a, _ := s.get(mac); return a.At }

// give remembers that an adapter gets its settings and with them our password, and where it is.
func (s *Store) give(mac string, at netip.Addr) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.list {
		if x.MAC == mac && (!x.Taken || x.At != at) {
			x.Taken, x.At, s.late = true, at, true
		}
	}
	if !s.late {
		return nil
	}
	if err := s.save(); err != nil {
		return err
	}
	s.late = false
	return nil
}
