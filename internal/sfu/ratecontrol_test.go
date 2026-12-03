package sfu

import (
	"testing"
	"time"
)

func TestRateControlLeavesAHealthyTrackAlone(t *testing.T) {
	c := newRateControl(1_200_000, 300_000)
	now := time.Unix(1000, 0)
	c.note("a", 0.01, now)
	c.note("b", 0, now)
	if _, send := c.step(now, 900_000); send {
		t.Fatal("a cap sent while every viewer is fine")
	}
	if c.limited() {
		t.Fatal("limited without loss")
	}
}

// One viewer losing packets brings the track down from what the publisher actually sends, not
// from the configured cap it may be far below.
func TestRateControlCutsFromTheMeasuredRate(t *testing.T) {
	c := newRateControl(1_200_000, 300_000)
	now := time.Unix(1000, 0)
	c.note("a", 0, now)
	c.note("office", 0.15, now)
	got, send := c.step(now, 800_000)
	if !send || got != 800_000*rateCut {
		t.Fatalf("step = %v, %v; want %v sent", got, send, 800_000*rateCut)
	}
	c.note("office", 0.5, now)
	got, _ = c.step(now, 700_000)
	if want := 800_000 * rateCut * rateCut * rateCutHeavy; got != want { // from the lowered target
		t.Fatalf("heavy loss: %v, want %v", got, want)
	}
}

func TestRateControlStopsAtTheFloor(t *testing.T) {
	c := newRateControl(1_200_000, 300_000)
	now := time.Unix(1000, 0)
	var got float64
	for range 30 {
		c.note("office", 0.6, now)
		got, _ = c.step(now, 1_000_000)
		now = now.Add(time.Second)
	}
	if got != 300_000 {
		t.Fatalf("target %v after long loss, want the floor", got)
	}
}

// Once the loss is gone the cap rises step by step, and the last message lifts it to the full cap
// so the publisher is not left limited.
func TestRateControlRecoversAndLiftsTheCap(t *testing.T) {
	c := newRateControl(1_200_000, 300_000)
	now := time.Unix(1000, 0)
	c.note("office", 0.5, now)
	c.step(now, 1_200_000)
	steps, sends := 0, 0
	var got float64
	for c.limited() && steps < 100 {
		now = now.Add(time.Second)
		c.note("office", 0, now)
		var send bool
		got, send = c.step(now, 1_000_000)
		if send {
			sends++
		}
		steps++
	}
	if c.limited() || got != 1_200_000 {
		t.Fatalf("still limited at %v after %d steps", got, steps)
	}
	if sends != steps {
		t.Fatalf("sent %d of %d steps; every step while limited, and the lift, must be sent", sends, steps)
	}
	if _, send := c.step(now.Add(time.Second), 1_000_000); send {
		t.Fatal("kept sending after the cap was lifted")
	}
}

func TestRateControlHoldsInTheMiddleBand(t *testing.T) {
	c := newRateControl(1_200_000, 300_000)
	now := time.Unix(1000, 0)
	c.note("office", 0.2, now)
	first, _ := c.step(now, 1_000_000)
	c.note("office", (rateLossLow+rateLossHigh)/2, now)
	got, send := c.step(now, 1_000_000)
	if got != first || !send {
		t.Fatalf("middle band: %v (sent %v), want held at %v and still sent", got, send, first)
	}
}

// A viewer who left stops reporting; its old loss must not hold the track down.
func TestRateControlForgetsSilentViewers(t *testing.T) {
	c := newRateControl(1_200_000, 300_000)
	now := time.Unix(1000, 0)
	c.note("gone", 0.9, now)
	now = now.Add(rateViewerTTL + time.Second)
	c.note("a", 0, now)
	if _, send := c.step(now, 1_000_000); send {
		t.Fatal("a viewer silent for longer than the TTL still counted")
	}
}

func TestREMBTotalAddsAudioAndUnlimitedKinds(t *testing.T) {
	if got := rembTotal([]float64{500_000, 350_000}); got != 500_000+350_000+rembAudio {
		t.Fatalf("total %v", got)
	}
}
