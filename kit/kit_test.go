// Package kit has no Go in it but this test: the program of the kit's phone is C, because it runs on a very small chip.
package kit

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestCore runs the C tests of the phone. With clang or gcc from the last ten years they also look for every step
// outside of memory.
func TestCore(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("there is no C compiler here")
	}
	bin := filepath.Join(t.TempDir(), "test")
	build := exec.Command(cc, "-std=c11", "-Wall", "-Wextra", "-Wshadow", "-Werror", "-g", "-O1", "-fsanitize=address,undefined", "-fno-sanitize-recover=undefined",
		"-o", bin, "test.c", "phone.c", "sound.c", "wire.c", "-lm")
	build.Dir = "core"
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := exec.Command(bin).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
