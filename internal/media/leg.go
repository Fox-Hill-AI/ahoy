package media

import (
	"encoding/json"
	"errors"
	"sync"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"

	"github.com/Fox-Hill-AI/ahoy/protocol"
)

// Hooks is what a leg tells its owner. They run on the leg's own goroutines and
// must not wait for the leg.
type Hooks struct {
	// Signal goes to the phone at the other end.
	Signal func(protocol.SignalData)
	// Sound gets every packet of the far voice as it arrives.
	Sound func(*rtp.Packet)
	// State gets "connected" and "failed", each at most once.
	State func(string)
}

// Leg is one end of a call, for one round of finding each other.
type Leg struct {
	Out   *Out
	round int
	hooks Hooks
	pc    *webrtc.PeerConnection

	mu    sync.Mutex // orders everything that changes pc
	early []webrtc.ICECandidateInit
	paths int // candidates the other phone named

	outMu sync.Mutex
	hold  bool // candidates wait until the description is on its way
	held  []webrtc.ICECandidateInit

	stateMu     sync.Mutex
	up, stopped bool
}

// Join starts looking for the other phone, as a Join message says.
func (e *Engine) Join(d protocol.Down, hooks Hooks) (*Leg, error) {
	conf := webrtc.Configuration{BundlePolicy: webrtc.BundlePolicyMaxBundle}
	for _, s := range d.ICE {
		conf.ICEServers = append(conf.ICEServers, webrtc.ICEServer{URLs: s.URLs, Username: s.Username, Credential: s.Credential})
	}
	pc, err := e.api().NewPeerConnection(conf)
	if err != nil {
		return nil, err
	}
	out, err := newOut()
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	l := &Leg{Out: out, round: d.Round, hooks: hooks, pc: pc}
	sender, err := pc.AddTrack(out.track)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	go func() { // reports must be read, or they never reach the part that needs them
		b := make([]byte, 1500)
		for {
			if _, _, err := sender.Read(b); err != nil {
				return
			}
		}
	}()
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c != nil {
			l.candidate(c.ToJSON())
		} else {
			l.candidate(webrtc.ICECandidateInit{})
		}
	})
	pc.OnTrack(func(t *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		for {
			p, _, err := t.ReadRTP()
			if err != nil {
				return
			}
			if p.PayloadType == uint8(t.PayloadType()) && len(p.Payload) > 0 {
				hooks.Sound(p)
			}
		}
	})
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		switch s {
		case webrtc.PeerConnectionStateConnected:
			l.report("connected")
		case webrtc.PeerConnectionStateFailed:
			l.report("failed")
		}
	})
	if d.Offer {
		l.mu.Lock()
		defer l.mu.Unlock()
		o, err := pc.CreateOffer(nil)
		if err == nil {
			err = l.describe(o)
		}
		if err != nil {
			l.Close()
			return nil, err
		}
	}
	return l, nil
}

func (l *Leg) report(state string) {
	l.stateMu.Lock()
	tell := !l.stopped && (state == "failed" || !l.up)
	l.up = true
	l.stopped = l.stopped || state == "failed"
	l.stateMu.Unlock()
	if tell {
		l.hooks.State(state)
	}
}

// Round is the number from the Join this leg belongs to.
func (l *Leg) Round() int { return l.round }

// describe sets and sends our description. Looking for paths starts inside
// SetLocalDescription, so without the hold a candidate could overtake it.
func (l *Leg) describe(d webrtc.SessionDescription) error {
	l.outMu.Lock()
	l.hold = true
	l.outMu.Unlock()
	err := l.pc.SetLocalDescription(d)
	l.outMu.Lock()
	defer l.outMu.Unlock()
	if err == nil {
		l.hooks.Signal(protocol.SignalData{Kind: d.Type.String(), SDP: d.SDP, Round: l.round})
	}
	held := l.held
	l.hold, l.held = false, nil
	for _, c := range held {
		l.sendCandidate(c)
	}
	return err
}

func (l *Leg) candidate(c webrtc.ICECandidateInit) {
	l.outMu.Lock()
	defer l.outMu.Unlock()
	if l.hold {
		l.held = append(l.held, c)
		return
	}
	l.sendCandidate(c)
}

func (l *Leg) sendCandidate(c webrtc.ICECandidateInit) {
	b := json.RawMessage("{}")
	if c.Candidate != "" {
		b, _ = json.Marshal(c) //nolint:errchkjson // plain strings and numbers
	}
	l.hooks.Signal(protocol.SignalData{ICE: b, Round: l.round})
}

// Signal takes what the other phone sent. Leftovers of an older round are dropped.
func (l *Leg) Signal(s *protocol.SignalData) error {
	if s == nil || s.Round != l.round {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if s.SDP == "" {
		var c webrtc.ICECandidateInit
		if json.Unmarshal(s.ICE, &c) != nil || c.Candidate == "" {
			return nil // no more candidates come
		}
		if l.paths++; l.paths > 100 {
			return errors.New("too many addresses") // we would knock at each of them
		}
		if l.pc.RemoteDescription() == nil {
			l.early = append(l.early, c)
			return nil
		}
		return l.pc.AddICECandidate(c)
	}
	kind := webrtc.NewSDPType(s.Kind)
	if kind != webrtc.SDPTypeOffer && kind != webrtc.SDPTypeAnswer {
		return errors.New("unknown description")
	}
	if err := l.pc.SetRemoteDescription(webrtc.SessionDescription{Type: kind, SDP: s.SDP}); err != nil {
		return err
	}
	for _, c := range l.early {
		_ = l.pc.AddICECandidate(c) // one odd candidate must not stop the others
	}
	l.early = nil
	if kind == webrtc.SDPTypeAnswer {
		return nil
	}
	a, err := l.pc.CreateAnswer(nil)
	if err != nil {
		return err
	}
	return l.describe(a)
}

// Close ends the leg. It returns at once.
func (l *Leg) Close() {
	l.stateMu.Lock()
	l.stopped = true
	l.stateMu.Unlock()
	go l.pc.Close() //nolint:errcheck // never from inside one of the library's own callbacks
}
