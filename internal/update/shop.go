package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Shop is Ahoy's side: it finds a newer version and fetches it for the keeper.
type Shop struct {
	List    string            // web address of the signed list; empty for none
	Key     ed25519.PublicKey // of whoever makes releases; empty for none
	Version string            // of the program that is running, such as "0.2.0"
	Home    string            // Ahoy's own folder
	Data    []string          // files in it that go back together with the program
	Notes   string            // the keeper's folder; empty where no keeper starts us
	Client  *http.Client      // may be nil
	Stall   time.Duration     // how long nothing may arrive; 0 for a minute

	busy sync.Mutex
}

func (s *Shop) on() bool {
	return s.List != "" && s.Notes != "" && len(s.Key) == ed25519.PublicKeySize && parse(s.Version) != nil
}

// Newer asks whether there is a newer Ahoy. Without one it returns nil.
func (s *Shop) Newer(ctx context.Context) (*Release, error) {
	if !s.on() {
		return nil, ErrOff
	}
	list, err := s.small(ctx, s.List, listLimit)
	if err != nil {
		return nil, err
	}
	sig, err := s.small(ctx, s.List+".sig", 1024)
	if err != nil {
		return nil, err
	}
	r, err := read(s.Key, list, sig)
	if err != nil {
		return nil, err
	}
	if w := s.Waiting(); !later(r.Version, s.Version) || w != "" && !later(r.Version, w) || slices.Contains(s.Failed(), r.Version) {
		return nil, nil
	}
	return r, nil
}

// Failed lists the versions that were tried here and given up.
func (s *Shop) Failed() []string { n, _ := recall(s.Notes); return n.Failed }

// Trying says whether the program that is running is on trial. If it fails, whatever the family does meanwhile is undone.
// notes is the keeper's folder, and empty where no keeper starts us.
func Trying(notes string) bool {
	if notes == "" {
		return false
	}
	n, _ := recall(notes)
	return n.Trial
}

// Waiting is a version that has been fetched and runs from the next start on. Empty if there is none.
func (s *Shop) Waiting() string {
	r, err := waiting(os.DirFS(s.Home), s.Key)
	if err != nil || !later(r.Version, s.Version) {
		return ""
	}
	return r.Version
}

func (s *Shop) client() *http.Client {
	if s.Client != nil {
		return s.Client
	}
	return http.DefaultClient
}

// get asks for something. The request ends by itself when nothing arrives for a while.
func (s *Shop) get(ctx context.Context, from string) (body io.Reader, stop func(), err error) {
	stall := s.Stall
	if stall == 0 {
		stall = time.Minute
	}
	ctx, cancel := context.WithCancelCause(ctx)
	alarm := time.AfterFunc(stall, func() { cancel(ErrStalled) })
	stop = func() { alarm.Stop(); cancel(nil) }
	why := func(err error) error {
		if err != nil && errors.Is(context.Cause(ctx), ErrStalled) {
			return ErrStalled
		}
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		stop()
		return nil, nil, err
	}
	res, err := s.client().Do(req)
	if err != nil {
		err = why(err)
		stop()
		return nil, nil, err
	}
	end := stop
	stop = func() { end(); _ = res.Body.Close() }
	if res.StatusCode != http.StatusOK {
		stop()
		return nil, nil, fmt.Errorf("asking for updates: %s", res.Status)
	}
	return readFunc(func(p []byte) (int, error) {
		n, err := res.Body.Read(p)
		if n > 0 {
			alarm.Reset(stall)
		}
		if err == io.EOF { //nolint:errorlint // a Reader returns it as it is
			return n, err
		}
		return n, why(err)
	}), stop, nil
}

type readFunc func([]byte) (int, error)

func (f readFunc) Read(p []byte) (int, error) { return f(p) }

func (s *Shop) small(ctx context.Context, from string, limit int64) ([]byte, error) {
	body, stop, err := s.get(ctx, from)
	if err != nil {
		return nil, err
	}
	defer stop()
	b, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = ErrDamaged
	}
	return b, err
}

// Fetch brings a newer program onto the card. It runs from the next start on, so the caller ends Ahoy when nobody is on
// the phone. Progress may be nil.
func (s *Shop) Fetch(ctx context.Context, r *Release, progress func(done, all int64)) error {
	if !s.on() {
		return ErrOff
	}
	if r == nil {
		return ErrOutdated
	}
	if !s.busy.TryLock() {
		return ErrBusy
	}
	defer s.busy.Unlock()
	r, err := read(s.Key, r.list, r.sig) // once more what was signed: the caller may have changed the fields
	if err != nil {
		return err
	}
	if !later(r.Version, s.Version) || later(s.Waiting(), r.Version) {
		return ErrOutdated
	}
	if Trying(s.Notes) {
		return ErrTooSoon // the copy of the data that goes with the good version must stay
	}
	f, err := r.file()
	if err != nil {
		return err
	}
	from, err := url.Parse(s.List)
	if err == nil {
		from, err = from.Parse(f.URL)
	}
	if err != nil {
		return err
	}
	// Pieces of an earlier attempt go first, and so does a version that is waiting: this one is as new.
	part, done := filepath.Join(s.Home, come+".part"), filepath.Join(s.Home, come)
	if err := errors.Join(os.RemoveAll(part), os.RemoveAll(done)); err != nil {
		return err
	}
	if have, ok := free(s.Home); ok && have < s.need(f.Size) {
		return ErrNoSpace
	}
	if err := os.Mkdir(part, 0o700); err != nil {
		return room(err)
	}
	defer os.RemoveAll(part) //nolint:errcheck // Next and Fetch try again
	body, stop, err := s.get(ctx, from.String())
	if err != nil {
		return err
	}
	defer stop()
	err = whole(filepath.Join(part, "program"), 0o600, func(w io.Writer) error {
		hash, n := sha256.New(), int64(0)
		tell := writeFunc(func(p []byte) (int, error) {
			if n += int64(len(p)); progress != nil {
				progress(min(n, f.Size), f.Size)
			}
			return len(p), nil
		})
		if _, err := io.Copy(io.MultiWriter(w, hash, tell), io.LimitReader(body, f.Size+1)); err != nil {
			return err
		}
		if n != f.Size || hex.EncodeToString(hash.Sum(nil)) != f.SHA256 {
			return ErrDamaged
		}
		return nil
	})
	if err != nil {
		return err
	}
	for name, b := range map[string][]byte{"list": r.list, "sig": r.sig} {
		if err := whole(filepath.Join(part, name), 0o600, func(w io.Writer) error { _, err := w.Write(b); return err }); err != nil {
			return err
		}
	}
	if err := os.Rename(part, done); err != nil { // all of it at once
		return room(err)
	}
	return flush(s.Home)
}

type writeFunc func([]byte) (int, error)

func (f writeFunc) Write(p []byte) (int, error) { return f(p) }

// need is the room for an update: the program as it comes, the keeper's own copy, the copy of the family's data, and
// something for the messages that arrive in the meantime.
func (s *Shop) need(size int64) int64 {
	all := 2*size + 32<<20
	for _, f := range s.Data {
		for _, end := range beside {
			if i, err := os.Stat(filepath.Join(s.Home, f+end)); err == nil {
				all += i.Size()
			}
		}
	}
	return all
}
