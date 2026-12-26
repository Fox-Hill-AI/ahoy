// Package chest packs everything a box remembers into one locked file, and unpacks it on another box.
//
// The file has to be locked, because whoever can read it can pretend to be the box: it holds the keys of all phones and
// of the box's own address, next to the family's messages. It is an ordinary age file (https://age-encryption.org) with a
// password, so it can be opened without Ahoy too: age -d copy.ahoy | tar xz
package chest

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
)

// What goes into a copy, by its place in the box's folder. Nothing else comes out of one either.
const data = "ahoy.db"

var files = []string{"box.json", "adapters.json", "bridge.json", "outside/account", "outside/tailscaled.state", "outside/certs/*"}

// about is the first thing in a copy.
const about = "about.json"

type label struct {
	Format  int       `json:"format"`
	Version string    `json:"version"` // of Ahoy
	Made    time.Time `json:"made"`
}

const format = 1

// effort is how long one guess at the password takes, as a power of two. 15 needs 32 MB. The smallest
// Raspberry Pis don't have room for much more.
const effort = 15

// Reasons why a copy can't be used.
var (
	ErrPassword = errors.New("the password is another one")
	ErrBroken   = errors.New("this isn't a whole copy")
	ErrNewer    = errors.New("the copy is from a newer Ahoy")
	ErrFull     = errors.New("there is no room for the copy")
)

// names of our own things in the box's folder.
const (
	packing   = ".copy-"     // while a copy is made, and the finished one
	unpacking = ".unpacking" // may be half done
	unpacked  = ".unpacked"  // whole, and waiting for Settle
)

// Pack writes a locked copy of the box in dir to a new file in dir, and says which. The box may go on working. The next
// Pack or Settle removes the file. spare is how many bytes have to stay free on the disk meanwhile.
func Pack(ctx context.Context, db *store.DB, dir, version, password string, spare int64) (name string, err error) {
	clean(dir)
	if err := db.Shrink(ctx); err != nil {
		return "", err
	}
	if free, ok := db.Disk(); ok && free-spare < 2*db.Size() { // what the database holds, plain and then locked
		return "", ErrFull
	}
	snap := filepath.Join(dir, packing+"data")
	if err := db.Backup(ctx, snap); err != nil {
		return "", err
	}
	defer os.Remove(snap) //nolint:errcheck // clean does it next time
	out, err := os.OpenFile(filepath.Join(dir, packing+"locked"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	defer func() {
		if err = errors.Join(err, out.Close()); err != nil {
			_ = os.Remove(out.Name())
		}
	}()
	key, err := age.NewScryptRecipient(strings.TrimSpace(password))
	if err != nil {
		return "", err
	}
	key.SetWorkFactor(effort)
	lock, err := age.Encrypt(out, key)
	if err != nil {
		return "", err
	}
	zip, _ := gzip.NewWriterLevel(lock, gzip.BestSpeed) // the level is right
	t := tar.NewWriter(zip)
	now := time.Now().UTC().Truncate(time.Second)
	first, err := json.Marshal(label{format, version, now})
	if err != nil {
		return "", err
	}
	if err := t.WriteHeader(&tar.Header{Name: about, Mode: 0o600, Size: int64(len(first)), ModTime: now}); err != nil {
		return "", err
	}
	if _, err := t.Write(first); err != nil {
		return "", err
	}
	put := func(name, from string) error {
		f, err := os.Open(from)
		if err != nil {
			return err
		}
		defer f.Close() //nolint:errcheck // only read
		i, err := f.Stat()
		if err != nil {
			return err
		}
		if err := t.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: i.Size(), ModTime: now}); err != nil {
			return err
		}
		_, err = io.Copy(t, patient{ctx, f})
		return err
	}
	if err := put(data, snap); err != nil {
		return "", err
	}
	for _, p := range files {
		found, _ := filepath.Glob(filepath.Join(dir, filepath.FromSlash(p))) // the patterns are right
		for _, f := range found {
			if i, err := os.Lstat(f); err != nil || !i.Mode().IsRegular() {
				continue
			}
			rel, err := filepath.Rel(dir, f)
			if err == nil {
				err = put(filepath.ToSlash(rel), f)
			}
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return "", err
			}
		}
	}
	if err := errors.Join(t.Close(), zip.Close(), lock.Close(), out.Sync()); err != nil {
		return "", err
	}
	return out.Name(), nil
}

// patient stops reading when nobody waits any more.
type patient struct {
	ctx context.Context
	io.Reader
}

func (p patient) Read(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	return p.Reader.Read(b)
}

// clean removes what an earlier copy left behind.
func clean(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, packing+"*"))
	for _, f := range old {
		_ = os.Remove(f)
	}
}

// most is how many files a copy may hold. A box has a handful of certificates.
const most = 100

