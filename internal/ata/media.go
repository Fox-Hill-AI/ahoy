package ata

import (
	"context"
	"errors"
	"math/rand/v2"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/pion/rtp"

	"github.com/Fox-Hill-AI/ahoy/line"
)

const (
	frameTime = 20 * time.Millisecond
	// Live sound that waits longer than liveMax is cut back to liveKeep, so a slow clock can't add delay forever.
	liveMax  = 6 * line.FrameBytes
	liveKeep = 3 * line.FrameBytes
)

// stream carries the sound of one lifted handset. It sends a frame every 20 ms from the first moment to the last,
// silence if there is nothing else, and hands over what the adapter sends.
type stream struct {
	conn  *net.UDPConn
	audio func([]byte)
	digit func(byte)
	flash func()

	mu     sync.Mutex
	to     media
	queue  []byte // prompts and tones, played before live sound
	live   []byte
	heard  time.Time // last packet from the adapter
	closed bool
	done   chan struct{}
}

// openStream takes a free even port on ip in the given range.
func openStream(ip netip.Addr, lo, hi uint16) (*stream, error) {
	n := int(hi-lo)/2 + 1
	start := rand.IntN(n)
	for i := range n {
		p := lo + uint16((start+i)%n*2)
		c, err := listenUDP(netip.AddrPortFrom(ip, p))
		if err == nil {
			return &stream{conn: c, done: make(chan struct{}), heard: time.Now()}, nil
		}
	}
	return nil, errors.New("no free port for sound")
}

func listenUDP(at netip.AddrPort) (*net.UDPConn, error) {
	lc := net.ListenConfig{Control: early}
	c, err := lc.ListenPacket(context.Background(), "udp", at.String())
	if err != nil {
		return nil, err
	}
	return c.(*net.UDPConn), nil
}

func (s *stream) local() netip.AddrPort {
	return s.conn.LocalAddr().(*net.UDPAddr).AddrPort()
}

func (s *stream) start() {
	s.mu.Lock()
	s.heard = time.Now() // it may have waited for a long ring
	s.mu.Unlock()
	go s.receive()
	go s.send()
}

func (s *stream) aim(m media) { s.mu.Lock(); s.to = m; s.mu.Unlock() }

func (s *stream) play(b []byte) { s.mu.Lock(); s.queue = append(s.queue, b...); s.mu.Unlock() }

func (s *stream) talk(b []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) > 0 {
		return // a prompt is playing over the call
	}
	s.live = append(s.live, b...)
	if len(s.live) > liveMax {
		s.live = append(s.live[:0], s.live[len(s.live)-liveKeep:]...)
	}
}

func (s *stream) flush() { s.mu.Lock(); s.queue = nil; s.mu.Unlock() }

func (s *stream) queued() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Duration(len(s.queue)) * time.Second / 8000
}

func (s *stream) quietFor() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.heard)
}

func (s *stream) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		close(s.done)
		s.conn.Close()
	}
}

// next takes one frame from the queues.
func (s *stream) next(f []byte) media {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := &s.queue
	if len(*q) == 0 {
		q = &s.live
	}
	n := copy(f, *q)
	*q = (*q)[n:]
	if len(*q) == 0 {
		*q = nil
	}
	for ; n < len(f); n++ {
		f[n] = line.Silence
	}
	return s.to
}

func (s *stream) send() {
	h := rtp.Header{Version: 2, Marker: true, SequenceNumber: uint16(rand.Uint32()), Timestamp: rand.Uint32(), SSRC: rand.Uint32()}
	var f [line.FrameBytes]byte
	begin, sent := time.Now(), 0
	tick := time.NewTicker(frameTime / 2)
	defer tick.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-tick.C:
		}
		// The count follows the clock, not the ticks, so a late tick never slows the sound down.
		due := int(time.Since(begin)/frameTime) + 1
		if due-sent > 10 {
			// The machine was stuck. What was missed is left out, and the time stamps say so.
			h.Timestamp += uint32(due-1-sent) * line.FrameBytes
			h.Marker = true
			sent = due - 1
		}
		for ; sent < due; sent++ {
			to := s.next(f[:])
			if to.active && to.addr.IsValid() {
				if b, err := (&rtp.Packet{Header: h, Payload: f[:]}).Marshal(); err == nil {
					s.conn.WriteToUDPAddrPort(b, to.addr)
				}
				h.Marker = false
			}
			h.SequenceNumber++
			h.Timestamp += line.FrameBytes
		}
	}
}

func (s *stream) receive() {
	buf := make([]byte, 2048)
	var keys keyPresses
	var sound order
	for {
		n, from, err := s.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue // for example "port unreachable" while the adapter is closing
		}
		s.mu.Lock()
		to := s.to
		s.mu.Unlock()
		if from.Addr().Unmap() != to.addr.Addr().Unmap() {
			continue
		}
		var p rtp.Packet
		if p.Unmarshal(buf[:n]) != nil || p.Version != 2 {
			continue
		}
		s.mu.Lock()
		s.heard = time.Now()
		s.mu.Unlock()
		if to.event != 0 && p.PayloadType == to.event {
			if e, ok := keys.next(&p); !ok {
				continue
			} else if e < 12 {
				s.digit("0123456789*#"[e])
			} else if e == 16 {
				s.flash()
			}
			continue
		}
		if p.PayloadType != 0 || len(p.Payload) == 0 || !sound.next(&p) {
			continue // not sound, or late, or twice
		}
		for b := p.Payload; len(b) >= line.FrameBytes; b = b[line.FrameBytes:] {
			s.audio(append([]byte(nil), b[:line.FrameBytes]...))
		}
	}
}

// keyPresses finds the key presses in RFC 4733 events. One press is many packets with one time stamp, and the first of
// them counts. A press of more than 8 seconds goes on under a new time stamp, right where the old one was full.
type keyPresses struct {
	any, ended bool
	ssrc, time uint32
	key        byte
	length     uint16
}

func (k *keyPresses) next(p *rtp.Packet) (key byte, isNew bool) {
	if len(p.Payload) < 4 {
		return 0, false
	}
	key, end, length := p.Payload[0], p.Payload[1]&0x80 != 0, uint16(p.Payload[2])<<8|uint16(p.Payload[3])
	if k.any && p.SSRC == k.ssrc {
		switch since := p.Timestamp - k.time; {
		case since == 0:
			k.ended = k.ended || end
			k.length = max(k.length, length)
			return 0, false
		case -since <= 10*8000:
			return 0, false // late. Further back it is a new beginning
		case key == k.key && !k.ended && k.length >= 0xF000 && since >= uint32(k.length) && since <= 0xFFFF+800:
			k.time, k.length, k.ended = p.Timestamp, length, end
			return 0, false
		}
	}
	*k = keyPresses{any: true, ended: end, ssrc: p.SSRC, time: p.Timestamp, key: key, length: length}
	return key, true
}

// order drops sound that comes late or twice. Two packets in a row that only look late are a new beginning.
type order struct {
	any       bool
	ssrc      uint32
	last, new uint16
}

func (o *order) next(p *rtp.Packet) bool {
	n := p.SequenceNumber
	if o.any && p.SSRC == o.ssrc && int16(n-o.last) <= 0 && n != o.new {
		o.new = n + 1
		return false
	}
	*o = order{any: true, ssrc: p.SSRC, last: n, new: n + 1}
	return true
}
