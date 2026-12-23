package update

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// tries is how often a new program may start before we give up on it.
const tries = 3

// beside are the files that SQLite may have next to a database, and the database itself. The last one isn't worth a
// copy: SQLite makes it again.
var beside = []string{"", "-wal", "-journal", "-shm"}

// Locker is the keeper's side: it has the programs and says which one starts. Only one may use a folder at a time, and
// Ahoy must not be running while Next works.
type Locker struct {
	Dir     string            // for the keeper alone
	Home    string            // Ahoy's own folder
	Data    []string          // files in it that go back together with the program, such as "ahoy.db"
	Card    string            // the program on the card
	Version string            // of the program on the card
	Key     ed25519.PublicKey // of whoever makes releases; empty for none
	Say     func(string)      // for the log; may be nil
}

// Run is a program to start.
type Run struct {
	Path    string
	Version string
	Trial   bool // call Good when it has been answering for a while, and end it when it doesn't
}

func (l *Locker) say(format string, a ...any) {
	if l.Say != nil {
		l.Say(fmt.Sprintf(format, a...))
	}
}

// Next says what to start now. With an error nothing may start: the family's data are neither the old nor the new ones.
// Trying again later is safe.
func (l *Locker) Next() (Run, error) {
	card := Run{Path: l.Card, Version: l.Version}
	if err := os.MkdirAll(l.Dir, 0o755); err != nil {
		l.say("no updates: %v", err)
		return card, nil
	}
	s, err := recall(l.Dir)
	if err != nil {
		// The card's program doesn't open data that are too new for it, so it can't spoil them. We throw nothing away.
		l.say("%v", err)
	}
	unread := err != nil
	if s.Trial && !s.Back && s.Tries >= tries {
		if err := l.giveUp(&s, "it didn't keep running", true); err != nil {
			return Run{}, err
		}
	}
	if s.Back {
		if err := l.putBack(&s); err != nil {
			return Run{}, err
		}
	}
	if s.Now.Version != "" && !later(s.Now.Version, l.Version) {
		l.say("the card has version %s, which is as new as %s", l.Version, s.Now.Version)
		s = notes{Count: s.Count, Failed: s.Failed}
		if err := remember(l.Dir, &s); err != nil {
			return card, nil //nolint:nilerr // the card's program is the right one, with or without our notes
		}
	}
	if !s.Trial {
		if err := l.take(&s); err != nil {
			l.say("the update stays out: %v", err)
		}
	}
	for s.Now.Version != "" {
		path, err := l.whole(s.Now)
		switch {
		case err != nil && !s.Trial:
			// Its data may be too new for the card's program, but then that one says so and leaves them alone.
			l.say("version %s can't be read any more: %v", s.Now.Version, err)
			return card, nil
		case err != nil:
			if err := l.giveUp(&s, err.Error(), false); err != nil {
				return Run{}, err
			}
			if err := l.putBack(&s); err != nil {
				return Run{}, err
			}
			continue
		case s.Trial:
			s.Tries++
			if err := remember(l.Dir, &s); err != nil { // without the count, a program that doesn't run would come back for ever
				if err := l.giveUp(&s, err.Error(), false); err != nil {
					return Run{}, err
				}
				if err := l.putBack(&s); err != nil {
					return Run{}, err
				}
				continue
			}
		}
		l.tidy(s)
		return Run{Path: path, Version: s.Now.Version, Trial: s.Trial}, nil
	}
	if !unread {
		l.tidy(s)
	}
	return card, nil
}

// Good ends the trial. The keeper calls it while the program is running.
func (l *Locker) Good() error {
	s, err := recall(l.Dir)
	if err != nil {
		return err
	}
	if !s.Trial {
		return errors.New("no program is on trial")
	}
	s = notes{Count: s.Count, Now: s.Now, Failed: s.Failed}
	if err := remember(l.Dir, &s); err != nil {
		return err
	}
	l.tidy(s)
	// A second copy, because memory cards wear out, and from now on the way back is closed.
	if err := l.duplicate(l.at(s.Now), l.at(s.Now)+".2", s.Now.SHA256); err != nil {
		l.say("there is only one copy of version %s: %v", s.Now.Version, err)
	}
	return nil
}

