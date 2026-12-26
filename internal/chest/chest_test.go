package chest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/Fox-Hill-AI/ahoy/internal/store"
)

const password = "nine purple boats"

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// home makes the folder of a box with a family in it, and leaves its data open.
func home(t *testing.T, family string) (string, *store.DB) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, data))
	must(t, err)
	t.Cleanup(func() { db.Close() })
	if family != "" {
		must(t, db.Do(func(tx *store.Tx) error {
			return errors.Join(tx.Set(store.OwnerKey, []byte(family)), tx.AddHome(store.Home{ID: family, Name: "Home of " + family, TZ: "UTC"}))
		}))
	}
	return dir, db
}

func put(t *testing.T, dir string, x map[string]string) {
	t.Helper()
	for name, text := range x {
		p := filepath.Join(dir, name)
		must(t, os.MkdirAll(filepath.Dir(p), 0o700))
		must(t, os.WriteFile(p, []byte(text), 0o600))
	}
}

// all is every file in a folder except the family's data.
func all(t *testing.T, dir string) map[string]string {
	t.Helper()
	x := map[string]string{}
	must(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), data) {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		x[rel] = string(b)
		return err
	}))
	return x
}

func family(t *testing.T, dir string) string { t.Helper(); return setting(t, dir, store.OwnerKey) }

func setting(t *testing.T, dir, key string) string {
	t.Helper()
	db, err := store.Open(filepath.Join(dir, data))
	must(t, err)
	defer db.Close()
	who := ""
	must(t, db.Do(func(tx *store.Tx) error { b, _, err := tx.Setting(key); who = string(b); return err }))
	return who
}

func pack(t *testing.T, dir string, db *store.DB) []byte {
	t.Helper()
	name, err := Pack(t.Context(), db, dir, "test", password, 0)
	must(t, err)
	b, err := os.ReadFile(name)
	must(t, err)
	if i, _ := os.Stat(name); i.Mode().Perm() != 0o600 {
		t.Errorf("others may read the copy: %v", i.Mode())
	}
	return b
}

func yes(string) error { return nil }

func unpack(t *testing.T, dir string, b []byte, word string) error {
	return Unpack(t.Context(), bytes.NewReader(b), word, dir, 1<<30, yes)
}

