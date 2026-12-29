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
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

// tries is how often a new program may start before we give up on it. Starts that couldn't show anything don't count, up to
// spares of them.
const tries, spares = 3, 10

// An update has to be copied, together with the family's data, before systemd loses its patience with us: nothing runs
// meanwhile, and it would start all over again. And when the power goes twice at that, a third time isn't worth it.
const (
	copyTime = 5 * time.Minute
	cuts     = 2
)

// beside are the files that SQLite may have next to a database, and the database itself. The last one isn't worth a
// copy: SQLite makes it again.
var beside = []string{"", "-wal", "-journal", "-shm"}

// Data are Ahoy's files that go back together with the program. bridge.json has the keys of the home phones, and the
// database knows which of them count. The passwords of the adapters and the sign-in at Tailscale have really changed when
// they change, so those files stay.
var Data = []string{"ahoy.db", "bridge.json"}

// Locker is the keeper's side: it has the programs and says which one starts. Only one may use a folder at a time, and
// Ahoy must not be running while Next works.
type Locker struct {
	Dir     string            // for the keeper alone
	Home    string            // Ahoy's own folder
	Data    []string          // files in it that go back together with the program
	Card    string            // the program on the card
	Version string            // of the program on the card
	Key     ed25519.PublicKey // of whoever makes releases; empty for none
	Tests   bool              // take test builds, too: programs that nobody has signed
	Say     func(string)      // for the log; may be nil
	Ask     func() error      // says once more, just before a trial ends well, why it can't; may be nil

	again int       // how often reading has failed, one time after the other
	until time.Time // when an update has to be here
}

// patient is how often we try to read something again that is there, before we take it for lost.
const patient = 5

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
		if l.retry(err) {
			return Run{}, err
		}
		l.say("no updates: %v", err)
		return card, nil
	}
	s, err := recall(l.Dir)
	if err != nil {
		l.say("%v", err)
		if l.retry(err) {
			return Run{}, err
		}
		if s.Now = l.guess(); s.Now.Version != "" {
			_ = remember(l.Dir, &s) // else we guess again next time
		}
	} else if err := mend(l.Dir, &s); err != nil {
		l.say("only one of the notes is whole: %v", err)
	}
	unread := err != nil
	if asked := l.askedBack(); s.Trial && !s.Back && (asked || s.Tries-s.Spared >= tries) {
		why := "it didn't keep running"
		if asked {
			why = "somebody has asked for it"
		}
		if err := l.back(&s, why, true); err != nil {
			return Run{}, err
		}
	} else if s.Back {
		if err := l.putBack(&s); err != nil {
			return Run{}, err
		}
	}
	if s.Now.test() && !l.Tests { // somebody has taken the permission away
		if s.Trial {
			if err := l.back(&s, "test builds aren't allowed here any more", false); err != nil {
				return Run{}, err
			}
		} else {
			s.Now = program{}
			if err := remember(l.Dir, &s); err != nil {
				l.say("%v", err)
			}
		}
	}
	if s.Now.Version != "" && !l.stays(s.Now) {
		l.say("the card has version %s, which goes before %s", l.Version, s.Now.Version)
		s = notes{Count: s.Count, Failed: s.Failed}
		if err := remember(l.Dir, &s); err != nil {
			return card, nil //nolint:nilerr // the card's program is the right one, with or without our notes
		}
	}
	if !s.Trial {
		l.forget(goBack) // left from somewhere
		if err := l.take(&s); err != nil {
			l.say("the update stays out: %v", err)
			if errors.Is(err, errUnsure) && l.retry(err) {
				return Run{}, err
			}
			if s.Gone != "" { // that was about an earlier one
				s.Gone = ""
				_ = remember(l.Dir, &s)
			}
		}
	}
	for s.Now.Version != "" {
		path, err := l.whole(s.Now)
		switch {
		case err != nil && l.retry(err):
			return Run{}, fmt.Errorf("version %s can't be read: %w", s.Now.Version, err)
		case err != nil && !s.Trial:
			l.say("version %s can't be read any more: %v", s.Now.Version, err)
			// Its data may be too new for the card's program, but then that one says so and leaves them alone.
			return card, nil
		case err != nil:
			if err := l.back(&s, err.Error(), false); err != nil {
				return Run{}, err
			}
			continue
		case s.Trial:
			s.Tries++
			if err := remember(l.Dir, &s); err != nil { // without the count, a program that doesn't run would come back for ever
				if err := l.back(&s, err.Error(), false); err != nil {
					return Run{}, err
				}
				continue
			}
		}
		if !s.Trial && intact(path+".2", s.Now.SHA256) != nil && path == l.at(s.Now) {
			if err := l.duplicate(path, path+".2", s.Now.SHA256); err != nil {
				l.say("there is only one copy of version %s: %v", s.Now.Version, err)
			}
		}
		l.again = 0
		l.tidy(s)
		return Run{Path: path, Version: s.Now.Version, Trial: s.Trial}, nil
	}
	l.again = 0
	if !unread {
		l.tidy(s)
	}
	return card, nil
}