func (l *Locker) at(p program) string { return filepath.Join(l.Dir, "ahoy-"+p.Version) }

// whole finds a copy of the program without a mistake in it, and repairs the other one.
func (l *Locker) whole(p program) (string, error) {
	path := l.at(p)
	err := intact(path, p.SHA256)
	if err == nil {
		return path, nil
	}
	if err := intact(path+".2", p.SHA256); err != nil {
		return "", err
	}
	l.say("version %s is damaged, its second copy isn't: %v", p.Version, err)
	if err := l.duplicate(path+".2", path, p.SHA256); err != nil {
		return path + ".2", nil //nolint:nilerr // the good one will do
	}
	return path, nil
}

/* ---------- a newer program ---------- */

// waiting reads the list that came with a program. The program itself may still be damaged.
func waiting(home fs.FS, key ed25519.PublicKey) (*Release, error) {
	list, err := some(home, come+"/list", listLimit)
	if err != nil {
		return nil, err
	}
	sig, err := some(home, come+"/sig", 1024)
	if err != nil {
		return nil, err
	}
	return read(key, list, sig)
}

func some(home fs.FS, name string, limit int64) ([]byte, error) {
	f, err := open(home, name)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // only read
	return io.ReadAll(io.LimitReader(f, limit))
}

// open takes only an ordinary file. Anything else could make us wait for ever.
func open(home fs.FS, name string) (fs.File, error) {
	i, err := fs.Stat(home, name)
	if err != nil {
		return nil, err
	}
	if !i.Mode().IsRegular() {
		return nil, fmt.Errorf("%s isn't a file", name)
	}
	return home.Open(name)
}

// take puts what Ahoy has fetched on trial. We are root and the folder is Ahoy's, so we never leave it, whatever is in
// there, and we don't use anything from it that we haven't copied and checked first.
func (l *Locker) take(s *notes) error {
	home, err := os.OpenRoot(l.Home)
	if err != nil {
		return err
	}
	defer home.Close() //nolint:errcheck // only read
	if _, err := home.Lstat(come); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	defer home.RemoveAll(come) //nolint:errcheck // then we look at it again next time
	r, err := waiting(home.FS(), l.Key)
	if err != nil {
		return err
	}
	if !later(r.Version, l.Version) || s.Now.Version != "" && !later(r.Version, s.Now.Version) && l.sound(s.Now) || slices.Contains(s.Failed, r.Version) {
		return ErrOutdated
	}
	f, err := r.file()
	if err != nil {
		return err
	}
	in, err := open(home.FS(), come+"/program")
	if err != nil {
		return err
	}
	defer in.Close() //nolint:errcheck // only read
	next := program{Version: r.Version, SHA256: f.SHA256}
	if err := l.pour(in, l.at(next), 0o755, f.SHA256, f.Size); err != nil {
		return err
	}
	copies, err := l.copyData(home)
	if err != nil {
		return fmt.Errorf("the family's data can't be copied first: %w", err)
	}
	n := notes{Count: s.Count, Now: next, Before: s.Now, Trial: true, Copies: copies, Failed: s.Failed}
	if err := remember(l.Dir, &n); err != nil {
		return err
	}
	*s = n
	return nil
}

func (l *Locker) sound(p program) bool {
	return intact(l.at(p), p.SHA256) == nil || intact(l.at(p)+".2", p.SHA256) == nil
}

func (l *Locker) pour(in io.Reader, to string, mode os.FileMode, sum string, size int64) error {
	return whole(to, mode, func(w io.Writer) error {
		hash := sha256.New()
		if _, err := io.Copy(io.MultiWriter(w, hash), io.LimitReader(in, size+1)); err != nil {
			return err
		}
		if hex.EncodeToString(hash.Sum(nil)) != sum {
			return ErrDamaged
		}
		return nil
	})
}

func (l *Locker) duplicate(from, to, sum string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close() //nolint:errcheck // only read
	return l.pour(in, to, 0o755, sum, fileLimit)
}

func intact(path, sum string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // only read
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != sum {
		return ErrDamaged
	}
	return nil
}

