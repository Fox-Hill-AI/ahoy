package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoarse(t *testing.T) {
	wave := func() []float64 {
		x := make([]float64, 8000)
		for i := range x {
			x[i] = .5 * math.Sin(2*math.Pi*300*float64(i)/8000)
		}
		return x
	}
	different := func(x []float64) int {
		all := map[float64]bool{}
		for _, v := range x {
			all[v] = true
		}
		return len(all)
	}
	if x, y := wave(), coarse(wave(), 8000, 16); len(x) != len(y) || math.Abs(x[17]-y[17]) > 1./32768 {
		t.Error("nothing to change, and it did change")
	}
	for _, samples := range []int{8000, 3000, 2000, 100} { // 3000 doesn't fit into 8000
		x, changes := coarse(wave(), samples, 16), 0
		for i := 1; i < len(x); i++ {
			if x[i] != x[i-1] {
				changes++
			}
		}
		if changes > samples || samples > 100 && changes < samples*9/10 {
			t.Errorf("%d numbers for a second instead of %d", changes, samples)
		}
	}
	if n := different(coarse(wave(), 8000, 3)); n > 8 || n < 4 {
		t.Errorf("3 bits made %d different numbers", n)
	}
	if n := different(coarse(wave(), 8000, 1)); n != 2 {
		t.Errorf("1 bit made %d different numbers", n)
	}
	if s := numbers(coarse(wave(), 2000, 16), 2000); !strings.Contains(s, " 2000 numbers") || len(strings.Fields(strings.Split(s, "\n")[1])) != 10 {
		t.Errorf("%s", s)
	}
	if s := numbers(make([]float64, 8000), 8000); !strings.Contains(s, "nothing at all") {
		t.Errorf("%s", s)
	}
	for loud, want := range map[float64]int{0: 0, .001: 0, .1: 10, 1: 16, 2: 16} {
		if m := meter(loud); strings.Count(m, "*") != want {
			t.Error(fmt.Sprint(loud), m)
		}
	}
}

// TestSettingsOfTheServices: "ahoy sound" tries the card that the phone uses.
func TestSettingsOfTheServices(t *testing.T) {
	for _, k := range []string{"AHOY_SOUND", "AHOY_MIC", "AHOY_VOLUME", "AHOY_PHONE"} {
		t.Setenv(k, "") // puts back what was there
		os.Unsetenv(k)
	}
	t.Setenv("AHOY_MIC", "mine")
	dir := t.TempDir()
	first, second := filepath.Join(dir, "box.conf"), filepath.Join(dir, "phone.conf")
	for path, text := range map[string]string{first: "# AHOY_VOLUME=2\n#AHOY_VOLUME=3\nAHOY_PHONE=true\n AHOY_SOUND=\"USB Audio\"\nAHOY_MIC=theirs\n", second: "AHOY_SOUND=other\nAHOY_VOLUME=9"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fromSettings(first, second, filepath.Join(dir, "nothing.conf"))
	for k, want := range map[string]string{"AHOY_SOUND": "USB Audio", "AHOY_MIC": "mine", "AHOY_VOLUME": "9", "AHOY_PHONE": ""} {
		if got := os.Getenv(k); got != want {
			t.Errorf("%s is %q, want %q", k, got, want)
		}
	}
}
