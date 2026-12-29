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
	List    string                  // web address of the signed list; empty for none
	Key     ed25519.PublicKey       // of whoever makes releases; empty for none
	Version string                  // of the program that is running, such as "0.2.0"
	Home    string                  // Ahoy's own folder
	Data    []string                // files in it that go back together with the program
	Notes   string                  // the keeper's folder; empty where no keeper starts us
	Tests   bool                    // the keeper takes test builds, too
	Client  *http.Client            // may be nil
	Stall   time.Duration           // how long nothing may arrive; 0 for a minute
	Check   func(path string) error // says whether a test build is an Ahoy for this computer; nil for the usual way

	busy sync.Mutex
}

// On says whether this box can get releases.
func (s *Shop) On() bool {
	return s.List != "" && s.Notes != "" && len(s.Key) == ed25519.PublicKeySize && ValidVersion(s.release())
}

// release is the number that a newer one has to be above.
func (s *Shop) release() string {
	if n, _ := recall(s.Notes); n.Now.test() {
		return n.Now.release()
	}
	return s.Version
}

// Newer asks whether there is a newer Ahoy. Without one it returns nil.
func (s *Shop) Newer(ctx context.Context) (*Release, error) {
	if !s.On() {
		return nil, ErrOff
	}
	list, err := s.small(ctx, s.List, listLimit)
	if errors.Is(err, errMissing) {
		return nil, nil // nobody has made a signed release yet
	}
	if err != nil {
		return nil, err
	}
	sig, err := s.small(ctx, s.List+".sig", 1024)
	if err != nil {
		return nil, err
	}
	r, err := VerifyList(s.Key, list, sig)
	if err != nil {
		return nil, err
	}
	if w := s.Waiting(); !later(r.Version, s.release()) || w != "" && !later(r.Version, w) || slices.Contains(s.Failed(), r.Version) {
		return nil, nil
	}
	return r, nil
}

// Failed lists the versions that were tried here and given up.
func (s *Shop) Failed() []string { n, _ := recall(s.Notes); return n.Failed }

// Passed is the newest version that would go before the one that is running, if it hadn't been given up here.
func (s *Shop) Passed() (version string) {
	for _, v := range s.Failed() {
		if later(v, s.release()) && (version == "" || later(v, version)) {
			version = v
		}
	}
	return version
}

// Trying says whether the program that is running is on trial. If it fails, whatever the family does meanwhile is undone.
// notes is the keeper's folder, and empty where no keeper starts us.
func Trying(notes string) bool { _, trial := Running(notes); return trial }

// Running is the newer program that the keeper starts, and whether it is on trial. Empty if it starts the one on the card.
func Running(notes string) (version string, trial bool) {
	if notes == "" {
		return "", false
	}
	n, _ := recall(notes)
	return n.Now.Version, n.Trial
}

// Gone is the version that was on trial here last, if the box went back from it.
func Gone(notes string) string { n, _ := recall(notes); return n.Gone }

// Waiting is a version that has been fetched and runs from the next start on. Empty if there is none.
func (s *Shop) Waiting() string {
	home := os.DirFS(s.Home)
	if p, err := unsigned(home); err == nil {
		return p.Version
	}
	r, err := waiting(home, s.Key)
	if err != nil || !later(r.Version, s.release()) {
		return ""
	}
	return r.Version
}

