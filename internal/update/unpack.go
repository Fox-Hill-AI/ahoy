package update

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"debug/buildinfo"
	"errors"
	"io"
	"os"
	"path"
	"runtime"
)

// aroundIt is how much else may be in a file with the program: the licenses and such.
const aroundIt = 32 << 20

// itself is the program in all of Ahoy's files, and where its source is.
const itself, source = "ahoy", "github.com/Fox-Hill-AI/ahoy/cmd/ahoy"

// inside finds the program in what comes: in a .tar.gz, or else it is the program itself. Nobody has signed what is around
// it, so there may only be so much of that.
func inside(in io.Reader) (io.Reader, error) {
	b := bufio.NewReaderSize(io.LimitReader(in, fileLimit), 32<<10)
	if head, _ := b.Peek(2); !bytes.Equal(head, []byte{0x1f, 0x8b}) {
		return b, nil
	}
	plain, err := gzip.NewReader(b)
	if err != nil {
		return nil, ErrDamaged
	}
	for files := tar.NewReader(io.LimitReader(plain, fileLimit+aroundIt)); ; {
		h, err := files.Next()
		switch {
		case errors.Is(err, io.EOF):
			return nil, ErrNoAhoy
		case err != nil:
			return nil, err
		case h.Size > aroundIt && path.Base(h.Name) != itself:
			return nil, ErrDamaged
		case h.Typeflag == tar.TypeReg && path.Base(h.Name) == itself:
			return files, nil
		}
	}
}

// ahoyIn opens the program in a file that is here, which may also be a .zip, such as the files for a memory card.
func ahoyIn(file string) (in io.Reader, done func(), err error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
		}
	}()
	i, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	done = func() { _ = f.Close() }
	if z, err := zip.NewReader(f, i.Size()); err == nil {
		for _, one := range z.File {
			if one.Mode().IsRegular() && path.Base(one.Name) == itself {
				in, err := one.Open()
				return in, done, err
			}
		}
		return nil, nil, ErrNoAhoy
	}
	in, err = inside(f)
	return in, done, err
}

// ours says whether a file is an Ahoy that runs on this kind of computer. It reads what the Go compiler has written into
// it, and doesn't start it.
func ours(file string) error {
	info, err := buildinfo.ReadFile(file)
	if err != nil || info.Path != source {
		return ErrNoAhoy
	}
	for _, s := range info.Settings {
		if s.Key == "GOOS" && s.Value != runtime.GOOS || s.Key == "GOARCH" && s.Value != runtime.GOARCH {
			return ErrOther
		}
	}
	return nil
}
