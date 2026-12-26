package bridge

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

// TestDamagedKeys: a list that makes no sense doesn't keep the telephones silent for ever. One that can't be read right
// now, and one in a copy, stay errors.
func TestDamagedKeys(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	for _, bad := range []string{"", `{"hall-1":{"ser`, "null", `{"hall-1":7}`, "\x00\x00\x00\x00"} {
		dir := t.TempDir()
		at := filepath.Join(dir, "bridge.json")
		if err := os.WriteFile(at, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Held(dir, "https://ahoy.example"); err == nil {
			t.Errorf("%q is no list", bad)
		}
		k, err := openKeys(dir, log)
		if err != nil {
			t.Errorf("%q: %v", bad, err)
			continue
		}
		if was, err := os.ReadFile(at + ".bad"); err != nil || string(was) != bad {
			t.Errorf("%q was thrown away: %q, %v", bad, was, err)
		}
		if err := k.set("hall-1", "https://ahoy.example", "key"); err != nil {
			t.Fatal(err)
		}
		if k, err = openKeys(dir, log); err != nil || k.get("hall-1", "https://ahoy.example") != "key" {
			t.Errorf("after %q the telephone doesn't stay: %v", bad, err)
		}
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "bridge.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := openKeys(dir, log); err == nil {
		t.Error("it can't be read now, and that may pass")
	}
}
