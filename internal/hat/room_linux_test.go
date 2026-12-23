//go:build emulator

package hat

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
)

// TestRoom is not a test by itself. It is the room around a pretend board in an
// emulated computer: the kernel's snd-aloop is the sound card, gpio-sim the button.
// See test/hat/README.md. It takes commands over the network, one on a line:
//
//	press 100     hold the button for 100 ms
//	say 600       hum a tone of 600 Hz into the microphones, 0 stops
//	hear 440 600  how loud the last second at the speaker was, and how much of it is each tone
func TestRoom(t *testing.T) {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))

	// The volume is tried on another pretend sound card, because this one has none.
	if n, err := findCard("Dummy"); err != nil {
		t.Error(err)
	} else if err := volumeWorks("/dev/snd/controlC" + n); err != nil {
		t.Error("the volume: ", err)
	} else {
		log.Info("the volume can be set")
	}

	pulls, _ := filepath.Glob("/sys/devices/platform/gpio-sim.*/gpiochip*/sim_gpio17/pull")
	if len(pulls) != 1 {
		t.Fatal("no pretend button")
	}
	pull := func(v string) {
		if err := os.WriteFile(pulls[0], []byte(v), 0); err != nil {
			t.Error(err)
		}
	}
	pull("pull-up")

	n, err := findCard("Loopback")
	if err != nil {
		t.Fatal(err)
	}
	c, err := openPCM("/dev/snd/pcmC"+n+"D1", 8000, log)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var heard []float64
	var hum float64
	go func() {
		at, past := 0, make([]float64, 400)
		for {
			mu.Lock()
			hz := hum
			mu.Unlock()
			var mic [block]float64
			for i := range mic {
				p := past[len(past)-block+i-128:]
				mic[i] = .3*p[0] + .1*past[len(past)-block+i-200] // from the speaker, and from a wall
				if hz > 0 {
					mic[i] += .05 * math.Sin(2*math.Pi*hz*float64(at)/8000)
				}
				at++
			}
			h, _, err := c.Swap(&mic)
			if err != nil && !errors.Is(err, errHole) {
				log.Error("the room is gone", "error", err)
				return
			}
			past = append(past[block:], h[:]...)
			mu.Lock()
			heard = append(heard, h[:]...)
			if n := len(heard) - 8000; n > 0 {
				heard = heard[n:]
			}
			mu.Unlock()
		}
	}()

	l, err := net.Listen("tcp", ":7000")
	if err != nil {
		t.Fatal(err)
	}
	log.Info("the room is ready")
	for {
		conn, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			defer conn.Close()
			for r := bufio.NewScanner(conn); r.Scan(); {
				w := strings.Fields(r.Text())
				if len(w) == 0 {
					continue
				}
				var num []float64
				for _, x := range w[1:] {
					v, _ := strconv.ParseFloat(x, 64)
					num = append(num, v)
				}
				switch w[0] {
				case "press":
					pull("pull-down")
					time.Sleep(time.Duration(num[0]) * time.Millisecond)
					pull("pull-up")
					fmt.Fprintln(conn, `{}`)
				case "say":
					mu.Lock()
					hum = num[0]
					mu.Unlock()
					fmt.Fprintln(conn, `{}`)
				case "hear":
					mu.Lock()
					x := append([]float64(nil), heard...)
					mu.Unlock()
					b := make([]byte, len(x))
					for i, v := range x {
						b[i] = media.Encode(int16(32767 * v))
					}
					share := []float64{}
					for _, hz := range num {
						share = append(share, media.Share(b, hz))
					}
					_ = json.NewEncoder(conn).Encode(map[string]any{"loud": loudness(x), "share": share})
				}
			}
		}()
	}
}

func volumeWorks(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, want := range []int{77, 12} {
		v := elemValue{id: elemID{kind: 2}, value: [128]int{want, want}}
		copy(v.id.name[:], "Master Volume")
		if err := ioctl(f, iowr('U', 0x13, unsafe.Sizeof(v)), unsafe.Pointer(&v)); err != nil {
			return err
		}
		got := elemValue{id: elemID{kind: 2}}
		copy(got.id.name[:], "Master Volume")
		if err := ioctl(f, iowr('U', 0x12, unsafe.Sizeof(v)), unsafe.Pointer(&got)); err != nil {
			return err
		}
		if got.value[0] != want || got.value[1] != want {
			return fmt.Errorf("%v instead of %d", got.value[:2], want)
		}
	}
	return nil
}
