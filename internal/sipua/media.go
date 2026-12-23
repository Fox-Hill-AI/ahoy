package sipua

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/srtp/v3"
)

const frame = 160 // samples = bytes in 20 ms of G.711

// Media is the RTP leg of one SIP call: one UDP port pair, symmetric RTP, RFC 4733
// digits, optional SDES-SRTP. Packets go in and out as *rtp.Packet with the G.711
// payload untouched, so a bridge never decodes audio.
type Media struct {
	conn, rtcp *net.UDPConn
	advertise  string // IP we put in SDP

	onRTP  atomic.Pointer[func(*rtp.Packet)]
	onDTMF atomic.Pointer[func(byte)]

	mu       sync.Mutex
	sess     uint64
	ver      uint64
	wantSRTP bool
	localKey Crypto
	dir      string // our current direction
	remote   *net.UDPAddr
	sdpAddr  string
	latched  bool   // remote was confirmed by a received packet
	named    net.IP // the address the other side told us
	pt       uint8
	dtmf     int
	in, out  *srtp.Context
	inKey    string

	// outgoing stream
	ssrc      uint32
	seq       uint16
	ts        uint32
	lastSend  time.Time
	fwdSSRC   uint32
	fwdOn     bool
	seqOff    uint16
	tsOff     uint32
	inDigit   bool
	lastEvent uint32
	hadEvent  bool

	closed chan struct{}
	once   sync.Once

	RxPackets, TxPackets, RxDropped atomic.Uint64
}

// NewMedia opens an even/odd UDP port pair on bindIP inside [lo,hi] (0,0 = any).
func NewMedia(bindIP, advertise string, lo, hi int, useSRTP bool) (*Media, error) {
	ip := net.ParseIP(bindIP)
	var c1, c2 *net.UDPConn
	var err error
	for try := 0; try < 200; try++ {
		port := 0
		if lo > 0 {
			var r [2]byte
			rand.Read(r[:])
			port = (lo + int(binary.BigEndian.Uint16(r[:]))%(hi-lo+1)) &^ 1
			if port < lo {
				port += 2
			}
		}
		if c1, err = net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: port}); err != nil {
			continue
		}
		p := c1.LocalAddr().(*net.UDPAddr).Port
		if p%2 == 0 {
			if c2, err = net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: p + 1}); err == nil {
				break
			}
		}
		c1.Close()
		c1 = nil
	}
	if c1 == nil {
		return nil, fmt.Errorf("sip media: no free port pair: %w", err)
	}
	var r [16]byte
	rand.Read(r[:])
	m := &Media{conn: c1, rtcp: c2, advertise: advertise, wantSRTP: useSRTP, dir: "sendrecv", dtmf: -1,
		sess: uint64(time.Now().Unix()) + 2208988800, ver: 1,
		ssrc: binary.BigEndian.Uint32(r[0:]), seq: binary.BigEndian.Uint16(r[4:]) & 0x7fff, ts: binary.BigEndian.Uint32(r[8:]),
		closed: make(chan struct{})}
	if useSRTP {
		m.localKey = newCrypto(1, "AES_CM_128_HMAC_SHA1_80")
	}
	go m.readLoop()
	go m.keepalive()
	go func() { // RTCP is received and ignored; the open port avoids ICMP errors to the peer
		b := make([]byte, 1500)
		for {
			if _, _, err := c2.ReadFromUDP(b); err != nil {
				return
			}
		}
	}()
	return m, nil
}

func (m *Media) Port() int { return m.conn.LocalAddr().(*net.UDPAddr).Port }

func (m *Media) Close() {
	m.once.Do(func() { close(m.closed); m.conn.Close(); m.rtcp.Close() })
}

// OnRTP gets every received audio packet (PayloadType PCMU or PCMA). Runs on the
// read goroutine: do not block. The packet may be kept.
func (m *Media) OnRTP(f func(*rtp.Packet)) { m.onRTP.Store(&f) }

// OnDTMF gets each received digit once, when it starts.
func (m *Media) OnDTMF(f func(byte)) { m.onDTMF.Store(&f) }

