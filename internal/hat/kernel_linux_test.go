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
		"snd_pcm_hw_params":        {unsafe.Sizeof(hwParams{}), 608},
		"snd_pcm_sw_params":        {unsafe.Sizeof(swParams{}), 136},
		"snd_xferi":                {unsafe.Sizeof(transfer{}), 24},
		"snd_ctl_elem_value":       {unsafe.Sizeof(elemValue{}), 1224},
		"gpiochip_info":            {unsafe.Sizeof(chipInfo{}), 68},
		"gpio_v2_line_request":     {unsafe.Sizeof(lineRequest{}), 592},
		"gpio_v2_line_event":       {unsafe.Sizeof(lineEvent{}), 48},
		"where the volume is":      {unsafe.Offsetof(elemValue{}.value), 72},
		"where the settings start": {unsafe.Offsetof(lineRequest{}.config), 288},
	} {
		if s[0] != s[1] {
			t.Errorf("%s has %d bytes, not %d", name, s[0], s[1])
		}
	}
}
