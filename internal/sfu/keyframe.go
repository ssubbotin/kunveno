package sfu

import (
	"sync"
	"time"
)

// keyframeInterval is the shortest gap between two keyframe requests to one publisher's track.
// A keyframe of a detailed screen is a burst many times the size of an ordinary frame; when a
// lossy link made viewers ask for one each, the bursts themselves kept the link lossy.
const keyframeInterval = time.Second

// keyframeGate lets at most one keyframe request through per interval. Requests that arrive
// inside the interval are merged into one, sent when the interval ends, so a viewer who joined a
// moment after the last keyframe still gets a picture.
type keyframeGate struct {
	interval time.Duration
	send     func()
	now      func() time.Time
	after    func(time.Duration, func()) (cancel func())

	mu      sync.Mutex
	last    time.Time
	cancel  func() // the pending trailing request, or nil
	stopped bool
}

func newKeyframeGate(interval time.Duration, send func()) *keyframeGate {
	return &keyframeGate{
		interval: interval,
		send:     send,
		now:      time.Now,
		after: func(d time.Duration, f func()) func() {
			t := time.AfterFunc(d, f)
			return func() { t.Stop() }
		},
	}
}

func (g *keyframeGate) request() {
	g.mu.Lock()
	if g.stopped || g.cancel != nil {
		g.mu.Unlock()
		return
	}
	now := g.now()
	wait := g.interval - now.Sub(g.last)
	if g.last.IsZero() || wait <= 0 {
		g.last = now
		g.mu.Unlock()
		g.send()
		return
	}
	g.cancel = g.after(wait, g.trailing)
	g.mu.Unlock()
}

func (g *keyframeGate) trailing() {
	g.mu.Lock()
	if g.stopped || g.cancel == nil {
		g.mu.Unlock()
		return
	}
	g.cancel = nil
	g.last = g.now()
	g.mu.Unlock()
	g.send()
}

// stop drops a pending request and ignores later ones.
func (g *keyframeGate) stop() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stopped = true
	if g.cancel != nil {
		g.cancel()
		g.cancel = nil
	}
}
