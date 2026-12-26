package ata

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadPhone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "phone.txt")
	if p, err := ReadPhone(path); err != nil || p != (Phone{RingVolts: 45}) {
		t.Errorf("no file: %v %v", p, err)
	}
	plain, err := os.ReadFile("phone.txt")
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]Phone{
		string(plain): {45, false},
		"":            {45, false},
		"\xef\xbb\xbfring = 55\r\ndial first = yes": {55, true},
		"  RING=50 \n Dial  First =YES\n":           {50, true},
		"ring =\ndial first =":                      {45, false},
	} {
		os.WriteFile(path, []byte(in), 0o600)
		if p, err := ReadPhone(path); err != nil || p != want {
			t.Errorf("%q: %v %v", in, p, err)
		}
	}
	os.WriteFile(path, []byte("ring = 90\ndial first = yes\n"), 0o600)
	if p, err := ReadPhone(path); err == nil || p != (Phone{45, true}) {
		t.Errorf("a wrong line: %v %v", p, err)
	}
}
