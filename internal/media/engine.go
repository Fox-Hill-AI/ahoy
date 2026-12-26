// Package media is an Ahoy phone's end of the sound of a call, for programs
// without a browser: the box for old telephones, and the server when a call goes
// out to another phone system. It speaks G.711 only, which browsers and
// telephones both know, so nothing is ever converted.
package media

import (
	"io"
	"net"
	"time"

	"github.com/pion/dtls/v3"
	"github.com/pion/ice/v4"
	"github.com/pion/interceptor"
	"github.com/pion/logging"
	"github.com/pion/stun/v4"
	"github.com/pion/webrtc/v4"
)

// Config of an engine. The zero value is fine.
type Config struct {
	// Port carries every call over one UDP port. 0 takes a free one for each call.
	Port int
	// Loopback also offers addresses of this computer to itself, for tests.
	Loopback bool
	// Trace gets the inner workings of the libraries. May be nil.
	Trace io.Writer
}

// Engine makes the ends of calls.
type Engine struct {
	codecs  *webrtc.MediaEngine
	reports *interceptor.Registry
	set     webrtc.SettingEngine
	mux     *mux
}

// NewEngine prepares an engine.
func NewEngine(cfg Config) (*Engine, error) {
	logs := logging.NewDefaultLoggerFactory()
	logs.DefaultLogLevel = logging.LogLevelDisabled
	if cfg.Trace != nil {
		logs.DefaultLogLevel, logs.Writer = logging.LogLevelInfo, cfg.Trace
	}
	e := &Engine{codecs: &webrtc.MediaEngine{}, reports: &interceptor.Registry{}, set: webrtc.SettingEngine{LoggerFactory: logs}}

	// Only what is registered here can ever be agreed on.
	if err := e.codecs.RegisterCodec(webrtc.RTPCodecParameters{PayloadType: 0, RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypePCMU, ClockRate: Rate}}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}
	if err := webrtc.ConfigureRTCPReports(e.reports); err != nil {
		return nil, err
	}
	if cfg.Port != 0 {
		var err error
		if e.mux, err = newMux(cfg.Port, cfg.Loopback, logs.NewLogger("ice")); err != nil {
			return nil, err
		}
		e.set.SetICEUDPMux(e.mux)
	} else {
		e.set.SetInterfaceFilter(func(n string) bool { return !skipInterface(n) })
	}
	nets := []webrtc.NetworkType{webrtc.NetworkTypeUDP4}
	if c, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback}); err == nil {
		_ = c.Close()
		nets = append(nets, webrtc.NetworkTypeUDP6)
	}
	e.set.SetNetworkTypes(nets)
	e.set.SetIncludeLoopbackCandidate(cfg.Loopback)
	e.set.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	e.set.SetICETimeouts(5*time.Second, 10*time.Second, 2*time.Second)
	e.set.SetSRTPProtectionProfiles(dtls.SRTP_AES128_CM_HMAC_SHA1_80) // every browser has it, and it is quick on a small board
	return e, nil
}

// Close lets go of the port.
func (e *Engine) Close() error {
	if e.mux == nil {
		return nil
	}
	return e.mux.Close()
}

func (e *Engine) api() *webrtc.API {
	s := e.set
	s.SetICEBindingRequestHandler(follow())
	return webrtc.NewAPI(webrtc.WithMediaEngine(e.codecs), webrtc.WithInterceptorRegistry(e.reports), webrtc.WithSettingEngine(s))
}

// follow makes us send where the browser sends. When a phone leaves the Wi-Fi,
// its browser quietly moves to another path. The library would ignore that if the
// old path had the higher rank, and the phone would hear nothing. So we move too,
// once the old path has gone quiet.
func follow() func(*stun.Message, ice.Candidate, ice.Candidate, *ice.CandidatePair) bool {
	var cur *ice.CandidatePair
	return func(m *stun.Message, _, _ ice.Candidate, p *ice.CandidatePair) bool {
		if !m.Contains(stun.AttrUseCandidate) || p.LastResponseReceivedAt().IsZero() || p == cur {
			return false
		}
		if cur != nil && time.Since(cur.LastPacketReceivedAt()) < time.Second {
			return false
		}
		moved := cur != nil
		cur = p
		return moved
	}
}