// stays says whether a newer program still goes before the one on the card. A test build has no number to compare. It
// stays until somebody puts another program on the card.
func (l *Locker) stays(p program) bool {
	if !p.test() {
		return later(p.Version, l.Version)
	}
	now, err := sum(l.Card)
	return err != nil || now == p.Card
}

// goBack is a file in Ahoy's folder: somebody there wants the program from before the trial.
const goBack = "update.back"

func (l *Locker) askedBack() bool {
	_, err := os.Lstat(filepath.Join(l.Home, goBack))
	return err == nil
}

// forget removes something from Ahoy's folder, and never leaves that.
func (l *Locker) forget(name string) {
	home, err := os.OpenRoot(l.Home)
	if err != nil {
		return
	}
	defer home.Close() //nolint:errcheck // nothing is open for writing
	if err := home.RemoveAll(name); err != nil {
		l.say("%v", err)
	}
}

// Trial is one start of a program on trial.
type Trial struct {
	Version string
	Try     int
	Over    bool // we go back at the next start, and nothing can change that
}

// Trial says what is on trial. ok is false when nothing is.
func (l *Locker) Trial() (t Trial, ok bool, err error) {
	s, err := recall(l.Dir)
	return Trial{s.Now.Version, s.Tries, s.Back}, err == nil && s.Trial, err
}

// Lock is for a keeper that isn't one single process: nobody else uses the folder until unlock.
func (l *Locker) Lock() (unlock func(), err error) {
	if err := os.MkdirAll(l.Dir, 0o755); err != nil {
		return nil, err
	}
	return lock(filepath.Join(l.Dir, "lock"))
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
	if _, err := l.whole(s.Now); err != nil { // the way back is still open
		return fmt.Errorf("version %s can't be read: %w", s.Now.Version, err)
	}
	// Reading it takes a moment, and somebody may have asked for the one before in the meantime.
	if s.Back || l.askedBack() {
		return fmt.Errorf("version %s has to go", s.Now.Version)
	}
	if l.Ask != nil {
		if err := l.Ask(); err != nil {
			return err
		}
	}
	s = notes{Count: s.Count, Now: s.Now, Failed: s.Failed}
	if err := remember(l.Dir, &s); err != nil {
		return err
	}
	l.tidy(s)
	// A second copy, because memory cards wear out. When it fails, Next makes it at the next start.
	if err := l.duplicate(l.at(s.Now), l.at(s.Now)+".2", s.Now.SHA256); err != nil {
		l.say("there is only one copy of version %s: %v", s.Now.Version, err)
	}
	return nil
}

// Bad ends a trial that didn't go well, also while the program is still running: the next start is the one before it, with the
// family's data from then. Without blame somebody may bring the same version again.
func (l *Locker) Bad(why string, blame bool) error {
	s, err := recall(l.Dir)
	if err != nil {
		return err
	}
	if !s.Trial {
		return errors.New("no program is on trial")
	}
	if s.Back {
		return nil
	}
	return l.giveUp(&s, why, blame)
}

// Spare takes back that this start counts, because it can't show whether the program runs, for example without the internet.
func (l *Locker) Spare() error {
	s, err := recall(l.Dir)
	if err != nil || !s.Trial || s.Back || s.Spared >= spares {
		return err
	}
	s.Spared++
	return remember(l.Dir, &s)
}

// retry says whether we should try to read something again: a card may only have a bad moment.
func (l *Locker) retry(err error) bool {
	if lost(err) || l.again >= patient {
		return false
	}
	l.again++
	return true
}

// errUnsure is for notes that may be there or not. Only reading them again tells.
var errUnsure = errors.New("the notes can't be written")

