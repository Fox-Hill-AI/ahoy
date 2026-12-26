package main

import "testing"

func TestMulaw(t *testing.T) {
	for i := range 256 {
		u := byte(i)
		if got := mulaw(linear(u)); got != u && u != 0x7f {
			t.Errorf("%#x became %#x", u, got)
		}
	}
	if linear(0x00) != -32124 || linear(0x80) != 32124 || linear(0xff) != 0 {
		t.Error("wrong scale")
	}
}