// Codec is the negotiated payload type.
func (m *Media) Codec() uint8 { m.mu.Lock(); defer m.mu.Unlock(); return m.pt }

func (m *Media) base(dir string) SDP {
	s := SDP{SessID: m.sess, SessVer: m.ver, IP: m.advertise, Port: m.Port(), Proto: "RTP/AVP", Dir: dir}
	if m.wantSRTP {
		s.Proto = "RTP/SAVP"
		s.Crypto = []Crypto{m.localKey}
	}
	return s
}

// Offer builds our SDP offer. bump says the content changed since the last one.
func (m *Media) Offer(dir string, bump bool) SDP {
	m.mu.Lock()
	defer m.mu.Unlock()
	if bump {
		m.ver++
	}
	m.dir = dir
	s := m.base(dir)
	s.Codecs, s.DTMF = []uint8{PCMU, PCMA}, 101
	return s
}

// Current rebuilds the last description unchanged (session-timer refresh).
func (m *Media) Current() SDP { return m.Offer(m.Dir(), false) }

func (m *Media) Dir() string { m.mu.Lock(); defer m.mu.Unlock(); return m.dir }

// ApplyAnswer takes the peer's answer (or early-media answer) to our offer.
func (m *Media) ApplyAnswer(r SDP) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.applyRemote(r)
}

// Answer takes the peer's offer and returns our answer.
func (m *Media) Answer(r SDP, localDir string) (SDP, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.wantSRTP != strings.HasPrefix(r.Proto, "RTP/SAVP") {
		m.wantSRTP = strings.HasPrefix(r.Proto, "RTP/SAVP") // follow what is offered
	}
	if m.wantSRTP {
		ok := false
		for _, c := range r.Crypto {
			if supportedSuite(c.Suite) && len(c.Key) == 30 {
				if m.localKey.Suite != c.Suite {
					m.localKey, m.out = newCrypto(c.Tag, c.Suite), nil
				}
				m.localKey.Tag, ok = c.Tag, true
				break
			}
		}
		if !ok {
			return SDP{}, errors.New("sip media: no supported a=crypto")
		}
	}
	if err := m.applyRemote(r); err != nil {
		return SDP{}, err
	}
	// both sides' wishes combined: we send only if we want to and they receive
	theirs := mirror(r.Dir)
	send := canSend(theirs) && canSend(localDir)
	recv := canRecv(theirs) && canRecv(localDir)
	m.dir = dirOf(send, recv)
	m.ver++
	s := m.base(m.dir)
	s.Codecs, s.DTMF, s.rejected, s.audioIndex = []uint8{m.pt}, m.dtmf, r.rejected, r.audioIndex
	return s, nil
}

func (m *Media) applyRemote(r SDP) error {
	if m.wantSRTP {
		for _, c := range r.Crypto {
			if c.Suite != m.localKey.Suite || len(c.Key) != 30 {
				continue
			}
			prof := srtp.ProtectionProfileAes128CmHmacSha1_80
			if strings.HasSuffix(c.Suite, "_32") {
				prof = srtp.ProtectionProfileAes128CmHmacSha1_32
			}
			var err error
			if m.in == nil || m.inKey != string(c.Key) {
				if m.in, err = srtp.CreateContext(c.Key[:16], c.Key[16:], prof, srtp.SRTPReplayProtection(64)); err != nil {
					return err
				}
				m.inKey = string(c.Key)
			}
			if m.out == nil {
				if m.out, err = srtp.CreateContext(m.localKey.Key[:16], m.localKey.Key[16:], prof); err != nil {
					return err
				}
			}
			break
		}
		if m.in == nil || m.out == nil {
			return errors.New("sip media: peer did not accept SRTP")
		}
	}
	addr := &net.UDPAddr{IP: net.ParseIP(r.IP), Port: r.Port}
	// the same address again must not undo what we learned from real packets
	if m.sdpAddr != addr.String() {
		m.remote, m.named, m.latched, m.sdpAddr = addr, addr.IP, false, addr.String()
	}
	m.pt, m.dtmf = r.Codecs[0], r.DTMF
	if slices.Contains(r.Codecs, PCMU) { // what browsers speak, so nothing has to be converted
		m.pt = PCMU
	}
	return nil
}