// Back asks the keeper to end the trial and to start the program from before. It does so at the next start.
func (s *Shop) Back() error {
	if !Trying(s.Notes) {
		return ErrOutdated
	}
	return write(filepath.Join(s.Home, goBack), nil)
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
	if res.StatusCode == http.StatusNotFound {
		stop()
		return nil, nil, errMissing
	}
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

var errMissing = errors.New("asking for updates: nothing is there")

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
	if !s.On() {
		return ErrOff
	}
	if r == nil {
		return ErrOutdated
	}
	if !s.busy.TryLock() {
		return ErrBusy
	}
	defer s.busy.Unlock()
	r, err := VerifyList(s.Key, r.list, r.sig) // once more what was signed: the caller may have changed the fields
	if err != nil {
		return err
	}
	if !later(r.Version, s.release()) || later(s.Waiting(), r.Version) {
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
	return s.bring(f.Size, func(part string) error {
		body, stop, err := s.get(ctx, from.String())
		if err != nil {
			return err
		}
		defer stop()
		in, err := inside(body)
		if err != nil {
			return err
		}
		sum, n, err := s.pour(filepath.Join(part, "program"), in, f.Size, progress)
		if err != nil {
			return err
		}
		if n != f.Size || sum != f.SHA256 {
			return ErrDamaged
		}
		return errors.Join(write(filepath.Join(part, "list"), r.list), write(filepath.Join(part, "sig"), r.sig))
	})
}

// Take is for a test build that somebody sends: the program alone, or in one of the files that Ahoy's own scripts make.
// size is how much will come, or 0 if nobody knows. Like Fetch, it runs from the next start on.
func (s *Shop) Take(in io.Reader, size int64, progress func(done, all int64)) error {
	if !s.Tests || s.Notes == "" {
		return ErrOff
	}
	if !s.busy.TryLock() {
		return ErrBusy
	}
	defer s.busy.Unlock()
	if Trying(s.Notes) {
		return ErrTooSoon
	}
	return s.bring(max(size, 1)*3, func(part string) error { // three times as much when it is unpacked
		sent, to := filepath.Join(part, "sent"), filepath.Join(part, "program")
		if _, n, err := s.pour(sent, in, size, progress); err != nil {
			return err
		} else if size > 0 && n != size {
			return ErrDamaged
		}
		sum, err := s.unpack(sent, to)
		if err != nil {
			return err
		}
		if self, err := os.Executable(); err == nil && intact(self, sum) == nil {
			return ErrOutdated // the keeper wouldn't take it
		}
		if err := s.check(to); err != nil {
			return err
		}
		return errors.Join(os.Remove(sent), write(filepath.Join(part, "test"), []byte(sum+"\n")))
	})
}

func (s *Shop) unpack(sent, to string) (sum string, err error) {
	in, done, err := ahoyIn(sent)
	if err != nil {
		return "", err
	}
	defer done()
	sum, _, err = s.pour(to, in, 0, nil)
	return sum, err
}

func (s *Shop) check(path string) error {
	if s.Check != nil {
		return s.Check(path)
	}
	return ours(path)
}

// bring lets fill put the pieces of an update together in a folder of their own, and hands it to the keeper as a whole.
// size is about how big the program will be.
func (s *Shop) bring(size int64, fill func(part string) error) error {
	// Pieces of an earlier attempt go first, and so does a version that is waiting: this one is as new.
	part, done := filepath.Join(s.Home, come+".part"), filepath.Join(s.Home, come)
	if err := errors.Join(os.RemoveAll(part), os.RemoveAll(done)); err != nil {
		return err
	}
	if have, ok := free(s.Home); ok && have < s.need(size) {
		return ErrNoSpace
	}
	if err := os.Mkdir(part, 0o700); err != nil {
		return room(err)
	}
	defer os.RemoveAll(part) //nolint:errcheck // Next and Fetch try again
	if err := fill(part); err != nil {
		return err
	}
	if err := os.Rename(part, done); err != nil { // all of it at once
		return room(err)
	}
	return flush(s.Home)
}

// pour writes a file and says what is in it. Where all is known, one byte more is enough to see that it's too long.
func (s *Shop) pour(to string, in io.Reader, all int64, progress func(done, all int64)) (sum string, n int64, err error) {
	limit := all
	if limit == 0 {
		limit = fileLimit
	}
	hash := sha256.New()
	err = whole(to, 0o600, func(w io.Writer) error {
		tell := writeFunc(func(p []byte) (int, error) {
			if n += int64(len(p)); progress != nil && all > 0 {
				progress(min(n, all), all)
			}
			return len(p), nil
		})
		_, err := io.Copy(io.MultiWriter(w, hash, tell), io.LimitReader(in, limit+1))
		if err == nil && n > limit {
			err = ErrDamaged
		}
		return err
	})
	return hex.EncodeToString(hash.Sum(nil)), n, err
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
