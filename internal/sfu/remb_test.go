package sfu

import (
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"

	"github.com/ssubbotin/kunveno/internal/media"
)

// A viewer that loses a third of a shared screen makes the server cap the sharer's browser below
// media.share_max_kbps with REMB.
func TestLossyViewerCapsTheSharer(t *testing.T) {
	const shareKbps = 1200
	eng, err := NewEngine(EngineConfig{UDPPort: 0, AdvertiseIP: "127.0.0.1", IncludeLoopback: true, ShareMaxKbps: shareKbps}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	sigA, sigB := &chanSignaler{offers: make(chan string, 8)}, &chanSignaler{offers: make(chan string, 8)}
	var peerB *Peer
	var once sync.Once
	peerA, _ := eng.NewPeer("a", sigA, media.Handlers{OnPublisher: func(src media.Source, k media.Kind) {
		if k == media.KindScreen {
			once.Do(func() { _ = peerB.Subscribe(src, media.KindScreen) })
		}
	}})
	peerB, _ = eng.NewPeer("b", sigB, media.Handlers{})
	defer peerA.Close()
	defer peerB.Close()

	browserA, browserB := newBrowser(t), newBrowser(t)
	browserB.OnTrack(func(tr *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		for {
			if _, _, err := tr.ReadRTP(); err != nil {
				return
			}
		}
	})
	screen, _ := webrtc.NewTrackLocalStaticRTP(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8}, "screen", "a")
	remb := make(chan float32, 16)
	go func() {
		first := true
		for sdp := range sigA.offers {
			_ = browserA.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: sdp})
			if first {
				// The first video slot of the offer is mid 1, the screen.
				sender, _ := browserA.AddTrack(screen)
				go func(s *webrtc.RTPSender) {
					for {
						pkts, _, err := s.ReadRTCP()
						if err != nil {
							return
						}
						for _, p := range pkts {
							if r, ok := p.(*rtcp.ReceiverEstimatedMaximumBitrate); ok {
								select {
								case remb <- r.Bitrate:
								default:
								}
							}
						}
					}
				}(sender)
				first = false
			}
			answer, _ := browserA.CreateAnswer(nil)
			g := webrtc.GatheringCompletePromise(browserA)
			_ = browserA.SetLocalDescription(answer)
			<-g
			_ = peerA.HandleAnswer(browserA.LocalDescription().SDP)
		}
	}()
	done := make(chan struct{})
	defer close(done)
	go answerLoop(t, browserB, sigB.offers, peerB, done)
	peerA.Negotiate()
	peerB.Negotiate()

	// 100 packets a second of 1000 bytes, every third one never sent: the viewer sees 33% loss.
	go func() {
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		var seq uint16
		var ts uint32
		payload := make([]byte, 1000)
		payload[0] = 0x10
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				seq++
				ts += 900
				if seq%3 == 0 {
					continue
				}
				_ = screen.WriteRTP(&rtp.Packet{Header: rtp.Header{Version: 2, PayloadType: 96, SequenceNumber: seq, Timestamp: ts}, Payload: payload})
			}
		}
	}()

	deadline := time.After(15 * time.Second)
	for {
		select {
		case got := <-remb:
			if got < shareKbps*1000+rembAudio {
				return // capped below the configured share rate
			}
		case <-deadline:
			t.Fatal("the sharer got no REMB below its cap while its viewer lost a third of the packets")
		}
	}
}
