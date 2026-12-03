package sfu

import "time"

// Without simulcast every viewer gets the one encoding the publisher sends. When some viewers sit
// behind a link too slow for it, the server either floods that link, which makes their picture and
// sound break up and ends in reconnects, or asks the publisher to send less, which everyone
// sees. It does the second: from the loss viewers report on each forwarded video track it sets a
// cap and sends it to the publisher's browser as REMB. A shared screen is sent with
// degradationPreference maintain-resolution, so a lower cap costs frames per second and the text
// stays sharp.
const (
	rateTick      = time.Second
	rateViewerTTL = 3 * time.Second // a viewer's loss counts this long after its last report
	rateLossHigh  = 0.10            // worst viewer loss above which the cap comes down
	rateLossHeavy = 0.30            // and comes down harder
	rateLossLow   = 0.02            // below which it goes back up
	rateCut       = 0.85
	rateCutHeavy  = 0.82 // applied on top of rateCut: about 0.7 in all
	rateRaise     = 1.08

	screenFloor = 300_000
	cameraFloor = 100_000
	cameraCap   = 350_000 // web/src/lib/media.ts CAMERA_MAX_KBPS
	rembAudio   = 64_000  // room left for the publisher's microphone in the REMB total
)

type viewerLoss struct {
	loss float64
	at   time.Time
}

// rateControl decides the cap of one published video track. Not safe for concurrent use.
type rateControl struct {
	cap, floor float64
	target     float64
	viewers    map[string]viewerLoss
}

func newRateControl(cap, floor float64) *rateControl {
	return &rateControl{cap: cap, floor: floor, target: cap, viewers: map[string]viewerLoss{}}
}

// note records the fraction a viewer lost of this track since its previous report.
func (c *rateControl) note(viewer string, loss float64, now time.Time) {
	c.viewers[viewer] = viewerLoss{loss, now}
}

func (c *rateControl) limited() bool { return c.target < c.cap }

// step moves the cap by the worst loss among viewers who reported recently. incoming is the rate
// the publisher sends now, in bits a second (0 when unknown). send says whether to tell the
// browser: on every step while the track is limited, and once more when the cap is lifted.
func (c *rateControl) step(now time.Time, incoming float64) (target float64, send bool) {
	worst := 0.0
	for id, v := range c.viewers {
		if now.Sub(v.at) > rateViewerTTL {
			delete(c.viewers, id)
			continue
		}
		worst = max(worst, v.loss)
	}
	was := c.limited()
	switch {
	case worst >= rateLossHigh:
		base := c.target
		if incoming > 0 {
			base = min(base, incoming)
		}
		c.target = base * rateCut
		if worst >= rateLossHeavy {
			c.target *= rateCutHeavy
		}
	case worst < rateLossLow && was:
		c.target *= rateRaise
	}
	c.target = min(c.cap, max(c.floor, c.target))
	return c.target, was || c.limited()
}

// rembTotal is the REMB value for a publisher: REMB caps the whole connection, so it carries the
// cap of every published video track plus room for audio.
func rembTotal(videoCaps []float64) float64 {
	total := float64(rembAudio)
	for _, v := range videoCaps {
		total += v
	}
	return total
}
