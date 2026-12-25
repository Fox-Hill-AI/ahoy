package hat

import "testing"

func TestIsKeypad(t *testing.T) {
	has := func(codes ...uint16) []byte {
		b := make([]byte, (keyMax+1)/8)
		for _, c := range codes {
			b[c/8] |= 1 << (c % 8)
		}
		return b
	}
	pad := []uint16{69, 98, 55, 74, 71, 72, 73, 78, 75, 76, 77, 79, 80, 81, 96, 82, 83, 14}
	phone := []uint16{0x200, 0x201, 0x202, 0x203, 0x204, 0x205, 0x206, 0x207, 0x208, 0x209, 0x20a, 0x20b}
	for _, x := range []struct {
		name string
		bus  uint16
		keys []uint16
		is   bool
	}{
		{"a number pad with a USB plug", 3, pad, true},
		{"the keys of a telephone", 0x19, phone, true},
		{"the remote control of a television, which is always there", 0x1e, append([]uint16{28, 103, 105, 106, 108}, phone...), false},
		{"a mouse", 3, []uint16{0x110, 0x111, 0x112}, false},
		{"the keys of a headset", 3, []uint16{113, 114, 115, 164}, false},
	} {
		if got := isKeypad(x.bus, has(x.keys...)); got != x.is {
			t.Errorf("%s: %v", x.name, got)
		}
	}
}
