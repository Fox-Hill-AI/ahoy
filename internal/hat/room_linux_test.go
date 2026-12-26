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
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
)

// TestRoom is not a test by itself. It is the room around a pretend board in an
// emulated computer: the kernel's snd-aloop is the sound card, gpio-sim the button, and uinput the keypad.
// See test/hat/README.md. It takes commands over the network, one on a line:
//
//	press 100     hold the button for 100 ms
//	plug          plug a number pad in, or out again
//	keys 79 96    press these keys on it, with the numbers that the kernel gives them
//	say 600       hum a tone of 600 Hz into the microphones, 0 stops
//	hear 440 600  how loud the last second at the speaker was, and how much of it is each tone
func TestRoom(t *testing.T) {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))

	// The volume is tried on another pretend sound card, because this one has none.
	dummy, _, err := Find(Config{Sound: "Dummy"})
	if err != nil {
		t.Error(err)
	} else if err := volumeWorks("/dev/snd/controlC" + dummy.Number); err != nil {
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

	var pad *os.File // hold mu
	var mu sync.Mutex

	at, err := find(Config{Sound: "Loopback:1"})
	if err != nil {
		t.Fatal(err)
	}
	// The pretend sound card takes over the way in which this side of it works. So it is the board, or like most
	// headsets with a USB plug: one microphone, and only the speed of music.
	kind := [2]how{{speed: 8000, channels: 2}, {speed: 8000, channels: 2}}
	if os.Getenv("KIND") == "phone" {
		kind = [2]how{{speed: 48000, channels: 1}, {speed: 48000, channels: 2}}
	}
	c, err := openAt(at.speaker.path("p"), at.mic.path("c"), kind, log)
	if err != nil {
		t.Fatal(err)
	}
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
				case "plug":
					mu.Lock()
					if pad != nil {
						_ = pad.Close()
						pad = nil
					} else if pad, err = plugPad(); err != nil {
						t.Error("the number pad: ", err)
					}
					mu.Unlock()
					fmt.Fprintln(conn, `{}`)
				case "keys":
					mu.Lock()
					for _, k := range num {
						for _, down := range []int32{1, 0} {
							for _, e := range []keyEvent{{kind: kindKey, code: uint16(k), value: down}, {}} { // each ends with an empty one
								if _, err := pad.Write(unsafe.Slice((*byte)(unsafe.Pointer(&e)), unsafe.Sizeof(e))); err != nil {
									t.Error("a key: ", err)
								}
							}
							time.Sleep(60 * time.Millisecond)
						}
					}
					mu.Unlock()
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

// plugPad makes a keyboard, as a number pad with a USB plug is one: most of them claim to have letters, too. The
// numbers are from linux/uinput.h.
func plugPad() (*os.File, error) {
	f, err := os.OpenFile("/dev/uinput", os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	set := func(nr, v uintptr) {
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), iow('U', nr, 4), v); e != 0 && err == nil {
			err = e
		}
	}
	set(100, kindKey)
	for k := range uintptr(120) {
		set(101, k)
	}
	setup := struct {
		id   [4]uint16
		name [80]byte
		_    uint32
	}{id: [4]uint16{3, 1, 1, 1}}
	copy(setup.name[:], "Number pad")
	if e := ioctl(f, iow('U', 3, unsafe.Sizeof(setup)), unsafe.Pointer(&setup)); e != nil && err == nil {
		err = e
	}
	if e := ioctl(f, io('U', 1), nil); e != nil && err == nil {
		err = e
	}
	return f, err
}
