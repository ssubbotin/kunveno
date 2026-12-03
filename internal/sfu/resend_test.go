package sfu

import (
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

type recordingWriter struct{ seqs []uint16 }

func (w *recordingWriter) Write(h *rtp.Header, _ []byte, _ interceptor.Attributes) (int, error) {
	w.seqs = append(w.seqs, h.SequenceNumber)
	return 0, nil
}

// newTestResender binds one video stream with NACK feedback and sends n packets of size bytes
// spread evenly over one second, so the stream's measured rate is n*size bytes a second.
func newTestResender(t *testing.T, n, size int) (*resender, *recordingWriter, *time.Time) {
	t.Helper()
	now := time.Unix(1000, 0)
	r := newResender()
	r.now = func() time.Time { return now }
	out := &recordingWriter{}
	info := &interceptor.StreamInfo{SSRC: 42, MimeType: webrtc.MimeTypeVP8, RTCPFeedback: []interceptor.RTCPFeedback{{Type: "nack"}}}
	w := r.BindLocalStream(info, out)
	payload := make([]byte, size)
	for i := range n {
		if _, err := w.Write(&rtp.Header{SSRC: 42, SequenceNumber: uint16(i)}, payload, nil); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second / time.Duration(n))
	}
	out.seqs = nil
	return r, out, &now
}

func nackFor(seqs ...uint16) *rtcp.TransportLayerNack {
	return &rtcp.TransportLayerNack{MediaSSRC: 42, Nacks: rtcp.NackPairsFromSequenceNumbers(seqs)}
}

func TestResenderResendsANackedPacket(t *testing.T) {
	r, out, _ := newTestResender(t, 100, 1000)
	r.resend(nackFor(90))
	if len(out.seqs) != 1 || out.seqs[0] != 90 {
		t.Fatalf("resent %v, want [90]", out.seqs)
	}
}

// A browser repeats a NACK until the packet arrives; on a congested link the repeats come before
// the first resend could have arrived, and each copy would only add to the queue.
func TestResenderSkipsARepeatWithinTheGap(t *testing.T) {
	r, out, now := newTestResender(t, 100, 1000)
	r.resend(nackFor(90))
	*now = now.Add(resendRepeatGap / 2)
	r.resend(nackFor(90))
	if len(out.seqs) != 1 {
		t.Fatalf("resent %v within the gap, want once", out.seqs)
	}
	*now = now.Add(resendRepeatGap)
	r.resend(nackFor(90))
	if len(out.seqs) != 2 {
		t.Fatalf("resent %v after the gap, want twice", out.seqs)
	}
}

// Resends of one stream stay within a share of that stream's own rate, however many packets the
// viewer asks for.
func TestResenderKeepsToTheBudget(t *testing.T) {
	r, out, now := newTestResender(t, 100, 1000) // 100 kB/s
	seqs := make([]uint16, 0, 60)
	for i := range 60 {
		seqs = append(seqs, uint16(40+i))
	}
	r.resend(nackFor(seqs...))
	burst := int(resendShare * 100_000 * resendBurst.Seconds() / 1000)
	if len(out.seqs) < burst-1 || len(out.seqs) > burst+1 {
		t.Fatalf("resent %d packets at once, want about %d", len(out.seqs), burst)
	}
	// A second later the budget has refilled by a share of the rate, capped at the burst.
	out.seqs = nil
	*now = now.Add(time.Second)
	r.resend(nackFor(seqs...))
	if len(out.seqs) == 0 || len(out.seqs) > burst+1 {
		t.Fatalf("resent %d packets after a second, want 1..%d", len(out.seqs), burst+1)
	}
}

func TestResenderIgnoresPacketsNoLongerKept(t *testing.T) {
	r, out, _ := newTestResender(t, resendBufferSize+10, 100)
	r.resend(nackFor(5))
	if len(out.seqs) != 0 {
		t.Fatalf("resent %v, want nothing: packet 5 was overwritten", out.seqs)
	}
}

func TestResenderLeavesStreamsWithoutNackAlone(t *testing.T) {
	r := newResender()
	out := &recordingWriter{}
	info := &interceptor.StreamInfo{SSRC: 7, MimeType: webrtc.MimeTypeOpus}
	if w := r.BindLocalStream(info, out); w != interceptor.RTPWriter(out) {
		t.Fatal("an audio stream without NACK feedback got wrapped")
	}
}

func TestResendBudgetFloorLetsAQuietStreamRecover(t *testing.T) {
	var b resendBudget
	now := time.Unix(1000, 0)
	if !b.allow(1200, now) {
		t.Fatal("first resend of a stream with no measured rate refused")
	}
}
