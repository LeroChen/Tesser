package media

import (
	"sync/atomic"
	"time"
)

const (
	videoClockRate     = 24000
	ntpUnixEpochOffset = 2208988800
)

type anchor struct {
	rtp uint32
	at  time.Time
}
type PresentationClock struct {
	hz     float64
	origin atomic.Pointer[anchor]
}

func NewPresentationClock(rate float64) *PresentationClock { return &PresentationClock{hz: rate} }
func (c *PresentationClock) Note(_ uint32, sec, frac, ticks uint32) {
	nanos := uint64(frac) * 1_000_000_000 >> 32
	c.origin.Store(&anchor{ticks, time.Unix(int64(sec)-ntpUnixEpochOffset, int64(nanos))})
}
func (c *PresentationClock) Synced() bool { return c.origin.Load() != nil }
func (c *PresentationClock) Deadline(tick uint32) (time.Time, bool) {
	a := c.origin.Load()
	if a == nil || c.hz <= 0 {
		return time.Time{}, false
	}
	ns := float64(int32(tick-a.rtp)) * 1e9 / c.hz
	return a.at.Add(time.Duration(ns)), true
}
