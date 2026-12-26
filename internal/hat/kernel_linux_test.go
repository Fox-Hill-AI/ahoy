package hat

import (
	"testing"
	"unsafe"
)

// The kernel puts these sizes into the numbers of its calls, so they must be right.
func TestKernelSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("the sizes below are those of 64-bit systems")
	}
	for name, s := range map[string][2]uintptr{
		"snd_pcm_hw_params":          {unsafe.Sizeof(hwParams{}), 608},
		"snd_pcm_sw_params":          {unsafe.Sizeof(swParams{}), 136},
		"snd_xferi":                  {unsafe.Sizeof(transfer{}), 24},
		"snd_ctl_elem_list":          {unsafe.Sizeof(elemList{}), 80},
		"snd_ctl_elem_info":          {unsafe.Sizeof(elemInfo{}), 272},
		"where a control's range is": {unsafe.Offsetof(elemInfo{}.value), 80},
		"snd_ctl_elem_value":         {unsafe.Sizeof(elemValue{}), 1224},
		"gpiochip_info":              {unsafe.Sizeof(chipInfo{}), 68},
		"gpio_v2_line_request":       {unsafe.Sizeof(lineRequest{}), 592},
		"gpio_v2_line_event":         {unsafe.Sizeof(lineEvent{}), 48},
		"where the volume is":        {unsafe.Offsetof(elemValue{}.value), 72},
		"where the settings start":   {unsafe.Offsetof(lineRequest{}.config), 288},
	} {
		if s[0] != s[1] {
			t.Errorf("%s has %d bytes, not %d", name, s[0], s[1])
		}
	}
}

func TestScale(t *testing.T) {
	for _, x := range []struct {
		w      []uint32
		steps  int
		lo, hi float64
	}{
		{[]uint32{1, 8, ^uint32(6525 - 1), 75}, 87, -65.25, 0},
		{[]uint32{1, 8, ^uint32(3700 - 1), 100 | 0x10000}, 37, -37, 0}, // the lowest is silence
		{[]uint32{4, 8, ^uint32(1200 - 1), 2300}, 35, -12, 23},
		{[]uint32{5, 8, ^uint32(2300 - 1), 800}, 32, -23, 8},
	} {
		if ok, lo, hi := scale(x.w, x.steps); !ok || lo != x.lo || hi != x.hi {
			t.Errorf("%v: %v from %g to %g", x.w, ok, lo, hi)
		}
	}
	if ok, _, _ := scale([]uint32{3, 32, 0, 0}, 9); ok {
		t.Error("a kind that we don't know")
	}
}
