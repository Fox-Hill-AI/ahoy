package hat

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// The numbers of the kernel for its devices, as in asm-generic/ioctl.h.
func iow(kind byte, nr, size uintptr) uintptr  { return 1<<30 | size<<16 | uintptr(kind)<<8 | nr }
func ior(kind byte, nr, size uintptr) uintptr  { return 2<<30 | size<<16 | uintptr(kind)<<8 | nr }
func iowr(kind byte, nr, size uintptr) uintptr { return 3<<30 | size<<16 | uintptr(kind)<<8 | nr }
func io(kind byte, nr uintptr) uintptr         { return uintptr(kind)<<8 | nr }

// ioctl calls the kernel until it isn't interrupted.
func ioctl(f *os.File, nr uintptr, arg unsafe.Pointer) error {
	for {
		_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), nr, uintptr(arg))
		switch e {
		case 0:
			return nil
		case syscall.EINTR:
		default:
			return e
		}
	}
}

/* ---------- the button ---------- */

const boardButton = 17

// From linux/gpio.h, version 2 of its interface.
type (
	chipInfo struct {
		name, label [32]byte
		lines       uint32
	}
	lineAttribute struct {
		id    uint32
		_     uint32
		value uint64 // or a smaller number at its start
		mask  uint64
	}
	lineConfig struct {
		flags      uint64
		attributes uint32
		_          [5]uint32
		attrs      [10]lineAttribute
	}
	lineRequest struct {
		offsets  [64]uint32
		consumer [32]byte
		config   lineConfig
		lines    uint32
		buffer   uint32
		_        [5]uint32
		fd       int32
	}
	lineEvent struct {
		_  uint64 // when
		id uint32 // 1 on, 2 off
		_  [9]uint32
	}
)

const (
	activeLow   = 1 << 1
	input       = 1 << 2
	edgeRising  = 1 << 4
	edgeFalling = 1 << 5
	pullUp      = 1 << 8
	debounce    = 3
)

// watchButton tells about every press, until ctx ends or the button is gone. The
// button connects its pin to ground.
func watchButton(ctx context.Context, pin int, press func(down bool)) error {
	chip, err := openPins()
	if err != nil {
		return err
	}
	defer chip.Close()
	r := lineRequest{lines: 1}
	r.offsets[0] = uint32(pin)
	copy(r.consumer[:], "ahoy")
	r.config.flags = input | activeLow | pullUp | edgeRising | edgeFalling
	r.config.attributes = 1
	r.config.attrs[0] = lineAttribute{id: debounce, mask: 1}
	*(*uint32)(unsafe.Pointer(&r.config.attrs[0].value)) = 10_000 // microseconds
	if err := ioctl(chip, iowr(0xB4, 7, unsafe.Sizeof(r)), unsafe.Pointer(&r)); err != nil {
		return fmt.Errorf("pin %d: %w", pin, err)
	}
	if err := syscall.SetNonblock(int(r.fd), true); err != nil { // so that closing it ends the reading
		return err
	}
	f := os.NewFile(uintptr(r.fd), "button")
	defer f.Close()
	defer context.AfterFunc(ctx, func() { _ = f.Close() })()
	b := make([]byte, 16*unsafe.Sizeof(lineEvent{}))
	for {
		n, err := f.Read(b)
		if err != nil {
			return err
		}
		for e := b[:n]; len(e) >= int(unsafe.Sizeof(lineEvent{})); e = e[unsafe.Sizeof(lineEvent{}):] {
			press(binary.NativeEndian.Uint32(e[8:]) == 1)
		}
	}
}

// openPins finds the chip with the pins of the Raspberry Pi: pinctrl-bcm2835 on a
// 3B, pinctrl-rp1 on a 5.
func openPins() (*os.File, error) {
	all, _ := filepath.Glob("/dev/gpiochip*")
	err := error(nil)
	for _, path := range all {
		f, e := os.OpenFile(path, os.O_RDWR|syscall.O_CLOEXEC, 0)
		if e != nil {
			err = e
			continue
		}
		var i chipInfo
		if e := ioctl(f, ior(0xB4, 1, unsafe.Sizeof(i)), unsafe.Pointer(&i)); e == nil && strings.HasPrefix(string(i.label[:]), "pinctrl-") {
			return f, nil
		}
		_ = f.Close()
	}
	if err == nil {
		err = errors.New("no pins of a Raspberry Pi here")
	}
	return nil, err
}

/* ---------- the lights ---------- */

// openLights gives a function that sets the three lights.
func openLights(log *slog.Logger) func([3]color) error {
	const path = "/dev/spidev0.0"
	var f *os.File
	var next time.Time
	said := false
	return func(is [3]color) error {
		if f == nil {
			if time.Now().Before(next) {
				return os.ErrNotExist
			}
			next = time.Now().Add(5 * time.Second)
			g, err := os.OpenFile(path, os.O_RDWR|syscall.O_CLOEXEC, 0)
			if err == nil {
				speed := uint32(1_000_000)
				if err = ioctl(g, iow('k', 4, 4), unsafe.Pointer(&speed)); err != nil {
					_ = g.Close()
				}
			}
			if err != nil {
				if !said {
					log.Warn("the lights don't work", "error", err)
					said = true
				}
				return err
			}
			f = g
		}
		_, err := f.Write(apa102(is))
		return err
	}
}
