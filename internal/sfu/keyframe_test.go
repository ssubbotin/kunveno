package sfu

import (
	"testing"
	"time"
)

// fakeClock drives a keyframeGate without sleeping: now is set by hand and the one pending timer
// fires when the test says so.
type fakeClock struct {
	t       time.Time
	pending func()
	wait    time.Duration
}

func (c *fakeClock) now() time.Time { return c.t }
func (c *fakeClock) after(d time.Duration, f func()) func() {
	c.wait, c.pending = d, f
	return func() { c.pending = nil }
}
func (c *fakeClock) fire() {
	f := c.pending
	c.pending = nil
	c.t = c.t.Add(c.wait)
	f()
}

func newTestGate(c *fakeClock, sent *int) *keyframeGate {
	g := newKeyframeGate(time.Second, func() { *sent++ })
	g.now, g.after = c.now, c.after
	return g
}

func TestKeyframeGateSendsTheFirstRequestAtOnce(t *testing.T) {
	c := &fakeClock{t: time.Unix(1000, 0)}
	sent := 0
	g := newTestGate(c, &sent)
	g.request()
	if sent != 1 || c.pending != nil {
		t.Fatalf("sent %d, pending %v; want 1 at once and nothing pending", sent, c.pending != nil)
	}
}

// A burst of requests inside one interval (viewers whose picture broke at the same moment) costs
// the sharer one keyframe now and one when the interval ends, never one per viewer.
func TestKeyframeGateMergesABurst(t *testing.T) {
	c := &fakeClock{t: time.Unix(1000, 0)}
	sent := 0
	g := newTestGate(c, &sent)
	g.request()
	c.t = c.t.Add(200 * time.Millisecond)
	for range 20 {
		g.request()
	}
	if sent != 1 {
		t.Fatalf("sent %d inside the interval, want 1", sent)
	}
	if c.pending == nil || c.wait != 800*time.Millisecond {
		t.Fatalf("pending %v after %v, want one trailing request after 800ms", c.pending != nil, c.wait)
	}
	c.fire()
	if sent != 2 {
		t.Fatalf("sent %d after the interval, want 2", sent)
	}
	// The trailing request starts a new interval.
	c.t = c.t.Add(100 * time.Millisecond)
	g.request()
	if sent != 2 || c.pending == nil {
		t.Fatalf("sent %d, pending %v; want the request held for the next interval", sent, c.pending != nil)
	}
}

func TestKeyframeGatePassesSpacedRequests(t *testing.T) {
	c := &fakeClock{t: time.Unix(1000, 0)}
	sent := 0
	g := newTestGate(c, &sent)
	for range 3 {
		g.request()
		c.t = c.t.Add(1500 * time.Millisecond)
	}
	if sent != 3 || c.pending != nil {
		t.Fatalf("sent %d, pending %v; want 3 and nothing pending", sent, c.pending != nil)
	}
}

func TestKeyframeGateStopDropsThePendingRequest(t *testing.T) {
	c := &fakeClock{t: time.Unix(1000, 0)}
	sent := 0
	g := newTestGate(c, &sent)
	g.request()
	g.request()
	g.stop()
	if c.pending != nil {
		t.Fatal("the trailing request survived stop")
	}
	g.request()
	if sent != 1 {
		t.Fatalf("sent %d after stop, want 1", sent)
	}
}
