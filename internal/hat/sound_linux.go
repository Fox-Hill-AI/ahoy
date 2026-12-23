package hat

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/Fox-Hill-AI/ahoy/internal/media"
)

// From sound/asound.h. A uintptr is as long as the kernel's "long".
type (
	interval struct{ min, max, flags uint32 }
	hwParams struct {
		flags                                        uint32
		masks                                        [8][8]uint32 // the first three are used
		intervals                                    [21]interval // the first twelve are used
		wanted, changed, info, bits, rateNum, rateBy uint32
		fifo                                         uintptr
		_                                            [64]byte
	}
	swParams struct {
		stamp, step, sleep                    uint32
		avail, align, start, stop, hush, fill uintptr
		boundary                              uintptr
		proto, stampKind                      uint32
		_                                     [56]byte
	}
	transfer struct {
		done   int
		buffer unsafe.Pointer
		frames uintptr
	}
	elemID struct {
		num, kind, device, sub uint32
		name                   [44]byte
		index                  uint32
	}
	elemValue struct {
		id    elemID
		_     [2]uint32
		value [128]int
		_     [128]byte
	}
)

const (
	maskAccess, maskFormat, maskSub = 0, 1, 2
	rangeChannels                   = 10 - 8
	rangeRate                       = 11 - 8
	rangePeriod                     = 13 - 8
	rangePeriods                    = 15 - 8
	rangeBuffer                     = 17 - 8

	interleaved = 3
	s16le       = 2

	ahead = 4 // blocks that wait in the sound card: 64 ms, in which this program may be late
	fit   = 12
)

// stream is one direction of a sound card.
type stream struct {
	f     *os.File
	write bool
	buf   []int16
}

func openStream(path string, write bool, rate int) (*stream, error) {
	// Without O_NONBLOCK a card that somebody else uses would keep us waiting.
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	s := &stream{f: f, write: write, buf: make([]int16, 2*block*rate/media.Rate)}
	if err := s.setUp(rate); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("%s at %d Hz: %w", path, rate, err)
	}
	return s, nil
}

func (s *stream) setUp(rate int) error {
	if err := syscall.SetNonblock(int(s.f.Fd()), false); err != nil { // from now on it keeps our pace
		return err
	}
	var h hwParams
	for i := range h.masks {
		for j := range h.masks[i] {
			h.masks[i][j] = ^uint32(0)
		}
	}
	for i := range h.intervals {
		h.intervals[i].max = ^uint32(0)
	}
	only := func(m, bit int) { h.masks[m] = [8]uint32{1 << bit} }
	only(maskAccess, interleaved)
	only(maskFormat, s16le)
	only(maskSub, 0)
	const whole = 1 << 2 // only whole numbers
	period := uint32(block * rate / media.Rate)
	h.intervals[rangeChannels] = interval{2, 2, whole}
	h.intervals[rangeRate] = interval{uint32(rate), uint32(rate), whole}
	h.intervals[rangePeriod] = interval{period, period, whole}
	h.intervals[rangePeriods] = interval{ahead + 2, fit, whole}
	h.wanted = ^uint32(0)
	if err := ioctl(s.f, iowr('A', 0x11, unsafe.Sizeof(h)), unsafe.Pointer(&h)); err != nil {
		return err
	}
	size := uintptr(h.intervals[rangeBuffer].min)
	w := swParams{step: 1, avail: uintptr(period), align: 1, start: 1 << 30, stop: size}
	return ioctl(s.f, iowr('A', 0x13, unsafe.Sizeof(w)), unsafe.Pointer(&w))
}

// move writes or reads the whole buffer.
func (s *stream) move() error {
	nr := ior('A', 0x51, unsafe.Sizeof(transfer{}))
	if s.write {
		nr = iow('A', 0x50, unsafe.Sizeof(transfer{}))
	}
	for b := s.buf; len(b) > 0; {
		t := transfer{buffer: unsafe.Pointer(&b[0]), frames: uintptr(len(b) / 2)}
		if err := ioctl(s.f, nr, unsafe.Pointer(&t)); err != nil {
			return err
		}
		if t.done <= 0 {
			return errors.New("the sound card does nothing")
		}
		b = b[2*t.done:]
	}
	return nil
}

func (s *stream) do(nr uintptr) error { return ioctl(s.f, io('A', nr), nil) }

const (
	prepare = 0x40
	start   = 0x42
	drop    = 0x43
)

// pcm is a sound card in use.
type pcm struct {
	out, in  *stream
	linked   bool
	up, down *resample
	waiting  [][block]float64 // was written and not played yet
	log      *slog.Logger
	broke    int // times in a row
	last     time.Time
}

// openCard opens a sound card for both directions. An empty name finds the board.
func openCard(name string, s settings, log *slog.Logger) (card, error) {
	name, device, _ := strings.Cut(name, ":")
	if device == "" {
		device = "0"
	}
	n, err := findCard(name)
	if err != nil {
		return nil, err
	}
	setMixer("/dev/snd/controlC"+n, s, log)
	path := "/dev/snd/pcmC" + n + "D" + device
	// The chip on the board can do 8000 by itself. The others are for sound cards that can't.
	var why []error
	for _, rate := range []int{8000, 16000, 48000} {
		c, err := openPCM(path, rate, log)
		if err == nil {
			return c, nil
		}
		why = append(why, err)
	}
	return nil, errors.Join(why...)
}

