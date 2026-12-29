package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/ed25519"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Fox-Hill-AI/ahoy/internal/update"
	"golang.org/x/crypto/ssh"
)

func secret(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey, string) {
	t.Helper()
	pub, key, _ := ed25519.GenerateKey(nil)
	b, err := ssh.MarshalPrivateKey(key, "a test")
	if err != nil {
		t.Fatal(err)
	}
	return pub, key, string(pem.EncodeToMemory(b))
}

func TestParse(t *testing.T) {
	_, key, s := secret(t)
	for what, x := range map[string]string{"as it is": s, "without the last line break": strings.TrimSpace(s), "from Windows": strings.ReplaceAll(s, "\n", "\r\n")} {
		if got, err := parse(x); err != nil || !got.Equal(key) {
			t.Errorf("%s: %v", what, err)
		}
	}
	for _, x := range []string{"", "nonsense", s[:100]} {
		if _, err := parse(x); err == nil || strings.Contains(err.Error(), "nonsense") {
			t.Errorf("%q: %v", x, err)
		}
	}
}

func TestRun(t *testing.T) {
	_, _, s := secret(t)
	dir := t.TempDir()
	if err := run([]string{"0.2.0", dir, "news"}, ""); err != nil {
		t.Error("a fork without a key can't make releases:", err)
	}
	if err := run([]string{"0.2.0", dir, "news"}, s); err == nil || !strings.Contains(err.Error(), "wouldn't believe") {
		t.Error("somebody else's key:", err)
	}
	if err := run([]string{"0.2.0"}, s); err == nil {
		t.Error("no folder")
	}
}

func TestMakers(t *testing.T) {
	if len(update.Makers()) != ed25519.PublicKeySize {
		t.Error("the boxes know no key")
	}
}

// TestList goes the whole way, from the downloads to a box that fetches one.
func TestList(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("there are only boxes with Linux")
	}
	pub, key, _ := secret(t)
	site := t.TempDir()
	out := filepath.Join(site, "releases/download/v0.2.0")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, arch := range []string{"amd64", "arm64", "arm"} {
		pack(t, filepath.Join(out, "ahoy_linux_"+arch+".tar.gz"), "Ahoy for "+arch)
	}
	news := filepath.Join(t.TempDir(), "news.txt")
	write := func(s string) {
		if err := os.WriteFile(news, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{"", " \n", strings.Repeat("long ", 100)} {
		if write(bad); list("0.2.0", out, news, key) == nil {
			t.Errorf("%q is no news", bad)
		}
	}
	write("The bell\nis louder.\n")
	for _, bad := range []string{"v0.2.0", "0.02.0", "0.2.1000000"} {
		if list(bad, out, news, key) == nil {
			t.Errorf("a box would refuse %q", bad)
		}
	}
	if err := list("0.2.0", out, news, key); err != nil {
		t.Fatal(err)
	}
	if err := verify("0.2.0", out, news, pub); err != nil {
		t.Fatal(err)
	}
	other, _, _ := secret(t)
	if err := verify("0.2.0", out, news, other); err != update.ErrNotOurs {
		t.Errorf("unexpected result for a different signing key: %v", err)
	}
	if err := verify("0.2.1", out, news, pub); err == nil {
		t.Error("accepted a list for a different version")
	}
	write("Different news.")
	if err := verify("0.2.0", out, news, pub); err == nil {
		t.Error("accepted a list with different news")
	}
	write("The bell is louder.")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = strings.Replace(r.URL.Path, "/releases/latest/download/", "/releases/download/v0.2.0/", 1) // as GitHub does
		http.FileServer(http.Dir(site)).ServeHTTP(w, r)
	}))
	defer srv.Close()
	home := t.TempDir()
	s := update.Shop{List: srv.URL + "/releases/latest/download/update.json", Key: pub, Version: "0.1.0", Home: home, Notes: t.TempDir()}
	r, err := s.Newer(t.Context())
	if err != nil || r == nil || r.Notes != "The bell is louder." {
		t.Fatal(r, err)
	}
	if err := s.Fetch(t.Context(), r, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "update/program")); string(b) != "Ahoy for "+runtime.GOARCH {
		t.Errorf("the box has %q", b)
	}

	pack(t, filepath.Join(out, "ahoy_linux_arm.tar.gz"), "A different program")
	if err := verify("0.2.0", out, news, pub); err == nil {
		t.Error("accepted a different program for arm")
	}
	if err := os.Remove(filepath.Join(out, "ahoy_linux_arm.tar.gz")); err != nil {
		t.Fatal(err)
	}
	if list("0.2.0", out, news, key) == nil {
		t.Error("a download is missing")
	}
	pack(t, filepath.Join(out, "ahoy_linux_arm.tar.gz"), "")
	if list("0.2.0", out, news, key) == nil {
		t.Error("a download has no program")
	}
}

func pack(t *testing.T, to, program string) {
	t.Helper()
	f, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	z := gzip.NewWriter(f)
	w := tar.NewWriter(z)
	put := func(name, words string) {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(words)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(words))
	}
	put("LICENSE", "words")
	if program != "" {
		put("ahoy", program)
	}
	for _, c := range []interface{ Close() error }{w, z, f} {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
