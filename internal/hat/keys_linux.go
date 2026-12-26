package hat

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// What the kernel calls the keys, from linux/input-event-codes.h. The keys of a telephone have numbers of their own
// there, from 0x200 on. No number pad uses them, but a keypad that the kernel knows by a device tree may.
var keyNames = map[uint16]byte{
	82: '0', 79: '1', 80: '2', 81: '3', 75: '4', 76: '5', 77: '6', 71: '7', 72: '8', 73: '9', // a number pad
	11: '0', 2: '1', 3: '2', 4: '3', 5: '4', 6: '5', 7: '6', 8: '7', 9: '8', 10: '9', // the row above the letters
	0x200: '0', 0x201: '1', 0x202: '2', 0x203: '3', 0x204: '4', 0x205: '5', 0x206: '6', 0x207: '7', 0x208: '8', 0x209: '9',
	55: '*', 0x20a: '*',
	98: '#', 83: '#', 53: '#', 52: '#', 0x20b: '#', // the slash and the point: a number pad has no #
	96: pickUp, 28: pickUp, 78: pickUp, 13: pickUp, 0x1bd: pickUp, // both Enter keys and the plus
	14: putDown, 74: putDown, 12: putDown, 1: putDown, 111: putDown, 0x1be: putDown, // Backspace, the minus, Esc and Delete
}

var shifted = map[uint16]byte{4: '#', 9: '*'}

const (
	keyMax     = 0x2ff
	leftShift  = 42
	rightShift = 54
)

func isLetter(code uint16) bool {
	return code >= 16 && code <= 25 || code >= 30 && code <= 38 || code >= 44 && code <= 50
}

// keyEvent is struct input_event. Its time is as long as the kernel's "long", twice.
type keyEvent struct {
	_     [2]uintptr
	kind  uint16
	code  uint16
	value int32
}

const (
	kindKey   = 1
	kindLight = 0x11
	numLight  = 0
)

// watchKeypads looks for keypads and listens to all of them, until ctx ends. There may be none, and they come and go.
func watchKeypads(log *slog.Logger) func(context.Context, func(int), func(byte)) error {
	type node struct{ dev, ino uint64 } // new whenever something is plugged in
	left := map[string]node{}           // keyboards that somebody types on. The telephone may start anew meanwhile
	return func(ctx context.Context, here func(int), press func(byte)) error {
		type look struct {
			node
			at syscall.Timespec // changes when the system gives us the right to open it, a moment after it was plugged in
		}
		type end struct {
			path string
			why  error
		}
		known := map[string]look{} // every keyboard, mouse and other thing we have looked at
		held := map[string]node{}
		gone := make(chan end)
		again := time.NewTicker(time.Second)
		defer again.Stop()
		letGo := func(e end) {
			if errors.Is(e.why, errKeyboard) {
				left[e.path] = held[e.path]
			}
			delete(held, e.path)
			here(len(held))
		}
		here(0)
		defer func() {
			for len(held) > 0 { // each lets go of its keypad when ctx ends
				letGo(<-gone)
			}
		}()
		for {
			all, _ := filepath.Glob("/dev/input/event*")
			for _, path := range all {
				var is syscall.Stat_t
				if syscall.Stat(path, &is) != nil {
					continue
				}
				id := node{uint64(is.Dev), is.Ino}
				if at := (look{id, is.Ctim}); held[path] == id || left[path] == id || known[path] == at {
					continue
				} else {
					known[path] = at
				}
				f, name, err := openKeypad(path)
				if err != nil {
					log.Warn("a keypad can't be used", "path", path, "error", err)
				}
				if f == nil {
					continue
				}
				log.Info("a keypad is here", "name", name)
				held[path] = id
				here(len(held))
				go func() {
					err := readKeypad(ctx, f, press)
					if ctx.Err() == nil {
						log.Info("a keypad is gone", "name", name, "why", err)
					}
					gone <- end{path, err}
				}()
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case e := <-gone:
				letGo(e)
			case <-again.C:
			}
		}
	}
}

