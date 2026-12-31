package bridge

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// keys remembers which telephone is whose: one key a line, in one small file
// that only this user can read.
type keys struct {
	path string
	mu   sync.Mutex
	m    map[string]account
}

type account struct {
	Server string `json:"server"`
	Key    string `json:"key"`
}

// errGarbled means that the file is there and can be read, but makes no sense.
var errGarbled = errors.New("bridge.json is damaged")

func readKeys(dir string) (*keys, error) {
	k := &keys{path: filepath.Join(dir, "bridge.json"), m: map[string]account{}}
	b, err := os.ReadFile(k.path)
	if errors.Is(err, fs.ErrNotExist) {
		return k, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &k.m); err != nil || k.m == nil {
		return nil, errors.Join(errGarbled, err)
	}
	return k, nil
}

// openKeys is for the bridge itself. When the file makes no sense, it is put aside, and the telephones are new ones that
// a captain has to give to somebody again. Otherwise they would stay silent for ever. A file that can't be read right now
// stays an error, because that may pass.
func openKeys(dir string, log *slog.Logger) (*keys, error) {
	if dir == "" {
		return &keys{m: map[string]account{}}, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	k, err := readKeys(dir)
	if !errors.Is(err, errGarbled) {
		return k, err
	}
	at := filepath.Join(dir, "bridge.json")
	if err := os.Rename(at, at+".bad"); err != nil {
		return nil, err
	}
	log.Warn("the telephones have to be set up again: what we knew about them is damaged", "error", err, "kept as", at+".bad")
	return readKeys(dir)
}

// Held says whether a telephone at the bridge that remembers its things in dir belongs to somebody on server. It is an
// error when what is there can't be read.
func Held(dir, server string) (bool, error) {
	k, err := readKeys(dir)
	if err != nil {
		return false, err
	}
	for _, a := range k.m {
		if a.Server == server && a.Key != "" {
			return true, nil
		}
	}
	return false, nil
}

// get finds the key of a line. A key for another server is of no use here.
func (k *keys) get(id, server string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if a := k.m[id]; a.Server == server {
		return a.Key
	}
	return ""
}

// set keeps a key, or forgets it when it is empty.
func (k *keys) set(id, server, key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if key == "" {
		delete(k.m, id)
	} else {
		k.m[id] = account{server, key}
	}
	if k.path == "" {
		return nil // only as long as the program runs
	}
	b, err := json.MarshalIndent(k.m, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(k.path), "bridge-*") // readable by this user only
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) //nolint:errcheck // gone already when all went well
	_, err = f.Write(b)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), k.path)
}
