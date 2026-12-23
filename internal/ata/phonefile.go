package ata

import (
	"bufio"
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// PhoneFile is the text file that ReadPhone reads, with nothing changed in it yet.
//
//go:embed phone.txt
var PhoneFile []byte

// ReadPhone reads what a person wrote about the phone in a text file like PhoneFile. Without such a file the phone is
// an ordinary one. What can't be understood is left out and named in the error, the rest counts.
func ReadPhone(path string) (Phone, error) {
	p := Phone{RingVolts: 45}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	var wrong []error
	for s := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")))); s.Scan(); {
		key, value, ok := strings.Cut(s.Text(), "=")
		if !ok {
			continue // an explanation
		}
		key, value = strings.ToLower(strings.Join(strings.Fields(key), " ")), strings.ToLower(strings.TrimSpace(value))
		switch key + "=" + value {
		case "ring=45", "ring=":
			p.RingVolts = 45
		case "ring=50":
			p.RingVolts = 50
		case "ring=55":
			p.RingVolts = 55
		case "dial first=no", "dial first=":
			p.DialFirst = false
		case "dial first=yes":
			p.DialFirst = true
		default:
			wrong = append(wrong, fmt.Errorf("%s: don't know what %q means", path, strings.TrimSpace(s.Text())))
		}
	}
	return p, errors.Join(wrong...)
}