// isKeypad says whether a device has the ten digits. Every Raspberry Pi has one with digits that nobody has plugged in:
// the remote control of a television, which comes through the HDMI cable. And the keyboard that is built into a laptop
// belongs to whoever uses the laptop. It has letters, and isn't on a plug, or an Apple says so in its name.
func isKeypad(bus uint16, name string, has []byte) bool {
	const usb, bluetooth, laptop, television = 3, 5, 0x11, 0x1e
	letters := false
	for code := range uint16(len(has) * 8) {
		letters = letters || isLetter(code) && has[code/8]&(1<<(code%8)) != 0
	}
	if bus == television || bus == laptop || letters && bus != usb && bus != bluetooth || strings.Contains(name, "Internal Keyboard") {
		return false
	}
	digits := map[byte]bool{}
	for code, k := range keyNames {
		if k >= '0' && k <= '9' && has[code/8]&(1<<(code%8)) != 0 {
			digits[k] = true
		}
	}
	return len(digits) == 10
}

// Keypads are the names of those that are plugged in.
func Keypads() (names []string, err error) {
	all, _ := filepath.Glob("/dev/input/event*")
	for _, path := range all {
		f, name, e := lookAt(path)
		if e != nil {
			err = e
		}
		if f != nil {
			_ = f.Close()
			names = append(names, name)
		}
	}
	return names, err
}

// lookAt opens a device if it is a keypad.
func lookAt(path string) (*os.File, string, error) {
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, "", err
	}
	var id [4]uint16 // the first is the bus
	var has [(keyMax + 1) / 8]byte
	err = ioctl(f, ior('E', 0x02, unsafe.Sizeof(id)), unsafe.Pointer(&id))
	if err == nil {
		err = ioctl(f, ior('E', 0x20+kindKey, unsafe.Sizeof(has)), unsafe.Pointer(&has))
	}
	var raw [80]byte
	_ = ioctl(f, ior('E', 0x06, unsafe.Sizeof(raw)), unsafe.Pointer(&raw))
	name := strings.TrimRight(string(raw[:]), "\x00 ")
	if err != nil || !isKeypad(id[0], name, has[:]) {
		_ = f.Close()
		return nil, "", err
	}
	return f, name, nil
}

// openKeypad opens a device if it is a keypad, and takes it for us alone. Nothing that is typed there should
// also reach the login of this computer.
func openKeypad(path string) (*os.File, string, error) {
	f, name, err := lookAt(path)
	if f == nil {
		return nil, "", err
	}
	one := int32(1)
	if err := ioctl(f, iow('E', 0x90, 4), unsafe.Pointer(&one)); err != nil {
		_ = f.Close()
		return nil, "", err
	}
	// Some number pads send arrows as long as the light for Num Lock is off.
	on := keyEvent{kind: kindLight, code: numLight, value: 1}
	_, _ = f.Write(unsafe.Slice((*byte)(unsafe.Pointer(&on)), unsafe.Sizeof(on)))
	return f, name, nil
}

// readKeypad passes on every press, until ctx ends or the keypad is gone. When somebody types a letter, it is a
// keyboard that they want to use for this computer, and it isn't ours any more until it is plugged in again.
func readKeypad(ctx context.Context, f *os.File, press func(byte)) error {
	defer f.Close()
	defer context.AfterFunc(ctx, func() { _ = f.Close() })()
	const long = unsafe.Sizeof(keyEvent{})
	b := make([]byte, 64*long)
	shift := false
	for {
		n, err := f.Read(b)
		if err != nil {
			return err
		}
		for e := b[:n]; len(e) >= int(long); e = e[long:] {
			v := e[unsafe.Offsetof(keyEvent{}.kind):]
			kind, code, down := binary.NativeEndian.Uint16(v), binary.NativeEndian.Uint16(v[2:]), binary.NativeEndian.Uint32(v[4:]) == 1 // 2 is a key that is held
			switch {
			case kind != kindKey:
			case code == leftShift || code == rightShift:
				shift = binary.NativeEndian.Uint32(v[4:]) != 0
			case !down:
			case isLetter(code):
				return errKeyboard
			default:
				k := keyNames[code]
				if s := shifted[code]; shift && s != 0 {
					k = s
				}
				if k != 0 {
					press(k)
				}
			}
		}
	}
}
