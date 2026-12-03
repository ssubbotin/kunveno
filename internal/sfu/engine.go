// Package sfu forwards RTP between participants with pion/webrtc. The server is
// the only offerer; clients only answer.
package sfu

import (
	"fmt"
	"log/slog"
	"net"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/nack"
	"github.com/pion/webrtc/v4"

	"github.com/ssubbotin/kunveno/internal/media"
)

// numKinds sizes the arrays indexed by media.Kind.
const numKinds = int(media.KindCamera) + 1

// kindForMid maps the participant's fixed send slots to what they carry: the server creates
// them in this order on every connection (mid 0 audio, mid 1 screen, mid 2 camera).
func kindForMid(mid string) (media.Kind, bool) {
	switch mid {
	case "0":
		return media.KindAudio, true
	case "1":
		return media.KindScreen, true
	case "2":
		return media.KindCamera, true
	}
	return 0, false
}

// EngineConfig selects the UDP port and the single advertised host address.
type EngineConfig struct {
	UDPPort int
	// TCP adds a passive ICE-TCP candidate on TCPPort, for clients whose UDP path to the
	// server is blocked or unreliable. Browsers prefer UDP and fall back to it on their own.
	TCP             bool
	TCPPort         int
	AdvertiseIP     string
	ShareMaxKbps    int  // media.share_max_kbps: the highest cap rate control gives a shared screen; 0 means 2500
	IncludeLoopback bool // tests only
}

// Engine owns the pion settings and the shared UDP socket.
type Engine struct {
	media *webrtc.MediaEngine
	reg   *interceptor.Registry
	se    webrtc.SettingEngine
	conn  *net.UDPConn
	tcp   net.Listener // nil without ICE-TCP
	log   *slog.Logger

	shareCap float64 // bits a second
}

func NewEngine(cfg EngineConfig, log *slog.Logger) (*Engine, error) {
	m := &webrtc.MediaEngine{}
	if err := m.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: "minptime=10;useinbandfec=1"},
		PayloadType:        111,
	}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}
	fb := []webrtc.RTCPFeedback{{Type: "goog-remb"}, {Type: "ccm", Parameter: "fir"}, {Type: "nack"}, {Type: "nack", Parameter: "pli"}}
	if err := m.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000, RTCPFeedback: fb},
		PayloadType:        96,
	}, webrtc.RTPCodecTypeVideo); err != nil {
		return nil, err
	}
	reg, err := registerInterceptors(m)
	if err != nil {
		return nil, err
	}
	reg.Add(sentCounterFactory{})
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: cfg.UDPPort})
	if err != nil {
		return nil, fmt.Errorf("listen udp %d: %w", cfg.UDPPort, err)
	}
	se := webrtc.SettingEngine{}
	se.SetLite(true)
	se.SetICEUDPMux(webrtc.NewICEUDPMux(nil, conn))
	se.SetNAT1To1IPs([]string{cfg.AdvertiseIP}, webrtc.ICECandidateTypeHost)
	networks := []webrtc.NetworkType{webrtc.NetworkTypeUDP4}
	var tcp net.Listener
	if cfg.TCP {
		tcp, err = listenICETCP(cfg.TCPPort)
		if err != nil {
			conn.Close()
			return nil, fmt.Errorf("listen tcp %d: %w", cfg.TCPPort, err)
		}
		se.SetICETCPMux(webrtc.NewICETCPMux(nil, tcp, 64))
		networks = append(networks, webrtc.NetworkTypeTCP4)
	}
	se.SetNetworkTypes(networks)
	if cfg.IncludeLoopback {
		se.SetIncludeLoopbackCandidate(true)
	}
	shareKbps := cfg.ShareMaxKbps
	if shareKbps <= 0 {
		shareKbps = 2500
	}
	return &Engine{media: m, reg: reg, se: se, conn: conn, tcp: tcp, log: log, shareCap: float64(shareKbps) * 1000}, nil
}

// registerInterceptors is pion's RegisterDefaultInterceptors with its NACK responder replaced by
// the budgeted resender (resend.go). The resender comes first, where pion puts its responder:
// resends go straight to the transport.
func registerInterceptors(m *webrtc.MediaEngine) (*interceptor.Registry, error) {
	reg := &interceptor.Registry{}
	gen, err := nack.NewGeneratorInterceptor()
	if err != nil {
		return nil, err
	}
	reg.Add(resenderFactory{})
	reg.Add(gen)
	if err := webrtc.ConfigureRTCPReports(reg); err != nil {
		return nil, err
	}
	if err := webrtc.ConfigureSimulcastExtensionHeaders(m); err != nil {
		return nil, err
	}
	if err := webrtc.ConfigureStatsInterceptor(reg); err != nil {
		return nil, err
	}
	if err := webrtc.ConfigureTWCCSender(m, reg); err != nil {
		return nil, err
	}
	return reg, nil
}

// Port is the bound UDP port (useful when 0 was requested).
func (e *Engine) Port() int { return e.conn.LocalAddr().(*net.UDPAddr).Port }

// TCPPort is the ICE-TCP port, or 0 when ICE-TCP is off.
func (e *Engine) TCPPort() int {
	if e.tcp == nil {
		return 0
	}
	return e.tcp.Addr().(*net.TCPAddr).Port
}

func (e *Engine) Close() error {
	if e.tcp != nil {
		_ = e.tcp.Close()
	}
	return e.conn.Close()
}
