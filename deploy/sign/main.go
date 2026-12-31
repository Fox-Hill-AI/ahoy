// Command sign makes the list that an Ahoy box looks at in the Helm to find a newer version, and signs it. The Release
// workflow runs it with the finished downloads:
//
//	go run ./deploy/sign VERSION OUT NEWS
//
// Check the published list against the public key, program archives and release notes without a secret:
//
//	go run ./deploy/sign verify VERSION OUT NEWS
//
// It reads the programs out of OUT/ahoy_linux_*.tar.gz, and what is new out of the file NEWS. It writes OUT/update.json and
// OUT/update.json.sig. The key comes from AHOY_SIGNING_KEY, an OpenSSH private key like the ones ssh-keygen makes. Without
// it there is no list, and the boxes stay as they are.
//
//	go run ./deploy/sign key < KEY
//
// shows the public half of a key as internal/update/key.go wants it.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Fox-Hill-AI/ahoy/internal/update"
	"golang.org/x/crypto/ssh"
)

func main() {
	if err := run(os.Args[1:], os.Getenv("AHOY_SIGNING_KEY")); err != nil {
		fmt.Fprintln(os.Stderr, "sign:", err)
		os.Exit(1)
	}
}

func run(args []string, secret string) error {
	switch {
	case len(args) == 4 && args[0] == "verify":
		return verify(args[1], args[2], args[3], update.Makers())
	case len(args) == 1 && args[0] == "key":
		b, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<16))
		if err != nil {
			return err
		}
		key, err := parse(string(b))
		if err != nil {
			return err
		}
		fmt.Println(base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)))
		return nil
	case len(args) != 3:
		return errors.New("usage: go run ./deploy/sign [verify] VERSION OUT NEWS")
	case strings.TrimSpace(secret) == "":
		fmt.Fprintln(os.Stderr, "sign: there is no AHOY_SIGNING_KEY, so no box will hear of this version")
		return nil
	}
	key, err := parse(secret)
	if err != nil {
		return err
	}
	if !update.Makers().Equal(key.Public()) {
		return errors.New("the boxes wouldn't believe this key: its public half isn't the one in internal/update/key.go")
	}
	return list(args[0], args[1], args[2], key)
}

func parse(secret string) (ed25519.PrivateKey, error) {
	// Some ways of storing a secret lose the last line break, and Windows adds one more character to each.
	secret = strings.TrimSpace(strings.ReplaceAll(secret, "\r", "")) + "\n"
	k, err := ssh.ParseRawPrivateKey([]byte(secret))
	if err != nil {
		return nil, errors.New("AHOY_SIGNING_KEY can't be read as an OpenSSH private key") // the error could show parts of it
	}
	if key, ok := k.(*ed25519.PrivateKey); ok {
		return *key, nil
	}
	return nil, errors.New("AHOY_SIGNING_KEY isn't an ed25519 key: ssh-keygen -t ed25519 makes one")
}

// most is how many characters of news a phone shows without scrolling.
const most = 400

func list(version, out, news string, key ed25519.PrivateKey) error {
	b, err := manifest(version, out, news)
	if err != nil {
		return err
	}
	to := filepath.Join(out, "update.json")
	return errors.Join(os.WriteFile(to, b, 0o644), os.WriteFile(to+".sig", []byte(update.Sign(key, b)+"\n"), 0o644)) //nolint:gosec // everybody may read them
}

func verify(version, out, news string, key ed25519.PublicKey) error {
	path := filepath.Join(out, "update.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sig, err := os.ReadFile(path + ".sig")
	if err != nil {
		return err
	}
	if _, err := update.VerifyList(key, b, sig); err != nil {
		return err
	}
	want, err := manifest(version, out, news)
	if err != nil {
		return err
	}
	if !bytes.Equal(b, want) {
		return errors.New("the signed list doesn't match this version, its news or its downloads")
	}
	return nil
}

func manifest(version, out, news string) ([]byte, error) {
	if !update.ValidVersion(version) {
		return nil, fmt.Errorf("%q isn't a number like 0.2.0", version)
	}
	b, err := os.ReadFile(news)
	if err != nil {
		return nil, err
	}
	r := update.Release{Version: version, Notes: strings.Join(strings.Fields(string(b)), " "), Files: map[string]update.File{}}
	if n := utf8.RuneCountInString(r.Notes); n == 0 || n > most {
		return nil, fmt.Errorf("%s should say in at most %d characters what is new, and it has %d", news, most, n)
	}
	for _, arch := range []string{"amd64", "arm64", "arm"} {
		name := "ahoy_linux_" + arch + ".tar.gz"
		f, err := program(filepath.Join(out, name))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		f.URL = "../../download/v" + version + "/" + name // the list is at releases/latest/download
		r.Files["linux-"+arch] = f
	}
	if b, err = json.MarshalIndent(r, "", "  "); err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// program is the one inside a .tar.gz.
func program(file string) (update.File, error) {
	f, err := os.Open(file)
	if err != nil {
		return update.File{}, err
	}
	defer f.Close() //nolint:errcheck // only read
	z, err := gzip.NewReader(f)
	if err != nil {
		return update.File{}, err
	}
	for files := tar.NewReader(z); ; {
		h, err := files.Next()
		if errors.Is(err, io.EOF) {
			return update.File{}, errors.New("there is no program in it")
		}
		if err != nil {
			return update.File{}, err
		}
		if h.Name != "ahoy" || h.Typeflag != tar.TypeReg {
			continue
		}
		sum := sha256.New()
		n, err := io.Copy(sum, files) //nolint:gosec // we have packed it
		return update.File{Size: n, SHA256: hex.EncodeToString(sum.Sum(nil))}, err
	}
}