func canSend(d string) bool { return d == "sendrecv" || d == "sendonly" }
func canRecv(d string) bool { return d == "sendrecv" || d == "recvonly" }
func dirOf(send, recv bool) string {
	switch {
	case send && recv:
		return "sendrecv"
	case send:
		return "sendonly"
	case recv:
		return "recvonly"
	}
	return "inactive"
}

func (m *Media) readLoop() {
	buf := make([]byte, 2048)
	for {
		n, from, err := m.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		m.receive(buf[:n], from)
	}
}

func (m *Media) receive(b []byte, from *net.UDPAddr) {
	if len(b) < 12 || b[0]>>6 != 2 {
		return // STUN, keepalive junk
	}
	m.mu.Lock()
	if m.remote == nil {
		m.mu.Unlock()
		return
	}
	// Symmetric RTP: the first valid packet decides where we send. After that only
	// that source is accepted, so nobody can inject audio or steal the stream. If a
	// stranger was first, the address the other side told us still wins.
	real := from.IP.Equal(m.named) && !m.remote.IP.Equal(m.named)
	if m.latched && !real && !(from.IP.Equal(m.remote.IP) && from.Port == m.remote.Port) {
		m.mu.Unlock()
		m.RxDropped.Add(1)
		return
	}
	if m.in != nil {
		dec, err := m.in.DecryptRTP(nil, b, nil)
		if err != nil {
			m.mu.Unlock()
			m.RxDropped.Add(1)
			return
		}
		b = dec
	} else {
		b = append([]byte(nil), b...)
	}
	p := &rtp.Packet{}
	if p.Unmarshal(b) != nil || (p.PayloadType != m.pt && int(p.PayloadType) != m.dtmf) {
		m.mu.Unlock()
		m.RxDropped.Add(1) // comfort noise (13) and unknown types end here
		return
	}
	if !m.latched || real {
		m.remote, m.latched = from, true
	}
	isDTMF := int(p.PayloadType) == m.dtmf
	recv := canRecv(m.dir)
	var digit byte
	if isDTMF && len(p.Payload) >= 4 && (!m.hadEvent || p.Timestamp != m.lastEvent) {
		m.hadEvent, m.lastEvent = true, p.Timestamp // one digit = one timestamp (RFC 4733)
		if e := p.Payload[0]; e < 16 {
			digit = "0123456789*#ABCD"[e]
		}
	}
	m.mu.Unlock()
	m.RxPackets.Add(1)
	if digit != 0 {
		if f := m.onDTMF.Load(); f != nil {
			(*f)(digit)
		}
	}
	if !isDTMF && recv {
		if f := m.onRTP.Load(); f != nil {
			(*f)(p)
		}
	}
}

// sendLocked writes one packet of our outgoing stream.
func (m *Media) sendLocked(pt uint8, marker bool, ts uint32, payload []byte) error {
	if m.remote == nil {
		return nil
	}
	m.seq++
	p := rtp.Packet{Header: rtp.Header{Version: 2, PayloadType: pt, Marker: marker, SequenceNumber: m.seq,
		Timestamp: ts, SSRC: m.ssrc}, Payload: payload}
	b, err := p.Marshal()
	if err == nil && m.out != nil {
		b, err = m.out.EncryptRTP(nil, b, nil)
	}
	if err != nil {
		return err
	}
	m.lastSend = time.Now()
	m.TxPackets.Add(1)
	_, err = m.conn.WriteToUDP(b, m.remote)
	return err
}

// advance moves our RTP clock over a silent gap so timestamps follow real time.
func (m *Media) advance() (gap bool) {
	if d := time.Since(m.lastSend); m.lastSend.IsZero() || d > 200*time.Millisecond {
		if !m.lastSend.IsZero() {
			m.ts += uint32(d/(20*time.Millisecond)) * frame
		}
		return true
	}
	m.ts += frame
	return false
}

