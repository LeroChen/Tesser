package media

import "time"

const (
	rateMin          = 200
	rateMax          = 60000
	rateStart        = 8000
	rateStep         = 50
	rateGain         = 1.05
	rateCut          = .75
	rateStartupUntil = 5 * time.Second
)

type rateControl struct {
	max, target, decodeCap     int
	first, lastAt, freezeUntil time.Time
	lastBytes, lastMissing     uint64
	delay                      float64
}

func newRateControl(limit int) *rateControl {
	if limit <= 0 {
		limit = rateMax
	}
	limit = min(rateMax, max(limit, rateMin))
	return &rateControl{max: limit, target: min(limit, rateStart)}
}
func (r *rateControl) setDecodeCap(rate int) {
	r.decodeCap = 0
	if rate > 0 {
		r.decodeCap = max(rateMin, rate)
	}
}
func (r *rateControl) effective() int {
	if r.decodeCap > 0 && r.decodeCap < r.target {
		return r.decodeCap
	}
	return r.target
}
func (r *rateControl) SetInitial(kbps int) {
	if kbps > 0 {
		r.target = min(r.max, max(rateMin, kbps))
		r.freezeUntil = time.Time{}
	}
}
func (r *rateControl) step(now time.Time, octets, lost uint64, delay float64) int {
	interval := now.Sub(r.lastAt)
	if r.lastAt.IsZero() {
		r.first = now
	} else if interval < time.Second {
		return r.effective()
	} else if lost > r.lastMissing || delay-r.delay > .05 {
		r.target = max(rateMin, int(float64(r.target)*rateCut))
		r.freezeUntil = now.Add(2 * time.Second)
	} else if delay <= .05 && !now.Before(r.freezeUntil) && octets > r.lastBytes {
		kbps := float64(octets-r.lastBytes) / interval.Seconds() / 125
		if kbps >= float64(r.target)*.7 {
			step := int(float64(r.target)*rateGain) + rateStep
			if now.Sub(r.first) < rateStartupUntil {
				step = r.target*5/4 + 2*rateStep
			}
			r.target = min(r.max, step)
		}
	}
	r.lastAt, r.lastBytes, r.lastMissing, r.delay = now, octets, lost, delay
	return r.effective()
}
