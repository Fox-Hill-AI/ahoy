package hat

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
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

	ahead = 4 // blocks that wait in the sound card: 64 ms, in which this program may be late
	fit   = 12
)

// What a sound card may work with, the best first. The chip on the board can do 8000 by itself, and then there is
// nothing to convert.
var (
	speeds = []int{8000, 16000, 48000, 32000, 24000, 96000}
	widths = []int{2, 1, 4, 6, 8}
)

// stream is one direction of a sound card.
type stream struct {
	f        *os.File
	write    bool
	speed    int
	channels int
	form     form
	buf      []byte
	wave     []float64 // the same as buf, one channel
	size     int       // how many frames the sound card holds
	*resample
}

func openStream(path string, write bool) (*stream, error) {
	// Without O_NONBLOCK a card that somebody else uses would keep us waiting.
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if errors.Is(err, syscall.EBUSY) {
		return nil, fmt.Errorf("another program is using the sound card (%w)", err)
	}
	if err != nil {
		return nil, err
	}
	if err := syscall.SetNonblock(int(f.Fd()), false); err != nil { // from now on it keeps our pace
		_ = f.Close()
		return nil, err
	}
	return &stream{f: f, write: write}, nil
}

// wish asks for a way to work. A speed or a number of channels that is 0 is left open.
func wish(speed, channels int, how []form, exact bool) hwParams {
	var h hwParams
	for i := range h.masks {
		for j := range h.masks[i] {
			h.masks[i][j] = ^uint32(0)
		}
	}
	for i := range h.intervals {
		h.intervals[i].max = ^uint32(0)
	}
	h.masks[maskAccess] = [8]uint32{1 << interleaved}
	h.masks[maskSub] = [8]uint32{1}
	h.masks[maskFormat] = [8]uint32{}
	for _, f := range how {
		h.masks[maskFormat][f.number/32] |= 1 << (f.number % 32)
	}
	const whole = 1 << 2 // only whole numbers
	if channels > 0 {
		h.intervals[rangeChannels] = interval{uint32(channels), uint32(channels), whole}
	}
	if speed > 0 {
		h.intervals[rangeRate] = interval{uint32(speed), uint32(speed), whole}
		period := uint32(block * speed / media.Rate)
		if exact {
			h.intervals[rangePeriod] = interval{period, period, whole}
			h.intervals[rangePeriods] = interval{ahead + 2, fit, whole}
		} else { // some cards have a beat of their own
			h.intervals[rangePeriod] = interval{period / 4, 2 * period, whole}
			h.intervals[rangeBuffer] = interval{(ahead + 2) * period, 4 * fit * period, whole}
		}
	}
	h.wanted = ^uint32(0)
	return h
}

// can asks the sound card without changing anything.
func (s *stream) can(h hwParams) bool {
	return ioctl(s.f, iowr('A', 0x10, unsafe.Sizeof(h)), unsafe.Pointer(&h)) == nil
}

// speeds are those of ours that it knows.
func (s *stream) speeds() (all []int) {
	for _, v := range speeds {
		if s.can(wish(v, 0, forms, false)) {
			all = append(all, v)
		}
	}
	return all
}

// setUp decides how it works.
func (s *stream) setUp(as how) error {
	speed := as.speed
	s.speed, s.resample = speed, newResample(speed/media.Rate)
	exact := s.can(wish(speed, 0, forms, true))
	s.form, s.channels = form{}, as.channels
	for _, f := range forms {
		if s.form.bytes == 0 && s.can(wish(speed, 0, []form{f}, exact)) {
			s.form = f
		}
	}
	for _, c := range widths {
		if s.channels == 0 && s.can(wish(speed, c, []form{s.form}, exact)) {
			s.channels = c
		}
	}
	if s.form.bytes == 0 || s.channels == 0 {
		return errors.New("it wants a kind of sound that we don't know")
	}
	h := wish(speed, s.channels, []form{s.form}, exact)
	if err := ioctl(s.f, iowr('A', 0x11, unsafe.Sizeof(h)), unsafe.Pointer(&h)); err != nil {
		return err
	}
	n := block * speed / media.Rate
	s.wave, s.buf = make([]float64, n), make([]byte, n*s.channels*s.form.bytes)
	s.size = int(h.intervals[rangeBuffer].min)
	w := swParams{step: 1, avail: uintptr(n), align: 1, start: 1 << 30, stop: uintptr(s.size)}
	return ioctl(s.f, iowr('A', 0x13, unsafe.Sizeof(w)), unsafe.Pointer(&w))
}

func (s *stream) String() string {
	return fmt.Sprintf("%d Hz, %d channels of %d bits", s.speed, s.channels, s.form.bits)
}

// move writes or reads the whole buffer.
func (s *stream) move() error {
	nr := ior('A', 0x51, unsafe.Sizeof(transfer{}))
	if s.write {
		nr = iow('A', 0x50, unsafe.Sizeof(transfer{}))
	}
	frame := s.channels * s.form.bytes
	for b := s.buf; len(b) > 0; {
		t := transfer{buffer: unsafe.Pointer(&b[0]), frames: uintptr(len(b) / frame)}
		if err := ioctl(s.f, nr, unsafe.Pointer(&t)); err != nil {
			return err
		}
		if t.done <= 0 {
			return errors.New("the sound card does nothing")
		}
		b = b[frame*t.done:]
	}
	return nil
}

func (s *stream) do(nr uintptr) error { return ioctl(s.f, io('A', nr), nil) }

// late says how many frames wait in the sound card.
func (s *stream) late() (n int, err error) {
	err = ioctl(s.f, ior('A', 0x21, unsafe.Sizeof(n)), unsafe.Pointer(&n))
	return n, err
}