/* ---------- the family's data ---------- */

func (l *Locker) before() string { return filepath.Join(l.Dir, "before") }

// copyData copies them before a newer program sees them. Nothing else uses them at this moment.
func (l *Locker) copyData(home *os.Root) ([]copied, error) {
	if err := errors.Join(os.RemoveAll(l.before()), os.Mkdir(l.before(), 0o700)); err != nil {
		return nil, room(err)
	}
	var all []copied
	for _, f := range l.Data {
		for _, end := range beside {
			c := copied{Name: f + end}
			if end != "-shm" {
				sum, err := l.copyOne(home, c.Name)
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					return nil, err
				}
				c.SHA256 = sum
			}
			all = append(all, c)
		}
	}
	return all, nil
}

func (l *Locker) copyOne(home *os.Root, name string) (sum string, err error) {
	in, err := open(home.FS(), name)
	if err != nil {
		return "", err
	}
	defer in.Close() //nolint:errcheck // only read
	i, err := in.Stat()
	if err != nil {
		return "", err
	}
	hash, to := sha256.New(), filepath.Join(l.before(), name)
	if err := whole(to, i.Mode().Perm(), func(w io.Writer) error { _, err := io.Copy(io.MultiWriter(w, hash), in); return err }); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), own(to, i)
}

// giveUp decides to go back. From here on that is what happens, however often the power goes.
func (l *Locker) giveUp(s *notes, why string, blame bool) error {
	l.say("back from version %s to the one before: %s", s.Now.Version, why)
	if s.Tries > 0 { // it has seen the family's data
		for _, c := range s.Copies {
			if c.SHA256 == "" {
				continue
			}
			if err := intact(filepath.Join(l.before(), c.Name), c.SHA256); err != nil {
				// Half of the old data and half of the new ones would be worse than the new ones. If they are too new for the
				// older program, it says so and leaves them alone.
				l.say("the family's data stay as they are, the copy is damaged: %v", err)
				s.Copies = nil
				break
			}
		}
	} else {
		s.Copies = nil
	}
	s.Back = true
	if blame && !slices.Contains(s.Failed, s.Now.Version) {
		s.Failed = append(s.Failed, s.Now.Version)
	}
	err := remember(l.Dir, s)
	if errors.Is(err, ErrNoSpace) { // the program goes first, and there is room again
		_ = os.Remove(l.at(s.Now))
		err = remember(l.Dir, s)
	}
	return err
}

// putBack moves the copies to where they came from. It needs no room, and it can be cut off and started again.
func (l *Locker) putBack(s *notes) error {
	for _, c := range s.Copies {
		from, to := filepath.Join(l.before(), c.Name), filepath.Join(l.Home, c.Name)
		var err error
		if c.SHA256 == "" {
			err = os.RemoveAll(to)
		} else if _, err = os.Lstat(from); err == nil {
			if i, e := os.Lstat(to); e == nil && i.IsDir() {
				err = os.RemoveAll(to)
			}
			err = errors.Join(err, os.Rename(from, to))
		} else if errors.Is(err, os.ErrNotExist) { // we have been here before
			_, err = os.Lstat(to)
		}
		if err != nil {
			return fmt.Errorf("the family's data can't be put back: %w", err)
		}
	}
	if err := flush(l.Home); err != nil {
		return err
	}
	n := notes{Count: s.Count, Now: s.Before, Failed: s.Failed}
	if err := remember(l.Dir, &n); err != nil {
		return err
	}
	*s = n
	return nil
}

// tidy throws away what nobody needs any more. It only touches files that are ours.
func (l *Locker) tidy(s notes) {
	found, _ := os.ReadDir(l.Dir)
	for _, f := range found {
		name := f.Name()
		version, isProgram := strings.CutPrefix(strings.TrimSuffix(name, ".2"), "ahoy-")
		switch {
		case strings.HasPrefix(name, "new-"),
			name == "before" && len(s.Copies) == 0,
			isProgram && parse(version) != nil && version != s.Now.Version && version != s.Before.Version:
			_ = os.RemoveAll(filepath.Join(l.Dir, name))
		}
	}
}
