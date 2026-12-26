package hat

import (
	"bytes"
	"log/slog"
	"os"
	"syscall"
	"unsafe"
)

// From sound/asound.h, too.
type (
	elemList struct {
		offset, space, used, count uint32
		ids                        unsafe.Pointer
		_                          [50]byte
	}
	elemInfo struct {
		id                         elemID
		kind, access, count, owner uint32
		value                      [32]uint32 // for a number: min, max, step, each a "long"
		_                          [64]byte
	}
	elemWords struct {
		num, length uint32
		words       [64]uint32
	}
)

const (
	kindBool, kindInt = 1, 2
	canWrite          = 1 << 1
	hasWords          = 1 << 4 // about decibels
	isOff             = 1 << 8
)

// mix sets the volume and everything else that is needed for a voice.
func (p place) mix(s settings, log *slog.Logger) {
	for i, c := range []Card{p.speaker, p.mic} {
		if i == 1 && c.Number == p.speaker.Number {
			return
		}
		path := "/dev/snd/controlC" + c.Number
		f, err := os.OpenFile(path, os.O_RDWR|syscall.O_CLOEXEC, 0)
		if err != nil {
			log.Warn("can't set the volume", "error", err)
			continue
		}
		if c.Board {
			setBoard(f, s, log)
		} else if err := setAny(f, s, log); err != nil {
			log.Warn("can't set the volume", "error", err)
		}
		_ = f.Close()
	}
}

func setAny(f *os.File, s settings, log *slog.Logger) error {
	ids, all, err := controls(f)
	if err != nil {
		return err
	}
	for i, v := range tune(all, s) {
		e := elemValue{id: ids[i]}
		for j := range e.value {
			e.value[j] = v
		}
		err := ioctl(f, iowr('U', 0x13, unsafe.Sizeof(e)), unsafe.Pointer(&e))
		log.Debug("a setting of the sound card", "name", all[i].name, "is", v, "error", err)
	}
	return nil
}

// controls asks a sound card what can be set on it.
func controls(f *os.File) (ids []elemID, all []control, err error) {
	var l elemList
	if err := ioctl(f, iowr('U', 0x10, unsafe.Sizeof(l)), unsafe.Pointer(&l)); err != nil || l.count == 0 {
		return nil, nil, err
	}
	raw := make([]elemID, l.count)
	l = elemList{space: l.count, ids: unsafe.Pointer(&raw[0])}
	if err := ioctl(f, iowr('U', 0x10, unsafe.Sizeof(l)), unsafe.Pointer(&l)); err != nil {
		return nil, nil, err
	}
	for _, id := range raw[:l.used] {
		i := elemInfo{id: id}
		if id.kind != 2 || ioctl(f, iowr('U', 0x11, unsafe.Sizeof(i)), unsafe.Pointer(&i)) != nil ||
			i.kind != kindBool && i.kind != kindInt || i.access&canWrite == 0 || i.access&isOff != 0 {
			continue
		}
		name, _, _ := bytes.Cut(id.name[:], []byte{0})
		c := control{name: string(name), index: id.index, yes: i.kind == kindBool}
		n := (*[2]int)(unsafe.Pointer(&i.value))
		c.min, c.max = n[0], n[1]
		if !c.yes && i.access&hasWords != 0 {
			c.db, c.lo, c.hi = decibels(f, i.id.num, c.max-c.min)
		}
		ids, all = append(ids, i.id), append(all, c)
	}
	return ids, all, nil
}

// decibels reads what the lowest and the highest number of a control mean.
func decibels(f *os.File, num uint32, steps int) (ok bool, lo, hi float64) {
	t := elemWords{num: num, length: uint32(unsafe.Sizeof(elemWords{}.words))}
	if ioctl(f, iowr('U', 0x1a, 8), unsafe.Pointer(&t)) != nil {
		return false, 0, 0
	}
	return scale(t.words[:], steps)
}

// scale understands the simple kinds of these words. They count in hundredths of a decibel.
func scale(w []uint32, steps int) (ok bool, lo, hi float64) {
	const oneStep, lowHigh, lowHighMute = 1, 4, 5
	a, b := float64(int32(w[2])), w[3]
	switch w[0] {
	case oneStep:
		return true, a / 100, (a + float64(b&0xffff)*float64(steps)) / 100
	case lowHigh, lowHighMute:
		return true, a / 100, float64(int32(b)) / 100
	}
	return false, 0, 0
}

// setBoard is for the board we know. The names are those of the TLV320AIC3104, the sound
// chip of version 2.0. Its numbers are steps of half a dB.
func setBoard(f *os.File, s settings, log *slog.Logger) {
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
