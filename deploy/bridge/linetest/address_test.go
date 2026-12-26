package main

import (
	"net/netip"
	"strings"
	"testing"
)

func TestChoose(t *testing.T) {
	a, b := choice{"Wi-Fi", netip.MustParsePrefix("192.168.1.20/24")}, choice{"vEthernet (WSL)", netip.MustParsePrefix("172.20.0.1/20")}
	for in, want := range map[string]choice{"": a, "\n": a, "2\r\n": b, "9\nx\n 2 \n": b, "1\n": a} {
		var out strings.Builder
		if got, err := choose([]choice{a, b}, lines(strings.NewReader(in)), &out); err != nil || got != want.net || !strings.Contains(out.String(), "vEthernet (WSL)") {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}
	if got, err := choose([]choice{b}, nil, nil); err != nil || got != b.net {
		t.Error(got, err)
	}
	if _, err := choose(nil, nil, nil); err == nil {
		t.Error("no address, no error")
	}
}