// Unpack opens a copy and puts everything in it next to what the box in dir has now. Nothing changes for the box until
// Settle. room is how many bytes may be used. When all is well with the copy, last gets the folder where it is now, and
// may still say no.
func Unpack(ctx context.Context, copied io.Reader, password, dir string, room int64, last func(from string) error) error {
	key, err := age.NewScryptIdentity(strings.TrimSpace(password)) // the keyboards of phones like to add a space
	if err != nil {
		return ErrPassword // an empty one
	}
	key.SetMaxWorkFactor(effort)
	src, err := age.Decrypt(patient{ctx, copied}, key)
	if _, wrong := errors.AsType[*age.NoIdentityMatchError](err); wrong {
		return ErrPassword
	} else if err != nil {
		return errors.Join(ErrBroken, err)
	}
	zip, err := gzip.NewReader(src)
	if err != nil {
		return errors.Join(ErrBroken, err)
	}
	t := tar.NewReader(zip)

	// First the label: a newer Ahoy may pack other things.
	h, err := t.Next()
	if err != nil || h.Name != about {
		return errors.Join(ErrBroken, err)
	}
	var l label
	if err := json.NewDecoder(io.LimitReader(t, 4<<10)).Decode(&l); err != nil {
		return errors.Join(ErrBroken, err)
	}
	if l.Format > format {
		return ErrNewer
	}

	to := filepath.Join(dir, unpacking)
	if err := os.RemoveAll(to); err != nil {
		return err
	}
	defer os.RemoveAll(to) //nolint:errcheck // gone already when all went well
	for n := 0; ; n++ {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return errors.Join(ErrBroken, err)
		}
		if n == most {
			return fmt.Errorf("%w: it holds too many files", ErrBroken)
		}
		if h.Typeflag != tar.TypeReg || !known(h.Name) {
			return fmt.Errorf("%w: it holds %q", ErrBroken, h.Name)
		}
		if room -= h.Size; room < 0 {
			return ErrFull
		}
		if err := write(filepath.Join(to, filepath.FromSlash(h.Name)), t); err != nil {
			return err
		}
	}
	// The end of the tar isn't the end of the file. Reading on finds out whether the rest is as it was.
	if _, err := io.Copy(io.Discard, io.LimitReader(zip, 1<<20)); err != nil {
		return errors.Join(ErrBroken, err)
	}
	if _, err := io.Copy(io.Discard, io.LimitReader(src, 1<<20)); err != nil {
		return errors.Join(ErrBroken, err)
	}
	if err := look(filepath.Join(to, data), l.Made); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := last(to); err != nil {
		return err
	}
	if err := errors.Join(flush(filepath.Join(to, "outside", "certs")), flush(filepath.Join(to, "outside")), flush(to)); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(dir, unpacked)); err != nil {
		return err
	}
	if err := os.Rename(to, filepath.Join(dir, unpacked)); err != nil {
		return err
	}
	return flush(dir)
}

func known(name string) bool {
	return name == data || slices.ContainsFunc(files, func(p string) bool {
		ok, _ := path.Match(p, name)
		return ok && !strings.Contains(name, "..") && filepath.IsLocal(filepath.FromSlash(name))
	})
}

func write(name string, from io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	in := &reader{Reader: from}
	_, err = io.Copy(f, in)
	if in.err != nil {
		err = errors.Join(ErrBroken, err)
	}
	return errors.Join(err, f.Sync(), f.Close())
}

// reader remembers whose fault it was: a copy that ends too soon is another matter than a full disk.
type reader struct {
	io.Reader
	err error
}

func (r *reader) Read(b []byte) (int, error) {
	n, err := r.Reader.Read(b)
	if err != nil && !errors.Is(err, io.EOF) {
		r.err = err
	}
	return n, err
}

// newer is true when only a newer Ahoy can read the family's data in there.
func newer(name string) bool {
	if _, err := os.Stat(name); err != nil {
		return false
	}
	db, err := store.Open(name)
	if err == nil {
		err = db.Close()
	}
	return errors.Is(err, store.ErrNewer)
}

// look makes sure that the family's data can be read, and brings them up to date. It leaves a note for the captains: what
// they have changed since the copy was made is gone.
func look(name string, made time.Time) error {
	if _, err := os.Stat(name); err != nil {
		return errors.Join(ErrBroken, err)
	}
	db, err := store.Open(name)
	if errors.Is(err, store.ErrNewer) {
		return ErrNewer
	} else if err != nil {
		return errors.Join(ErrBroken, err)
	}
	family := false
	err = errors.Join(db.Check(), db.Do(func(tx *store.Tx) (err error) {
		if _, family, err = tx.Setting(store.OwnerKey); err != nil {
			return err
		}
		return tx.Set(store.RestoredKey, []byte(made.UTC().Format(time.RFC3339)))
	}), db.Close())
	if err == nil && !family {
		err = errors.New("no family lives in it")
	}
	if err != nil {
		return errors.Join(ErrBroken, err)
	}
	return nil
}

// Settle puts an unpacked copy in place of what the box in dir remembers, if there is one. Nothing may have the folder
// open. When the power goes in the middle, the next Settle does the rest.
func Settle(dir string) (bool, error) {
	clean(dir)
	_ = os.RemoveAll(filepath.Join(dir, unpacking))
	from := filepath.Join(dir, unpacked)
	if newer(filepath.Join(from, data)) { // from another version of Ahoy that ran only for a while
		return false, os.RemoveAll(from)
	}
	all, err := os.ReadDir(from)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	for _, x := range all {
		at := filepath.Join(dir, x.Name())
		old := []string{at}
		if x.Name() == data {
			old = append(old, at+"-wal", at+"-shm", at+"-journal") // these belong to the old one, and would spoil the new one
		}
		for _, f := range old {
			if err := os.RemoveAll(f); err != nil {
				return false, err
			}
		}
		if err := errors.Join(flush(dir), os.Rename(filepath.Join(from, x.Name()), at)); err != nil {
			return false, err
		}
	}
	return true, errors.Join(flush(dir), os.Remove(from))
}
