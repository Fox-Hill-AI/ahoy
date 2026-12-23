package ata

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// media is the part of an SDP body that matters here: where to send sound, and as what.
type media struct {
	addr   netip.AddrPort
	event  uint8 // payload type of telephone-event, 0 if the adapter offers none
	active bool  // false while the adapter has put us on hold
}

var errNoUlaw = errors.New("the adapter does not offer G.711 u-law")

// parseSDP reads the first audio section of an SDP body.
func parseSDP(b []byte) (media, error) {
	m := media{active: true}
	var ip netip.Addr
	port, audio, done, ulaw := 0, false, false, false
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if len(l) < 2 || l[1] != '=' {
			continue
		}
		v := l[2:]
		switch l[0] {
		case 'm':
			if audio {
				done = true
			}
			f := strings.Fields(v)
			if done || len(f) < 4 || f[0] != "audio" {
				continue
			}
			audio = true
			p, err := strconv.Atoi(strings.SplitN(f[1], "/", 2)[0])
			if err != nil || p < 0 || p > 65535 {
				return m, fmt.Errorf("bad port in %q", l)
			}
			port = p
			for _, pt := range f[3:] {
				ulaw = ulaw || pt == "0"
			}
		case 'c':
			f := strings.Fields(v)
			if done || len(f) < 3 {
				continue
			}
			a, err := netip.ParseAddr(strings.SplitN(f[2], "/", 2)[0])
			if err != nil {
				return m, fmt.Errorf("bad address in %q", l)
			}
			ip = a
		case 'a':
			if done {
				continue
			}
			switch {
			case v == "inactive" || v == "sendonly" && audio || v == "recvonly" && audio:
				m.active = v == "recvonly"
			case strings.HasPrefix(v, "rtpmap:") && strings.Contains(strings.ToLower(v), " telephone-event/8000"):
				if n, err := strconv.ParseUint(strings.Fields(v[7:])[0], 10, 7); err == nil {
					m.event = uint8(n)
				}
			}
		}
	}
	if !audio || port == 0 || !ip.IsValid() {
		return m, errors.New("no audio section")
	}
	if !ulaw {
		return m, errNoUlaw
	}
	if ip.IsUnspecified() {
		m.active = false
	}
	m.addr = netip.AddrPortFrom(ip, uint16(port))
	return m, nil
}

// makeSDP describes our side: u-law and dialed digits, 20 ms packets.
func makeSDP(a netip.AddrPort, event uint8, version int) []byte {
	fam := "IP4"
	if a.Addr().Is6() {
		fam = "IP6"
	}
	s := fmt.Sprintf("v=0\r\no=ahoy %d %d IN %s %s\r\ns=Ahoy\r\nc=IN %s %s\r\nt=0 0\r\n", 1, version, fam, a.Addr(), fam, a.Addr())
	if event == 0 {
		return []byte(s + fmt.Sprintf("m=audio %d RTP/AVP 0\r\na=rtpmap:0 PCMU/8000\r\na=ptime:20\r\na=sendrecv\r\n", a.Port()))
	}
	return []byte(s + fmt.Sprintf("m=audio %d RTP/AVP 0 %d\r\na=rtpmap:0 PCMU/8000\r\na=rtpmap:%d telephone-event/8000\r\na=fmtp:%d 0-16\r\na=ptime:20\r\na=sendrecv\r\n", a.Port(), event, event, event))
}
