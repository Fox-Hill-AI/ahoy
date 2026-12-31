// Package update brings a newer Ahoy to a box without a new memory card, and goes back by itself when that one doesn't run.
//
// Two programs share the work, and they only meet in two folders:
//
//   - Ahoy itself is an ordinary user. When a grown-up asks for it, it looks for a newer version and fetches it (Shop).
//     Then it ends as soon as nobody is on the phone.
//   - The keeper is on the memory card, never changes, and decides which program starts (Locker). It checks what Ahoy
//     has fetched once more, and keeps it where nobody but the keeper can write.
//
// A newer program is on trial at first. If it doesn't answer for a few minutes within its first three starts, the box
// goes back to the one from before, with the family's database as it was at that moment. The program on the card stays
// there for ever, as the last one to fall back on.
//
// Whoever builds Ahoy themselves can try out a program of their own the same way, without a number and without a
// signature: a test build. The keeper only takes one where the person who looks after the computer has allowed it.
//
// Nothing here looks for updates by itself.
package update

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
)

const (
	come      = "update"         // the folder in Ahoy's own one with what has been fetched
	listLimit = 64 << 10         // bytes of the list
	fileLimit = 200 << 20        // bytes of a program
	signedFor = "ahoy release\n" // goes in front of the list when it is signed
)

// Errors that a page can explain.
var (
	ErrOff      = errors.New("this Ahoy has no place to get updates from")
	ErrNotOurs  = errors.New("the update isn't signed by the makers of Ahoy")
	ErrDamaged  = errors.New("a file is damaged")
	ErrNoSpace  = errors.New("there isn't enough room on the memory card")
	ErrOutdated = errors.New("this version is already here")
	ErrTooSoon  = errors.New("the last update is only a few minutes old")
	ErrBusy     = errors.New("the update is already on its way")
	ErrStalled  = errors.New("the update got stuck on its way")
	ErrNoAhoy   = errors.New("there is no Ahoy in this file")
	ErrOther    = errors.New("this Ahoy is for another kind of computer")
)

// Release is one version that can be had.
type Release struct {
	Version string          `json:"version"`
	Notes   string          `json:"notes,omitempty"` // what is new, in plain words, for the grown-up who decides
	Files   map[string]File `json:"files"`           // by system, such as "linux-arm64"

	list, sig []byte // as they came
}

// File is a program for one system. Size and SHA256 are those of the program itself, also when it comes in a .tar.gz.
type File struct {
	URL    string `json:"url"` // from the list on
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// VerifyList checks the signature and version before a release is offered, installed or published.
func VerifyList(key ed25519.PublicKey, list, sig []byte) (*Release, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, slices.Concat([]byte(signedFor), list), raw) {
		return nil, ErrNotOurs
	}
	r := &Release{list: list, sig: sig}
	if err := json.Unmarshal(list, r); err != nil {
		return nil, fmt.Errorf("the list of versions can't be read: %w", err)
	}
	if !ValidVersion(r.Version) {
		return nil, fmt.Errorf("the list of versions has a strange number: %q", r.Version)
	}
	return r, nil
}

// file is the program of this version for this kind of computer.
func (r *Release) file() (File, error) {
	f, ok := r.Files[runtime.GOOS+"-"+runtime.GOARCH]
	if !ok {
		return f, fmt.Errorf("version %s doesn't exist for this kind of box", r.Version)
	}
	if f.Size <= 0 || f.Size > fileLimit {
		return f, ErrDamaged
	}
	f.SHA256 = strings.ToLower(f.SHA256)
	return f, nil
}

// Sign makes the signature that goes next to a list. Only whoever makes releases has the key.
func Sign(key ed25519.PrivateKey, list []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(key, slices.Concat([]byte(signedFor), list)))
}

/* ---------- versions ---------- */

