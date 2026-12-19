// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"image"
	"math"
	"time"

	"github.com/LeroChen/Tesser/internal/win32"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type pointerState struct {
	x, y         float32
	buttons      uint16
	positioned   bool
	hasCursor    *ui.Signal[bool]
	nativeCursor win32.Cursor
	fallback     cursorBitmap
	moveTimer    *time.Timer
	lastMove     time.Time
}

type cursorBitmap struct {
	source         *image.RGBA
	hot, size, tip image.Point
	image          *ui.Bitmap
}

func (d *desk) remote() {
	d.sessionUI = ui.Current()
	cursor := func() s.CursorShape {
		if !d.hasCursor.Get() {
			return s.CursorDefault
		}
		return s.CursorNone
	}
	surface := ui.Box().Style(s.Background(s.Hex("#070d19")), s.Cursor(cursor), s.MinHeight(0), s.Grow(1), s.Width(s.Percent(100)))
	d.canvas = surface
	surface.Draw(d.paint).OnScroll(d.scroll).OnPointer(d.pointer)
	surface.OnPointerMove(d.hoverRemote).OnHover(func(inside bool) {
		if !inside {
			d.clearPosition()
		}
	})
	d.bindFileDrop(surface)
	d.overlays()
}
func (d *desk) hoverRemote(x, y float32) {
	if d.buttons == 0 && d.trackEdge(x, y, d.canvas.Bounds().W) {
		d.clearPosition()
		return
	}
	if d.session != nil && d.position(x, y) {
		d.move()
	}
}
func (d *desk) paint(p *ui.Painter, area ui.Rect) {
	active := d.session
	if active == nil || active.Screen == nil {
		return
	}
	view := active.Viewport(area)
	if view.Scale <= 0 {
		return
	}
	dst := view.Box
	dst.X += area.X
	dst.Y += area.Y
	p.Image(active.Screen, dst, ui.FillBox)
	if active.FrameID != d.drawnFrame && d.showStats.Peek() {
		d.draws++
		d.drawnFrame = active.FrameID
	}
	if !d.hasCursor.Peek() || active.CursorPixels == nil {
		return
	}
	// Snap the fallback to device pixels, matching the native cursor.
	dpi := p.Scale()
	if dpi <= 0 {
		return
	}
	k := dpi * d.pointerScale(view.Scale)
	c := &d.fallback
	size, tip := win32.CursorGeometry(active.CursorPixels.Rect.Size(), active.Hotspot, k)
	if c.source != active.CursorPixels || c.hot != active.Hotspot || c.size != size || c.tip != tip {
		pixels, tip := win32.RasterCursor(active.CursorPixels, active.Hotspot, k)
		*c = cursorBitmap{source: active.CursorPixels, hot: active.Hotspot, size: size, tip: tip, image: ui.NewBitmap(pixels)}
	}
	w, h := c.image.Size()
	origin := func(pos float32, tip int) float32 {
		return (float32(math.Round(float64(pos*dpi))) - float32(tip)) / dpi
	}
	box := ui.Rect{X: origin(area.X+d.x, c.tip.X), Y: origin(area.Y+d.y, c.tip.Y), W: float32(w) / dpi, H: float32(h) / dpi}
	p.Image(c.image, box, ui.FillBox)
}
func (d *desk) pointerScale(viewScale float32) float32 {
	return viewScale * float32(d.session.CursorDensity(d.density))
}

// Windows moves its cursor independently of desktop frames. Only the
// software fallback requires a repaint for pointer motion.
func (d *desk) syncCursor(viewScale float32) {
	v := d.session
	software := false
	if d.positioned && v != nil && v.CursorPixels != nil && d.canvas.Valid() {
		software = !d.nativeCursor.Show(d.hwnd, v.CursorPixels, v.Hotspot, d.pointerScale(viewScale))
	} else {
		d.nativeCursor.Hide()
	}
	wasSoftware := d.hasCursor.Peek()
	d.hasCursor.Set(software)
	if (software || wasSoftware) && d.canvas.Valid() {
		d.canvas.Repaint()
	}
}
func (d *desk) clearPosition() {
	d.positioned = false
	d.cancelMove()
	d.syncCursor(0)
}

// Ignore letterbox input, except while finishing a drag that began
// inside the remote image. Its final point is clamped to the last pixel.
func (d *desk) position(x, y float32) bool {
	view := d.session.Viewport(d.canvas.Bounds())
	b := view.Box
	inside := x >= b.X && y >= b.Y && x < b.X+b.W && y < b.Y+b.H
	if !inside && d.buttons == 0 {
		d.clearPosition()
		return false
	}
	d.x, d.y = x, y
	d.positioned = inside
	d.syncCursor(view.Scale)
	return true
}

func (d *desk) cancelMove() {
	if d.moveTimer != nil {
		d.moveTimer.Stop()
		d.moveTimer = nil
	}
}

// Send the first move immediately. Subsequent moves share one pending
// position, so a fast mouse can't fill the network queue. Clicks carry
// their own position and always supersede a scheduled move.
func (d *desk) move() {
	const interval = 8 * time.Millisecond
	delay := interval - time.Since(d.lastMove)
	if delay <= 0 || d.win == nil {
		d.lastMove = time.Now()
		d.sendPosition()
		return
	}
	if d.moveTimer != nil {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		d.win.Update(func() {
			if d.moveTimer != timer {
				return
			}
			d.moveTimer = nil
			d.lastMove = time.Now()
			d.sendPosition()
		})
	})
	d.moveTimer = timer
}
func (d *desk) remotePoint() (int, int, bool) {
	if d.session != nil && d.canvas.Valid() {
		view := d.session.Viewport(d.canvas.Bounds())
		if view.Scale > 0 {
			x, y := view.Pixel(d.x, d.y)
			return x, y, true
		}
	}
	return 0, 0, false
}
func (d *desk) sendPosition() {
	d.cancelMove()
	if x, y, ok := d.remotePoint(); ok {
		d.session.Pointer(d.buttons, x, y)
	}
}
func (d *desk) pointer(ev ui.PointerEvent) {
	if d.session == nil {
		return
	}
	switch ev.Kind {
	case ui.PointerCancel:
		if d.buttons == 0 {
			return
		}
		d.buttons = 0
		d.clearPosition()
	case ui.PointerMove:
		if d.position(ev.X, ev.Y) {
			d.move()
		}
		return
	case ui.PointerPress, ui.PointerRelease:
		if ev.Button < 0 || ev.Button > 2 {
			return
		}
		bit := [...]uint16{1, 4, 2}[ev.Button]
		if ev.Kind == ui.PointerRelease && d.buttons&bit == 0 {
			return
		}
		if !d.position(ev.X, ev.Y) {
			return
		}
		if ev.Kind == ui.PointerRelease {
			d.buttons &^= bit
		} else {
			d.buttons |= bit
			d.interruptCopy()
			// A new mouse selection supersedes an unfinished native copy
			// whose Windows generation has already changed.
			if !d.clip.explicit && !d.clip.expires.IsZero() && d.clip.seq != d.localClipboard.sequence() {
				d.resetCopy()
			}
		}
	default:
		return
	}
	d.sendPosition()
}
