package light

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShow(t *testing.T) {
	d := t.TempDir()
	if err := show(d, Ready); err != nil {
		t.Errorf("a box without a light: %v", err)
	}
	for _, c := range []string{"red", "green", "blue"} {
		os.Mkdir(filepath.Join(d, "ahoy-"+c), 0o755)
		for _, f := range []string{"trigger", "brightness"} {
			os.WriteFile(filepath.Join(d, "ahoy-"+c, f), []byte("old and long"), 0o644)
		}
	}
	read := func(c string) string {
		var v []string
		for _, f := range []string{"trigger", "brightness"} {
			b, _ := os.ReadFile(filepath.Join(d, "ahoy-"+c, f))
			v = append(v, string(b))
		}
		return strings.Join(v, " ")
	}
	if err := show(d, Starting); err != nil {
		t.Fatal(err)
	}
	if read("blue") != "timer old and long" || read("green") != "none 0" {
		t.Errorf("starting: blue %q green %q", read("blue"), read("green"))
	}
	show(d, Ready)
	if read("green") != "none 1" || read("blue") != "none 0" {
		t.Errorf("ready: blue %q green %q", read("blue"), read("green"))
	}
}
