//go:build linux

package update

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestSmallCard uses a real, very small file system. It needs the right to mount one.
func TestSmallCard(t *testing.T) {
	card := t.TempDir()
	if err := syscall.Mount("tmpfs", card, "tmpfs", 0, "size=40m"); err != nil {
		t.Skip("no right to mount:", err)
	}
	t.Cleanup(func() { _ = syscall.Unmount(card, 0) })
	const mb = 1 << 20
	h := newHome(t)
	h.dir, h.home = filepath.Join(card, "keeper"), filepath.Join(card, "ahoy")
	h.must(os.Mkdir(h.home, 0o700))
	family := strings.Repeat("f", 10*mb)
	h.put("ahoy.db", family)
	h.m.release("0.2.0", strings.Repeat("2", 4*mb))
	if err := h.fetch("0.1.0"); !errors.Is(err, ErrNoSpace) { // 2*4 + 10 + 32 is more than the 30 that are left
		t.Fatal(err)
	}
	h.want(names(h.home), "ahoy.db")
	h.must(syscall.Mount("tmpfs", card, "tmpfs", syscall.MS_REMOUNT, "size=80m"))
	h.must(h.fetch("0.1.0"))
	fill := func() {
		h.Helper()
		f, err := os.OpenFile(filepath.Join(h.home, "fill"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		h.must(err)
		for err == nil {
			_, err = f.Write(make([]byte, 4096))
		}
		_ = f.Close()
	}
	// The card fills up before the keeper has its own copy: the old one goes on, and the download makes room again.
	fill()
	h.runs("0.1.0")
	h.want(names(h.home), "ahoy.db fill")
	h.must(os.Remove(filepath.Join(h.home, "fill")))
	h.runs("0.1.0")

	// It fills up during the trial: the box still finds back, with the family's data.
	h.must(h.fetch("0.1.0"))
	h.runs("0.2.0?")
	h.put("ahoy.db", strings.Repeat("n", 10*mb))
	fill()
	h.runs("0.1.0")
	if h.words("ahoy.db") != family {
		t.Fatal("the family's data aren't back")
	}
}
