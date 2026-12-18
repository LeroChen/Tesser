package main

import (
	"github.com/egoist/mygo/ui"
	"math"

	"time"
)

var wheelLabels = []string{"标准", "快速", "舒缓"}

type wheelMotion struct {
	last        time.Time
	ticks       int
	carry, gain float64
	direction   bool
}

func (w *wheelMotion) add(dy float64, precise bool, speed string, now time.Time) {
	if dy == 0 {
		return
	}
	forward := dy > 0
	if forward != w.direction || now.Sub(w.last) > 160*time.Millisecond {
		*w = wheelMotion{gain: 1, direction: forward}
	} else if !precise {
		w.gain = min(1.8, w.gain+.2)
	}
	w.last = now
	factor := 0.62 * w.gain
	if precise {
		factor = 0.5
	}
	switch speed {
	case "快速":
		factor *= 1.5
	case "舒缓":
		factor *= .55
	}
	distance := dy*factor + w.carry
	whole := math.Trunc(distance)
	w.carry = distance - whole
	w.ticks = max(-144, min(144, w.ticks+int(whole)))
}

func (w *wheelMotion) take() int {
	n := max(-6, min(6, w.ticks))
	w.ticks -= n
	return n
}

type wheelState struct {
	wheel      wheelMotion
	wheelSpeed *ui.Signal[string]
	wheelTimer *time.Timer
	wheelEpoch uint64
}

func (d *desk) scroll(ev ui.ScrollEvent) bool {
	if d.session == nil || ev.DY == 0 {
		return false
	}
	if !d.position(ev.X, ev.Y) {
		return false
	}
	d.cancelMove()
	d.wheel.add(float64(ev.DY), ev.Precise, d.wheelSpeed.Peek(), time.Now())
	if d.wheelTimer == nil {
		d.drainWheel()
	}
	return true
}

// Flush a few edges per packet instead of one UI callback per pixel.
func (d *desk) drainWheel() {
	x, y, ok := d.remotePoint()
	if !ok || d.wheel.ticks == 0 {
		return
	}
	d.session.ScrollBurst(d.buttons, x, y, d.wheel.take())
	if d.wheel.ticks == 0 {
		return
	}
	d.wheelEpoch++
	id, post := d.wheelEpoch, d.win.Update
	d.wheelTimer = time.AfterFunc(3*time.Millisecond, func() {
		post(func() {
			if d.wheelEpoch != id || d.wheelTimer == nil {
				return
			}
			d.wheelTimer = nil
			d.drainWheel()
		})
	})
}