func openPCM(path string, rate int, log *slog.Logger) (*pcm, error) {
	out, err := openStream(path+"p", true, rate)
	if err != nil {
		return nil, err
	}
	in, err := openStream(path+"c", false, rate)
	if err != nil {
		_ = out.f.Close()
		return nil, err
	}
	c := &pcm{out: out, in: in, up: newResample(rate / media.Rate), down: newResample(rate / media.Rate), log: log}
	// The board's sound chip makes the clock for both directions, and only runs once the
	// speaker is prepared. Without a clock the Raspberry Pi can't empty what is left from
	// last time on the microphones' side, and newer kernels then refuse. A linked pair is
	// prepared in the order that the kernel likes, so this has to come first.
	if err := errors.Join(out.do(prepare), in.do(prepare)); err != nil {
		_ = errors.Join(out.f.Close(), in.f.Close())
		return nil, fmt.Errorf("%s at %d Hz can't start: %w", path, rate, err)
	}
	// Linked, both directions start at the same moment.
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, out.f.Fd(), iow('A', 0x60, 4), in.f.Fd())
	c.linked = e == 0
	if err := c.begin(); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// begin starts from silence.
func (c *pcm) begin() error {
	if err := c.out.do(prepare); err != nil {
		return err
	}
	if err := c.in.do(prepare); err != nil {
		return err
	}
	clear(c.out.buf)
	c.waiting = c.waiting[:0]
	for range ahead {
		if err := c.out.move(); err != nil {
			return err
		}
		c.waiting = append(c.waiting, [block]float64{})
	}
	if err := c.out.do(start); err != nil {
		return err
	}
	if !c.linked {
		return c.in.do(start)
	}
	return nil
}

func (c *pcm) Swap(play *[block]float64) (heard, played [block]float64, err error) {
	err = c.in.move()
	if err == nil {
		c.up.up(play, c.out.buf)
		err = c.out.move()
	}
	if err != nil {
		// This program was late, or something else shook the sound card. It starts again.
		if c.broke++; c.broke > 5 || errors.Is(err, syscall.ENODEV) {
			return heard, played, err
		}
		c.log.Debug(errHole.Error(), "why", err, "since", time.Since(c.last).Round(time.Millisecond))
		c.last = time.Now()
		_ = c.out.do(drop)
		_ = c.in.do(drop)
		if err := c.begin(); err != nil {
			return heard, played, err
		}
		return heard, played, errHole
	}
	c.broke, c.last = 0, time.Now()
	c.down.down(c.in.buf, &heard)
	played = c.waiting[0]
	copy(c.waiting, c.waiting[1:])
	c.waiting[len(c.waiting)-1] = *play
	return heard, played, nil
}

func (c *pcm) Close() error {
	_ = c.out.do(drop)
	_ = c.in.do(drop)
	return errors.Join(c.out.f.Close(), c.in.f.Close())
}

// findCard gives the number of a sound card.
func findCard(name string) (string, error) {
	all, _ := filepath.Glob("/proc/asound/card[0-9]*/id")
	var names []string
	for _, path := range all {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		id := strings.TrimSpace(string(b))
		if id == name || name == "" && strings.HasPrefix(id, "seeed2mic") {
			return strings.TrimPrefix(filepath.Base(filepath.Dir(path)), "card"), nil
		}
		names = append(names, id)
	}
	if name == "" {
		name = "the 2-Mics Pi HAT"
	}
	if names == nil {
		return "", fmt.Errorf("no sound card, looked for %s", name)
	}
	return "", fmt.Errorf("no sound card for %s, only %s", name, strings.Join(names, ", "))
}

// setMixer sets the volume. The names are those of the TLV320AIC3104, the sound
// chip of version 2.0. Its numbers are steps of half a dB.
func setMixer(path string, s settings, log *slog.Logger) {
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		log.Warn("can't set the volume", "error", err)
		return
	}
	defer f.Close()
	var missing []string
	loud := 118 + 2*s.speaker()
	for _, c := range []struct {
		name  string
		value int
	}{
		{"PCM Playback Volume", 127},
		// The board doesn't say which of the outputs its speaker hangs on, so all get the same.
		{"HP DAC Playback Volume", loud},
		{"HPCOM DAC Playback Volume", loud},
		{"Line DAC Playback Volume", loud},
		// Up to 9 dB more, which would come on top of what the settings say.
		{"HP Playback Volume", 0},
		{"HPCOM Playback Volume", 0},
		{"Line Playback Volume", 0},
		{"HP Playback Switch", 1},
		{"HPCOM Playback Switch", 1},
		{"Line Playback Switch", 1},
		{"Left PGA Mixer Line1L Switch", 1},
		{"Right PGA Mixer Line1R Switch", 1},
		{"AGC Switch", 0}, // it would confuse the echo filter
		{"PGA Capture Volume", 2 * s.mics()},
		{"PGA Capture Switch", 1},
	} {
		v := elemValue{id: elemID{kind: 2}, value: [128]int{c.value, c.value}}
		copy(v.id.name[:], c.name)
		if err := ioctl(f, iowr('U', 0x13, unsafe.Sizeof(v)), unsafe.Pointer(&v)); err != nil {
			missing = append(missing, c.name)
		}
	}
	if missing != nil {
		log.Info("the sound chip has no such settings", "names", missing)
	}
}
