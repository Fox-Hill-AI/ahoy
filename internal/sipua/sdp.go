package sipua

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// Payload types used by the SIP side. Both are static numbers (RFC 3551).
const (
	PCMU uint8 = 0
	PCMA uint8 = 8
)

// Crypto is one RFC 4568 a=crypto line.
type Crypto struct {
	Tag   int
	Suite string // AES_CM_128_HMAC_SHA1_80 or _32
	Key   []byte // master key + salt, 30 bytes
}

// SDP holds the only parts of a session description a G.711 phone call needs.
type SDP struct {
	SessID, SessVer uint64
	IP              string
	Port            int
	Proto           string  // RTP/AVP or RTP/SAVP
	Codecs          []uint8 // PCMU / PCMA in the sender's order
	DTMF            int     // telephone-event/8000 payload type, -1 = none
	Dir             string  // sendrecv sendonly recvonly inactive
	Crypto          []Crypto
	rejected        []string // other m= sections; an answer must list them with port 0
	audioIndex      int
}

var errNoAudio = errors.New("sdp: no G.711 audio in common")

func (s SDP) Marshal() []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "v=0\r\no=- %d %d IN IP4 %s\r\ns=-\r\nc=IN IP4 %s\r\nt=0 0\r\n", s.SessID, s.SessVer, s.IP, s.IP)
	for i := 0; i <= len(s.rejected); i++ {
		if i == s.audioIndex || (i == len(s.rejected) && s.audioIndex > i) {
			s.audio(&b)
		}
		if i < len(s.rejected) {
			b.WriteString(s.rejected[i] + "\r\n")
		}
	}
	return []byte(b.String())
}

func (s SDP) audio(b *strings.Builder) {
	fmt.Fprintf(b, "m=audio %d %s", s.Port, s.Proto)
	for _, pt := range s.Codecs {
		fmt.Fprintf(b, " %d", pt)
	}
	if s.DTMF >= 0 {
		fmt.Fprintf(b, " %d", s.DTMF)
	}
	b.WriteString("\r\n")
	for _, c := range s.Crypto {
		fmt.Fprintf(b, "a=crypto:%d %s inline:%s\r\n", c.Tag, c.Suite, base64.StdEncoding.EncodeToString(c.Key))
	}
	for _, pt := range s.Codecs {
		name := "PCMU"
		if pt == PCMA {
			name = "PCMA"
		}
		fmt.Fprintf(b, "a=rtpmap:%d %s/8000\r\n", pt, name)
	}
	if s.DTMF >= 0 {
		fmt.Fprintf(b, "a=rtpmap:%d telephone-event/8000\r\na=fmtp:%d 0-15\r\n", s.DTMF, s.DTMF)
	}
	fmt.Fprintf(b, "a=ptime:20\r\na=%s\r\n", s.Dir)
}

// ParseSDP is deliberately forgiving: unknown lines are skipped, never an error.
func ParseSDP(body []byte) (SDP, error) {
	s := SDP{DTMF: -1, Dir: "sendrecv"}
	var sessIP string
	inAudio, section := false, -1
	names := map[int]string{}
	var fmts []int
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimRight(line, "\r ")
		if len(line) < 2 || line[1] != '=' {
			continue
		}
		val := line[2:]
		switch line[0] {
		case 'o':
			if f := strings.Fields(val); len(f) >= 3 {
				s.SessID, _ = strconv.ParseUint(f[1], 10, 64)
				s.SessVer, _ = strconv.ParseUint(f[2], 10, 64)
			}
		case 'm':
			section++
			f := strings.Fields(val)
			inAudio = false
			if len(f) < 4 {
				continue
			}
			port, _ := strconv.Atoi(strings.Split(f[1], "/")[0])
			if f[0] == "audio" && s.Port == 0 && port > 0 && port < 1<<16 && strings.HasPrefix(f[2], "RTP/") {
				inAudio, s.audioIndex = true, section
				s.Port, s.Proto = port, f[2]
				for _, x := range f[3:] {
					if n, err := strconv.Atoi(x); err == nil {
						fmts = append(fmts, n)
					}
				}
			} else {
				s.rejected = append(s.rejected, "m="+f[0]+" 0 "+strings.Join(f[2:], " "))
			}
		case 'c':
			if f := strings.Fields(val); len(f) >= 3 {
				ip := strings.Split(f[2], "/")[0]
				if section < 0 {
					sessIP = ip
				} else if inAudio {
					s.IP = ip
				}
			}
		case 'a':
			if section >= 0 && !inAudio {
				continue
			}
			key, rest, _ := strings.Cut(val, ":")
			switch key {
			case "sendrecv", "sendonly", "recvonly", "inactive":
				s.Dir = key
			case "rtpmap":
				pt, enc, _ := strings.Cut(rest, " ")
				if n, err := strconv.Atoi(pt); err == nil {
					names[n] = strings.ToLower(strings.TrimSpace(enc))
				}
			case "crypto":
				f := strings.Fields(rest)
				if len(f) < 3 || !strings.HasPrefix(f[2], "inline:") {
					continue
				}
				key, _, _ := strings.Cut(strings.TrimPrefix(f[2], "inline:"), "|")
				raw, err := base64.StdEncoding.DecodeString(key)
				if err != nil {
					raw, err = base64.RawStdEncoding.DecodeString(key)
				}
				tag, terr := strconv.Atoi(f[0])
				if err == nil && terr == nil {
					s.Crypto = append(s.Crypto, Crypto{Tag: tag, Suite: f[1], Key: raw})
				}
			}
		}
	}
	if s.IP == "" {
		s.IP = sessIP
	}
	for _, n := range fmts {
		switch name := names[n]; {
		case n == int(PCMU) || n == int(PCMA):
			s.Codecs = append(s.Codecs, uint8(n))
		case name == "telephone-event/8000" && s.DTMF < 0 && n >= 0 && n < 128:
			s.DTMF = n
		}
	}
	if ip := net.ParseIP(s.IP); s.Port == 0 || ip == nil || ip.IsMulticast() || ip.Equal(net.IPv4bcast) || len(s.Codecs) == 0 {
		return s, errNoAudio
	}
	if s.IP == "0.0.0.0" { // RFC 2543 style hold, still sent by old PBXs
		s.Dir = "inactive"
	}
	return s, nil
}

func newCrypto(tag int, suite string) Crypto {
	k := make([]byte, 30)
	rand.Read(k)
	return Crypto{Tag: tag, Suite: suite, Key: k}
}

func supportedSuite(s string) bool {
	return s == "AES_CM_128_HMAC_SHA1_80" || s == "AES_CM_128_HMAC_SHA1_32"
}

// mirror turns the peer's direction into ours.
func mirror(dir string) string {
	switch dir {
	case "sendonly":
		return "recvonly"
	case "recvonly":
		return "sendonly"
	}
	return dir
}