func lost(err error) bool { return errors.Is(err, ErrDamaged) || errors.Is(err, os.ErrNotExist) }

// guess is for when all notes are lost. A program with two copies has run well here, and the family's data may be too new
// for the card's one.
func (l *Locker) guess() (now program) {
	found, _ := os.ReadDir(l.Dir)
	for _, f := range found {
		v, isProgram := strings.CutPrefix(strings.TrimSuffix(f.Name(), ".2"), "ahoy-")
		p := program{Version: v}
		if !isProgram || !strings.HasSuffix(f.Name(), ".2") || p.test() && !l.Tests || !p.test() && !later(v, l.Version) || now.Version != "" && !later(v, now.Version) {
			continue
		}
		var err error
		if p.test() {
			if p.Card, err = sum(l.Card); err != nil {
				continue
			}
			p.Base = l.Version
		}
		if p.SHA256, err = sum(l.at(p)); err == nil && intact(l.at(p)+".2", p.SHA256) == nil {
			now = p
		}
	}
	return now
}

func (l *Locker) at(p program) string { return filepath.Join(l.Dir, "ahoy-"+p.Version) }

// whole finds a copy of the program without a mistake in it, and repairs the other one.
func (l *Locker) whole(p program) (string, error) {
	path := l.at(p)
	err := intact(path, p.SHA256)
	if err == nil {
		return path, nil
	}
	if second := intact(path+".2", p.SHA256); second != nil {
		if lost(err) {
			err = second
		}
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
	return VerifyList(key, list, sig)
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
func (l *Locker) take(s *notes) (err error) {
	home, err := os.OpenRoot(l.Home)
	if err != nil {
		return err
	}
	defer home.Close() //nolint:errcheck // only read
	if _, err := home.Lstat(come); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	defer home.RemoveAll(come) //nolint:errcheck // then we look at it again next time
	next, size, err := l.comes(home.FS(), s)
	if err != nil {
		return err
	}
	in, err := open(home.FS(), come+"/program")
	if err != nil {
		return err
	}
	defer in.Close() //nolint:errcheck // only read
	if s.Taking >= cuts {
		s.Taking = 0
		return errors.Join(errors.New("it was cut off again and again"), remember(l.Dir, s))
	}
	s.Taking++
	if err := remember(l.Dir, s); err != nil {
		s.Taking--
		return err
	}
	defer func() {
		if s.Taking = 0; err != nil && !errors.Is(err, errUnsure) {
			_ = remember(l.Dir, s) // else the next one gets a try less
		}
	}()
	l.until = time.Now().Add(copyTime)
	if err := l.pour(l.hurried(in), l.at(next), 0o755, next.SHA256, size); err != nil {
		return err
	}
	copies, err := l.copyData(home)
	if err != nil {
		return fmt.Errorf("the family's data can't be copied first: %w", err)
	}
	n := notes{Count: s.Count, Now: next, Trial: true, Copies: copies, Failed: s.Failed}
	if s.Now.Version != next.Version {
		n.Before = s.Now
	}
	if err := remember(l.Dir, &n); err != nil {
		// If they are there all the same, the program would be on trial next time, with copies that are old by then.
		s.Count = n.Count
		if remember(l.Dir, s) != nil {
			err = fmt.Errorf("%w: %w", errUnsure, err)
		}
		return err
	}
	*s = n
	return nil
}

// comes says what Ahoy has fetched, and how big it may be, if we want it. The program itself may still be damaged.
func (l *Locker) comes(home fs.FS, s *notes) (next program, size int64, err error) {
	have := s.Now.Version != "" && l.sound(s.Now)
	if next, err = unsigned(home); !errors.Is(err, os.ErrNotExist) {
		switch {
		case err != nil:
			return next, 0, err
		case !l.Tests:
			return next, 0, ErrNotOurs
		}
		if next.Card, err = sum(l.Card); err != nil {
			return next, 0, err
		}
		next.Base = l.Version
		if s.Now.Version != "" {
			next.Base = s.Now.release()
		}
		if have && s.Now.SHA256 == next.SHA256 || s.Now.Version == "" && next.Card == next.SHA256 {
			return next, 0, ErrOutdated
		}
		return next, fileLimit, nil
	}
	r, err := waiting(home, l.Key)
	if err != nil {
		return next, 0, err
	}
	if !later(r.Version, l.Version) || have && !later(r.Version, s.Now.release()) || slices.Contains(s.Failed, r.Version) {
		return next, 0, ErrOutdated
	}
	f, err := r.file()
	return program{Version: r.Version, SHA256: f.SHA256}, f.Size, err
}

// unsigned reads what came with a test build. Its error is os.ErrNotExist when what came isn't one.
func unsigned(home fs.FS) (p program, err error) {
	b, err := some(home, come+"/test", 100)
	if err != nil {
		return p, err
	}
	if p.SHA256 = strings.TrimSpace(string(b)); !isSum.MatchString(p.SHA256) {
		return program{}, ErrDamaged
	}
	p.Version = unnumbered + p.SHA256[:12]
	return p, nil
}

var isSum = regexp.MustCompile(`^[0-9a-f]{64}$`)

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

// hurried reads until it takes too long.
func (l *Locker) hurried(in io.Reader) io.Reader {
	return readFunc(func(p []byte) (int, error) {
		if time.Now().After(l.until) {
			return 0, errors.New("it takes too long to copy")
		}
		return in.Read(p)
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

func intact(path, want string) error {
	got, err := sum(path)
	if err == nil && got != want {
		err = ErrDamaged
	}
	return err
}

func sum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close() //nolint:errcheck // only read
	hash := sha256.New()
	_, err = io.Copy(hash, f)
	return hex.EncodeToString(hash.Sum(nil)), err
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
	hash := sha256.New()
	err = wholeLike(filepath.Join(l.before(), name), i.Mode().Perm(), i, func(w io.Writer) error {
		_, err := io.Copy(io.MultiWriter(w, hash), l.hurried(in))
		return err
	})
	return hex.EncodeToString(hash.Sum(nil)), err
}

// back ends a trial that didn't go well.
func (l *Locker) back(s *notes, why string, blame bool) error {
	if err := l.giveUp(s, why, blame); err != nil {
		return err
	}
	return l.putBack(s)
}

// giveUp decides to go back. From here on that is what happens, however often the power goes.
func (l *Locker) giveUp(s *notes, why string, blame bool) error {
	if s.Tries > 0 { // it has seen the family's data
		for _, c := range s.Copies {
			if c.SHA256 == "" {
				continue
			}
			err := intact(filepath.Join(l.before(), c.Name), c.SHA256)
			if err == nil {
				continue
			}
			if l.retry(err) {
				return fmt.Errorf("the copy of the family's data can't be read: %w", err)
			}
			// Half of the old data and half of the new ones would be worse than the new ones.
			l.say("the family's data stay as they are, the copy is damaged: %v", err)
			s.Copies = nil
			break
		}
	} else {
		s.Copies = nil
	}
	l.say("back from version %s to the one before: %s", s.Now.Version, why)
	s.Back = true
	if blame && !s.Now.test() && !slices.Contains(s.Failed, s.Now.Version) { // whoever sends a test build again means it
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
			err = errors.Join(err, move(from, to))
		} else if errors.Is(err, os.ErrNotExist) { // we have been here before
			_, err = os.Lstat(to)
		}
		if err != nil {
			return fmt.Errorf("the family's data can't be put back: %w", err)
		}
	}
	// Nobody may bring a program during a trial. So what is there now comes from the one that has to go, or is that one.
	l.forget(come)
	l.forget(goBack)
	if err := flush(l.Home); err != nil {
		return err
	}
	n := notes{Count: s.Count, Now: s.Before, Failed: s.Failed, Gone: s.Now.Version}
	if n.Now.test() && !l.Tests { // somebody has taken the permission away
		n.Now = program{}
	}
	if err := remember(l.Dir, &n); err != nil {
		return err
	}
	*s = n
	return nil
}

// move also works from one disk to another.
func move(from, to string) error {
	err := os.Rename(from, to)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close() //nolint:errcheck // only read
	i, err := in.Stat()
	if err != nil {
		return err
	}
	if err := wholeLike(to, i.Mode().Perm(), i, func(w io.Writer) error { _, err := io.Copy(w, in); return err }); err != nil {
		return err
	}
	return os.Remove(from)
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
			isProgram && (parse(version) != nil || testName.MatchString(version)) && version != s.Now.Version && version != s.Before.Version:
			_ = os.RemoveAll(filepath.Join(l.Dir, name))
		}
	}
}