func TestANewBoxTakesOver(t *testing.T) {
	old, db := home(t, "rivers")
	things := map[string]string{"box.json": `{"name":"ahoy.example"}`, "adapters.json": "white box", "bridge.json": "keys", "outside/account": "7", "outside/tailscaled.state": "who we are", "outside/certs/ahoy.example.key": "secret", "outside/certs/ahoy.example.crt": "public"}
	put(t, old, things)
	put(t, old, map[string]string{"outside/tailscaled.log1.txt": "chatter", "notes.txt": "not ours"})
	b := pack(t, old, db)
	for _, secret := range []string{"rivers", "who we are", "white box"} {
		if bytes.Contains(b, []byte(secret)) {
			t.Errorf("anybody can read %q in the copy", secret)
		}
	}

	dir, fresh := home(t, "")
	put(t, dir, map[string]string{"box.json": "{}", "outside/tailscaled.state": "somebody new", "outside/certs/other.key": "of no use"})
	before := all(t, dir)
	if err := unpack(t, dir, b, "nine purple goats"); !errors.Is(err, ErrPassword) {
		t.Errorf("another password: %v", err)
	}
	must(t, unpack(t, dir, b, " "+password+" "))
	for name, text := range before {
		if got := all(t, dir)[name]; got != text {
			t.Errorf("%s changed while the box was running: %q", name, got)
		}
	}
	must(t, fresh.Close())
	put(t, dir, map[string]string{data + "-wal": "of the old data", data + "-shm": "of the old data"})

	done, err := Settle(dir)
	must(t, err)
	if !done || family(t, dir) != "rivers" {
		t.Errorf("settled %t, and the family is %q", done, family(t, dir))
	}
	if at, err := time.Parse(time.RFC3339, setting(t, dir, store.RestoredKey)); err != nil || time.Since(at) > time.Minute {
		t.Errorf("the captains see a copy from %v, %v", at, err)
	}
	if got := all(t, dir); len(got) != len(things) {
		t.Errorf("the new box has %v", got)
	} else {
		for name, text := range things {
			if got[name] != text {
				t.Errorf("%s is %q", name, got[name])
			}
		}
	}
	if done, err := Settle(dir); done || err != nil {
		t.Errorf("settles again: %t, %v", done, err)
	}

	// The old box cleans up behind itself.
	if _, err := Settle(old); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(old, ".*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

// The power may go at any time while a copy takes the place of what was there.
func TestAPowerCutInTheMiddle(t *testing.T) {
	old, db := home(t, "rivers")
	put(t, old, map[string]string{"box.json": "new", "bridge.json": "new", "outside/account": "new"})
	b := pack(t, old, db)
	for _, gone := range []string{data, "box.json", "outside"} {
		dir, fresh := home(t, "")
		put(t, dir, map[string]string{"box.json": "old", "outside/account": "old"})
		must(t, unpack(t, dir, b, password))
		must(t, fresh.Close())
		// One thing has moved already.
		must(t, os.RemoveAll(filepath.Join(dir, gone)))
		must(t, os.Rename(filepath.Join(dir, unpacked, gone), filepath.Join(dir, gone)))
		done, err := Settle(dir)
		must(t, err)
		if got := all(t, dir); !done || family(t, dir) != "rivers" || got["box.json"] != "new" || got["outside/account"] != "new" || got["bridge.json"] != "new" {
			t.Errorf("after %s: %t, %q, %v", gone, done, family(t, dir), got)
		}
	}
}

// A newer version may have unpacked it, and didn't keep running here. Its data are of no use to us, and ours stay.
func TestACopyThatIsTooNewByNow(t *testing.T) {
	old, db := home(t, "rivers")
	b := pack(t, old, db)
	dir, fresh := home(t, "harbors")
	must(t, unpack(t, dir, b, password))
	must(t, fresh.Close())
	later, err := sql.Open("sqlite", filepath.Join(dir, unpacked, data))
	must(t, err)
	_, err = later.Exec("PRAGMA user_version = 999")
	must(t, errors.Join(err, later.Close()))
	if done, err := Settle(dir); done || err != nil || family(t, dir) != "harbors" {
		t.Errorf("%t, %v, the family is %q", done, err, family(t, dir))
	}
	if _, err := os.Stat(filepath.Join(dir, unpacked)); !errors.Is(err, fs.ErrNotExist) {
		t.Error("it's still there")
	}
}

func TestABrokenCopyChangesNothing(t *testing.T) {
	old, db := home(t, "rivers")
	put(t, old, map[string]string{"box.json": strings.Repeat("x", 200_000)})
	b := pack(t, old, db)
	flipped := slices.Clone(b)
	flipped[len(flipped)-100] ^= 1
	_, nobody := home(t, "")
	many := make([]tar.Header, most+1)
	for i := range many {
		many[i].Name = fmt.Sprintf("outside/certs/%d.crt", i)
	}
	cases := map[string]struct {
		copied []byte
		want   error
	}{
		"half of it":       {b[:len(b)/2], ErrBroken},
		"without its end":  {b[:len(b)-1], ErrBroken},
		"one bit is wrong": {flipped, ErrBroken},
		"a photo":          {[]byte("\x89PNG and so on"), ErrBroken},
		"nothing":          {nil, ErrBroken},
		"no family":        {pack(t, t.TempDir(), nobody), ErrBroken},
		"no data":          {locked(t, `{"format":1}`, nil), ErrBroken},
		"junk for data":    {locked(t, `{"format":1}`, []tar.Header{{Name: data}}), ErrBroken},
		"from the future":  {locked(t, `{"format":2}`, nil), ErrNewer},
		"a way out":        {locked(t, `{"format":1}`, []tar.Header{{Name: "../box.json"}}), ErrBroken},
		"another way out":  {locked(t, `{"format":1}`, []tar.Header{{Name: "outside/certs/.."}}), ErrBroken},
		"from the root":    {locked(t, `{"format":1}`, []tar.Header{{Name: "/etc/passwd"}}), ErrBroken},
		"a link":           {locked(t, `{"format":1}`, []tar.Header{{Name: "box.json", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}}), ErrBroken},
		"no end of files":  {locked(t, `{"format":1}`, many), ErrBroken},
		"something else":   {locked(t, `{"format":1}`, []tar.Header{{Name: "start.sh"}}), ErrBroken},
	}
	for name, c := range cases {
		dir, _ := home(t, "")
		if err := unpack(t, dir, c.copied, password); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if left, _ := filepath.Glob(filepath.Join(dir, ".*")); len(left) > 0 {
			t.Errorf("%s leaves %v", name, left)
		}
	}
	dir, _ := home(t, "")
	if err := Unpack(t.Context(), bytes.NewReader(b), password, dir, 100_000, yes); !errors.Is(err, ErrFull) {
		t.Errorf("no room: %v", err)
	}
}

// The box has the last word, when it has seen what is in the copy.
func TestTheBoxSaysNo(t *testing.T) {
	old, db := home(t, "rivers")
	put(t, old, map[string]string{"box.json": "from the old box"})
	b := pack(t, old, db)
	dir, _ := home(t, "")
	no := errors.New("no")
	if err := Unpack(t.Context(), bytes.NewReader(b), password, dir, 1<<30, func(from string) error {
		if x, err := os.ReadFile(filepath.Join(from, "box.json")); string(x) != "from the old box" {
			t.Errorf("the box sees %q, %v", x, err)
		}
		return no
	}); !errors.Is(err, no) {
		t.Errorf("got %v", err)
	}
	if done, err := Settle(dir); done || err != nil {
		t.Errorf("goes on with it: %t, %v", done, err)
	}
}

// locked makes a copy by hand, with files that all say "hello".
func locked(t *testing.T, first string, more []tar.Header) []byte {
	t.Helper()
	var out bytes.Buffer
	key, err := age.NewScryptRecipient(password)
	must(t, err)
	key.SetWorkFactor(10)
	lock, err := age.Encrypt(&out, key)
	must(t, err)
	zip := gzip.NewWriter(lock)
	w := tar.NewWriter(zip)
	if !json.Valid([]byte(first)) {
		t.Fatal(first)
	}
	must(t, w.WriteHeader(&tar.Header{Name: about, Mode: 0o600, Size: int64(len(first))}))
	_, err = w.Write([]byte(first))
	must(t, err)
	for _, h := range more {
		h.Mode = 0o600
		if h.Typeflag == 0 {
			h.Size = 5
		}
		must(t, w.WriteHeader(&h))
		if h.Size > 0 {
			_, err = w.Write([]byte("hello"))
			must(t, err)
		}
	}
	must(t, errors.Join(w.Close(), zip.Close(), lock.Close()))
	return out.Bytes()
}
