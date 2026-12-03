package sfu

import (
	"sync"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"

	"github.com/ssubbotin/kunveno/internal/metrics"
)

// The NACK responder of pion resends every packet a viewer asks for, as often as it asks. On a
// congested link that turns loss into more traffic: viewers behind one slow tunnel once made the
// server send three times the video it forwarded. This responder keeps the resends of each
// outgoing stream within a share of that stream's own rate and sends a packet again only after a
// gap.
const (
	resendShare      = 0.25                   // resends may add this share of the stream's rate
	resendFloor      = 64_000 / 8             // bytes a second always allowed, for quiet streams
	resendBurst      = 300 * time.Millisecond // bucket depth, in time at the allowed rate
	resendMinDepth   = 6000                   // bucket depth floor in bytes: a few full packets
	resendRepeatGap  = 100 * time.Millisecond // a packet is resent at most once per gap
	resendBufferSize = 1024                   // packets kept per stream
	rateWindow       = 500 * time.Millisecond // how often the stream's rate is re-measured
)

// resendBudget is a token bucket in bytes, refilled at a share of the measured stream rate.
type resendBudget struct {
	rate     float64 // bytes a second the stream itself sends
	winStart time.Time
	winBytes int
	tokens   float64
	last     time.Time
}

// wrote records n bytes of the stream itself.
func (b *resendBudget) wrote(n int, now time.Time) {
	if b.winStart.IsZero() {
		b.winStart = now
	}
	b.winBytes += n
	if el := now.Sub(b.winStart); el >= rateWindow {
		r := float64(b.winBytes) / el.Seconds()
		if b.rate == 0 {
			b.rate = r
		} else {
			b.rate = (b.rate + r) / 2
		}
		b.winStart, b.winBytes = now, 0
	}
}

// allow takes n bytes from the bucket, or reports that the resend does not fit.
func (b *resendBudget) allow(n int, now time.Time) bool {
	perSec := max(resendFloor, resendShare*b.rate)
	depth := max(resendMinDepth, perSec*resendBurst.Seconds())
	if b.last.IsZero() {
		b.tokens = depth
	} else {
		b.tokens = min(depth, b.tokens+perSec*now.Sub(b.last).Seconds())
	}
	b.last = now
	if b.tokens < float64(n) {
		return false
	}
	b.tokens -= float64(n)
	return true
}

type sentPacket struct {
	header  rtp.Header
	payload []byte
	resent  time.Time
}

type resendStream struct {
	writer interceptor.RTPWriter
	mu     sync.Mutex
	pkts   [resendBufferSize]*sentPacket
	budget resendBudget
}

type resenderFactory struct{}

func (resenderFactory) NewInterceptor(string) (interceptor.Interceptor, error) {
	return newResender(), nil
}

// resender replaces pion's NACK responder (see NewEngine).
type resender struct {
	interceptor.NoOp
	now     func() time.Time
	mu      sync.Mutex
	streams map[uint32]*resendStream
}

func newResender() *resender {
	return &resender{now: time.Now, streams: map[uint32]*resendStream{}}
}

func supportsNack(info *interceptor.StreamInfo) bool {
	for _, fb := range info.RTCPFeedback {
		if fb.Type == "nack" && fb.Parameter == "" {
			return true
		}
	}
	return false
}

func (r *resender) BindLocalStream(info *interceptor.StreamInfo, writer interceptor.RTPWriter) interceptor.RTPWriter {
	if !supportsNack(info) {
		return writer
	}
	s := &resendStream{writer: writer}
	r.mu.Lock()
	r.streams[info.SSRC] = s
	r.mu.Unlock()
	ssrc := info.SSRC
	return interceptor.RTPWriterFunc(func(h *rtp.Header, payload []byte, a interceptor.Attributes) (int, error) {
		if h.SSRC == ssrc {
			p := &sentPacket{header: h.Clone(), payload: append([]byte(nil), payload...)}
			s.mu.Lock()
			s.pkts[h.SequenceNumber%resendBufferSize] = p
			s.budget.wrote(len(payload), r.now())
			s.mu.Unlock()
		}
		return writer.Write(h, payload, a)
	})
}

func (r *resender) UnbindLocalStream(info *interceptor.StreamInfo) {
	r.mu.Lock()
	delete(r.streams, info.SSRC)
	r.mu.Unlock()
}

func (r *resender) BindRTCPReader(reader interceptor.RTCPReader) interceptor.RTCPReader {
	return interceptor.RTCPReaderFunc(func(b []byte, a interceptor.Attributes) (int, interceptor.Attributes, error) {
		i, attr, err := reader.Read(b, a)
		if err != nil {
			return 0, nil, err
		}
		if attr == nil {
			attr = make(interceptor.Attributes)
		}
		pkts, err := attr.GetRTCPPackets(b[:i])
		if err != nil {
			return 0, nil, err
		}
		for _, p := range pkts {
			if n, ok := p.(*rtcp.TransportLayerNack); ok {
				go r.resend(n)
			}
		}
		return i, attr, nil
	})
}

func (r *resender) Close() error {
	r.mu.Lock()
	r.streams = map[uint32]*resendStream{}
	r.mu.Unlock()
	return nil
}

// resend sends again the packets a NACK names that are still kept, were not resent within the
// gap, and fit the stream's budget.
func (r *resender) resend(n *rtcp.TransportLayerNack) {
	r.mu.Lock()
	s, ok := r.streams[n.MediaSSRC]
	r.mu.Unlock()
	if !ok {
		return
	}
	now := r.now()
	var out []*sentPacket
	var gone, repeat, budget int
	s.mu.Lock()
	for _, pair := range n.Nacks {
		pair.Range(func(seq uint16) bool {
			p := s.pkts[seq%resendBufferSize]
			switch {
			case p == nil || p.header.SequenceNumber != seq:
				gone++
			case !p.resent.IsZero() && now.Sub(p.resent) < resendRepeatGap:
				repeat++
			case !s.budget.allow(len(p.payload), now):
				budget++
			default:
				p.resent = now
				out = append(out, p)
			}
			return true
		})
	}
	s.mu.Unlock()
	for _, p := range out {
		h := p.header
		_, _ = s.writer.Write(&h, p.payload, interceptor.Attributes{})
	}
	metrics.Retransmissions.WithLabelValues("sent").Add(float64(len(out)))
	metrics.Retransmissions.WithLabelValues("repeat").Add(float64(repeat))
	metrics.Retransmissions.WithLabelValues("budget").Add(float64(budget))
	metrics.Retransmissions.WithLabelValues("gone").Add(float64(gone))
}
