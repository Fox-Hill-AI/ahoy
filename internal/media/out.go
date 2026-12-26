package media

import (
	"sync"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

// Out writes a call's outgoing sound. Tones, prompts and packets passed on from
// a telephone all go through it, so the far end hears one unbroken stream however
// often the source changes.
type Out struct {
	track *webrtc.TrackLocalStaticRTP

	mu       sync.Mutex
	started  bool
	lastSeq  uint16
	lastTS   uint32
	lastSent time.Time
	passing  bool
	from     uint32
	seqOff   uint16
	tsOff    uint32
}

func newOut() (*Out, error) {
	t, err := webrtc.NewTrackLocalStaticRTP(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypePCMU, ClockRate: Rate}, "audio", "ahoy")
	return &Out{track: t}, err
}

// next is the place in the stream for the first packet after a pause.
func (o *Out) next(now time.Time) (uint16, uint32) {
	if !o.started {
		o.started = true
		return 1, 0
	}
	frames := uint32((now.Sub(o.lastSent) + 10*time.Millisecond) / (20 * time.Millisecond))
	return o.lastSeq + 1, o.lastTS + max(frames, 1)*Frame
}

// Frame sends 20 ms of mu-law sound. The caller keeps the pace.
func (o *Out) Frame(b []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	seq, ts, first := o.lastSeq+1, o.lastTS+Frame, false
	if !o.started || o.passing || now.Sub(o.lastSent) > 80*time.Millisecond {
		seq, ts = o.next(now)
		first = true
	}
	o.passing = false
	o.lastSeq, o.lastTS, o.lastSent = seq, ts, now
	return o.track.WriteRTP(&rtp.Packet{Header: rtp.Header{Version: 2, Marker: first, SequenceNumber: seq, Timestamp: ts}, Payload: b})
}

// Pass sends on a G.711 packet from another stream the moment it arrives. Its
// place relative to its neighbors stays, so the far end still sees real losses
// and delays and can smooth them itself.
func (o *Out) Pass(p *rtp.Packet) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	now, q := time.Now(), *p
	if !o.passing || o.from != p.SSRC {
		seq, ts := o.next(now)
		o.seqOff, o.tsOff = seq-p.SequenceNumber, ts-p.Timestamp
		o.passing, o.from = true, p.SSRC
		q.Marker = true
	}
	q.SequenceNumber += o.seqOff
	q.Timestamp += o.tsOff
	if int16(q.SequenceNumber-o.lastSeq) > 0 {
		o.lastSeq, o.lastTS = q.SequenceNumber, q.Timestamp
	}
	o.lastSent = now
	return o.track.WriteRTP(&q)
}