var number = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`)

// ValidVersion reports whether a box can compare this version to another release.
func ValidVersion(version string) bool { return number.MatchString(version) }

func parse(version string) []string {
	if m := number.FindStringSubmatch(version); m != nil {
		return m[1:]
	}
	return nil
}

// Reached says whether a program with version is as new as wanted, or newer.
func Reached(version, wanted string) bool { return version == wanted || later(version, wanted) }

// later says whether version a comes after b. Only plain numbers count: a build without one never gets updates.
func later(a, b string) bool {
	x, y := parse(a), parse(b)
	if x == nil || y == nil {
		return false
	}
	for i := range x {
		if len(x[i]) != len(y[i]) {
			return len(x[i]) > len(y[i])
		}
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

/* ---------- the keeper's notes ---------- */

// notes is what the keeper remembers. Ahoy reads them, too.
type notes struct {
	Count  int      `json:"count"`            // the higher one is newer
	Now    program  `json:"now,omitzero"`     // the newer program; none if the one on the card is to run
	Before program  `json:"before,omitzero"`  // while Now is on trial: what to go back to; none for the card
	Trial  bool     `json:"trial,omitempty"`  // Now hasn't shown yet that it runs
	Tries  int      `json:"tries,omitempty"`  // its starts so far
	Spared int      `json:"spared,omitempty"` // starts among them that couldn't show anything
	Copies []copied `json:"copies,omitempty"` // of the family's data, from before the trial
	Back   bool     `json:"back,omitempty"`   // the copies are being put back: nothing may run before that is done
	Failed []string `json:"failed,omitempty"` // versions that didn't run here
	Gone   string   `json:"gone,omitempty"`   // the version whose trial ended last, if it ended with going back
	Taking int      `json:"taking,omitempty"` // how often we have begun to take what Ahoy has fetched, and were cut off
}

type program struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	// Only a test build has these.
	Base string `json:"base,omitempty"` // the release it took the place of
	Card string `json:"card,omitempty"` // SHA-256 of the program on the card at that time
}

// A test build has no number. It is called after what is in it.
const unnumbered = "test-"

var testName = regexp.MustCompile(`^` + unnumbered + `[0-9a-f]{12}$`)

func (p program) test() bool { return testName.MatchString(p.Version) }

// release is the number that a newer release has to be above.
func (p program) release() string {
	if p.test() {
		return p.Base
	}
	return p.Version
}

type copied struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256,omitempty"` // empty if there was no such file
}

// NotesName is the keeper's file for Ahoy to read, in the keeper's folder.
const NotesName = "state.json"

var noteFiles = []string{NotesName, "state.2.json"}

// recall reads the newer of two notes that are whole. The error says that there are some, but none can be read: it is
// ErrDamaged, unless reading itself has failed.
func recall(dir string) (s notes, err error) {
	some, ok, bad := false, false, ErrDamaged
	for _, name := range noteFiles {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		some = true
		if err != nil {
			bad = err
		}
		var n notes
		body, sum, _ := strings.Cut(string(b), "\n")
		if err != nil || strings.TrimSpace(sum) != hexed([]byte(body)) || json.Unmarshal([]byte(body), &n) != nil {
			continue
		}
		if !ok || n.Count > s.Count {
			s, ok = n, true
		}
	}
	if some && !ok {
		return notes{}, fmt.Errorf("the notes about updates can't be read: %w", bad)
	}
	return s, nil
}

// remember writes them twice, one after the other, so that one is whole at any moment. One is enough: recall takes the
// newer one. After an error they may be there all the same, if only the folder couldn't be flushed. So the count goes on,
// and whatever is written next is newer.
func remember(dir string, s *notes) error {
	s.Count++
	b, err := s.bytes()
	if err != nil {
		return err
	}
	written := false
	for _, name := range noteFiles {
		if e := write(filepath.Join(dir, name), b); e == nil {
			written = true
		} else {
			err = e
		}
	}
	if written {
		return nil
	}
	return err
}

// mend writes the notes again where one of the two is damaged or from before, so that the other one isn't the last.
func mend(dir string, s *notes) error {
	b, err := s.bytes()
	if err != nil || s.Count == 0 {
		return err
	}
	for _, name := range noteFiles {
		at := filepath.Join(dir, name)
		if was, _ := os.ReadFile(at); !bytes.Equal(was, b) {
			err = errors.Join(err, write(at, b))
		}
	}
	return err
}

func (s *notes) bytes() ([]byte, error) {
	b, err := json.Marshal(s)
	return fmt.Appendf(b, "\n%s\n", hexed(b)), err
}

func write(to string, b []byte) error {
	return whole(to, 0o644, func(w io.Writer) error { _, err := w.Write(b); return err })
}

/* ---------- files ---------- */

func hexed(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// whole leaves either the old file or the whole new one, whatever happens to the power.
func whole(to string, mode os.FileMode, fill func(io.Writer) error) error {
	return wholeLike(to, mode, nil, fill)
}

// wholeLike also gives it to whoever has the file that i is about.
func wholeLike(to string, mode os.FileMode, i os.FileInfo, fill func(io.Writer) error) error {
	tmp, err := os.CreateTemp(filepath.Dir(to), "new-*")
	if err != nil {
		return room(err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone already when all went well
	defer tmp.Close()           //nolint:errcheck // closed already when all went well
	if err := fill(tmp); err != nil {
		return room(err)
	}
	if i != nil {
		if err := own(tmp, i); err != nil {
			return err
		}
	}
	if err := errors.Join(tmp.Chmod(mode), tmp.Sync(), tmp.Close()); err != nil {
		return room(err)
	}
	if err := os.Rename(tmp.Name(), to); err != nil {
		return room(err)
	}
	return flush(filepath.Dir(to))
}

func room(err error) error {
	if errors.Is(err, syscall.ENOSPC) {
		return ErrNoSpace
	}
	return err
}