const (
	prepare = 0x40
	begin   = 0x42
	drop    = 0x43
)

// pcm is a sound card in use, or two: one plays, and the other one listens.
type pcm struct {
	out, in *stream
	linked  bool
	two     bool             // each has a clock of its own, and no two clocks are alike
	waiting [][block]float64 // was written and not played yet
	log     *slog.Logger
	broke   int // times in a row
	last    time.Time
}

// openCard opens the sound card that belongs to c.
func openCard(c Config, s settings) (card, error) {
	at, err := find(c)
	if err != nil {
		return nil, err
	}
	return openPCM(at.speaker.path("p"), at.mic.path("c"), func() { at.mix(s, c.Log) }, c.Log)
}

// openPCM opens both directions. Before that it calls free: nobody else has the sound card now, so we may set its volume.
func openPCM(play, listen string, free func(), log *slog.Logger) (*pcm, error) {
	out, err := speedsOf(play, true)
	if err != nil {
		return nil, err
	}
	in, err := speedsOf(listen, false)
	if err != nil {
		return nil, err
	}
	free()
	var pairs [][2]how
	for _, v := range out { // the same speed for both, if there is one. Some cards can't do anything else
		if slices.Contains(in, v) {
			pairs = append(pairs, [2]how{{speed: v}, {speed: v}})
		}
	}
	for _, v := range out {
		for _, w := range in {
			if v != w {
				pairs = append(pairs, [2]how{{speed: v}, {speed: w}})
			}
		}
	}
	var why error
	for i, p := range pairs {
		c, err := openAt(play, listen, p, log)
		if err == nil {
			log.Debug("the sound is on", "plays", c.out, "listens", c.in)
			return c, nil
		}
		if i < 3 {
			why = errors.Join(why, err)
		}
	}
	return nil, why
}

func speedsOf(path string, write bool) ([]int, error) {
	s, err := openStream(path, write)
	if err != nil {
		return nil, err
	}
	defer s.f.Close()
	all := s.speeds()
	if all == nil {
		return nil, fmt.Errorf("the sound card of %s can't take 48000 numbers a second, or another multiple of 8000. Try another one", path)
	}
	return all, nil
}

// how one direction works. Without a number of channels, the sound card chooses.
type how struct{ speed, channels int }

func openAt(play, listen string, at [2]how, log *slog.Logger) (*pcm, error) {
	out, err := openStream(play, true)
	if err != nil {
		return nil, err
	}
	in, err := openStream(listen, false)
	if err != nil {
		_ = out.f.Close()
		return nil, err
	}
	c := &pcm{out: out, in: in, two: cardOf(play) != cardOf(listen), log: log}
	if err := c.start(at); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

func (c *pcm) start(at [2]how) error {
	if err := c.out.setUp(at[0]); err != nil {
		return fmt.Errorf("%s at %d Hz: %w", c.out.f.Name(), at[0].speed, err)
	}
	if err := c.in.setUp(at[1]); err != nil {
		return fmt.Errorf("%s at %d Hz: %w", c.in.f.Name(), at[1].speed, err)
	}
	// The board's sound chip makes the clock for both directions, and only runs once the
	// speaker is prepared. Without a clock the Raspberry Pi can't empty what is left from
	// last time on the microphones' side, and newer kernels then refuse. A linked pair is
	// prepared in the order that the kernel likes, so this has to come first.
	if err := errors.Join(c.out.do(prepare), c.in.do(prepare)); err != nil {
		return fmt.Errorf("%s at %d Hz can't start: %w", c.out.f.Name(), at[0].speed, err)
	}
	if !c.two { // linked, both directions start at the same moment
		_, _, e := syscall.Syscall(syscall.SYS_IOCTL, c.out.f.Fd(), iow('A', 0x60, 4), c.in.f.Fd())
		c.linked = e == 0
	}
	return c.begin()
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
	if err := c.out.do(begin); err != nil {
		return err
	}
	if !c.linked {
		return c.in.do(begin)
	}
	return nil
}

var errSlow = errors.New("the speaker has fallen behind the microphone")

func (c *pcm) Swap(play *[block]float64) (heard, played [block]float64, err error) {
	side := "microphone"
	err = c.in.move()
	if err == nil {
		side = "speaker"
		c.out.up(play, c.out.wave)
		c.out.form.spread(c.out.wave, c.out.buf, c.out.channels)
		err = c.out.move()
	}
	if err == nil && c.two {
		// Two sound cards never run equally fast. After a quarter of an hour or so one is ahead by a few
		// blocks. Then both begin again, before anybody hears the delay.
		if n, e := c.out.late(); e == nil && n > (ahead+3)*len(c.out.wave) {
			err = errSlow
		}
	}
	if err != nil {
		// This program was late, or something else shook the sound card. It starts again.
		if c.broke++; c.broke > 5 || errors.Is(err, syscall.ENODEV) {
			return heard, played, err
		}
		c.log.Debug(errHole.Error(), "at", side, "why", err, "since", time.Since(c.last).Round(time.Millisecond))
		c.last = time.Now()
		_ = c.out.do(drop)
		_ = c.in.do(drop)
		if err := c.begin(); err != nil {
			return heard, played, err
		}
		return heard, played, errHole
	}
	c.broke, c.last = 0, time.Now()
	c.in.form.gather(c.in.buf, c.in.channels, c.in.wave)
	c.in.down(c.in.wave, &heard)
	played = c.waiting[0]
	copy(c.waiting, c.waiting[1:])
	c.waiting[len(c.waiting)-1] = *play
	return heard, played, nil
}

func (c *pcm) Close() (err error) {
	for _, s := range []*stream{c.out, c.in} {
		if s != nil {
			_ = s.do(drop)
			err = errors.Join(err, s.f.Close())
		}
	}
	return err
}