// WritePayload sends one 20 ms frame (160 bytes of the negotiated G.711 flavour).
// Use it for tones; use Forward for audio that already is RTP.
func (m *Media) WritePayload(b []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !canSend(m.dir) || m.inDigit {
		return nil
	}
	m.fwdOn = false
	mark := m.advance()
	return m.sendLocked(m.pt, mark, m.ts, b)
}

// Forward re-sends a packet from another RTP leg (for example pion's
// TrackRemote.ReadRTP). The payload is not touched; sequence numbers and
// timestamps are shifted, so loss and jitter stay visible to the far end.
func (m *Media) Forward(p *rtp.Packet) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !canSend(m.dir) || m.remote == nil || len(p.Payload) == 0 {
		m.fwdOn = false
		return nil
	}
	mark := p.Marker
	if !m.fwdOn || p.SSRC != m.fwdSSRC {
		mark = m.advance() || true
		m.fwdOn, m.fwdSSRC = true, p.SSRC
		m.seqOff, m.tsOff = m.seq+1-p.SequenceNumber, m.ts-p.Timestamp
	}
	if m.inDigit { // the digit replaces the audio; keep numbering gap-free
		m.seqOff--
		return nil
	}
	seq, ts := p.SequenceNumber+m.seqOff, p.Timestamp+m.tsOff
	if int16(seq-m.seq) > 0 {
		m.ts = ts
	}
	keep := m.seq
	m.seq = seq - 1
	err := m.sendLocked(m.pt, mark, ts, p.Payload)
	if int16(keep-m.seq) > 0 { // late packet: do not move our counter back
		m.seq = keep
	}
	return err
}

// SendDTMF sends RFC 4733 digits. ErrNoDTMF means the peer did not offer them.
var ErrNoDTMF = errors.New("sip media: peer has no telephone-event")

func (m *Media) SendDTMF(digits string) error {
	for _, d := range strings.ToUpper(digits) {
		ev := strings.IndexRune("0123456789*#ABCD", d)
		if ev < 0 {
			continue
		}
		m.mu.Lock()
		if m.dtmf < 0 {
			m.mu.Unlock()
			return ErrNoDTMF
		}
		m.advance()
		start := m.ts
		m.inDigit = true
		m.mu.Unlock()
		tick := time.NewTicker(20 * time.Millisecond)
		const steps = 8 // 160 ms
		for i := 1; i <= steps+2; i++ {
			dur, end := min(i, steps)*frame, byte(0)
			if i >= steps {
				end = 0x80 // the end packet goes out three times
			}
			pl := []byte{byte(ev), end | 10, byte(dur >> 8), byte(dur)}
			m.mu.Lock()
			before := m.seq
			m.sendLocked(uint8(m.dtmf), i == 1, start, pl)
			m.seqOff += m.seq - before
			m.mu.Unlock()
			select {
			case <-tick.C:
			case <-m.closed:
				tick.Stop()
				return net.ErrClosed
			}
		}
		tick.Stop()
		m.mu.Lock()
		m.ts = start + steps*frame
		m.inDigit = false
		m.mu.Unlock()
		select {
		case <-time.After(80 * time.Millisecond):
		case <-m.closed:
			return net.ErrClosed
		}
	}
	return nil
}

// keepalive opens the NAT hole as soon as we know the peer and keeps "RTP timeout"
// hang-ups away while nobody is sending (hold, early media, a muted bridge).
func (m *Media) keepalive() {
	silence := make([]byte, frame)
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-m.closed:
			return
		case <-t.C:
		}
		m.mu.Lock()
		wait := 2 * time.Second
		if !m.latched {
			wait = 100 * time.Millisecond
		}
		if m.remote != nil && !m.inDigit && time.Since(m.lastSend) > wait {
			for i := range silence {
				silence[i] = 0xFF // mu-law zero
				if m.pt == PCMA {
					silence[i] = 0xD5
				}
			}
			before := m.seq
			mark := m.advance()
			m.sendLocked(m.pt, mark, m.ts, silence)
			m.seqOff += m.seq - before
		}
		m.mu.Unlock()
	}
}

// Remote is where we send, for logs.
func (m *Media) Remote() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.remote == nil {
		return ""
	}
	return m.remote.String()
}
