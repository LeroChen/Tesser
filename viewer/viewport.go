// SPDX-License-Identifier: GPL-2.0-or-later
package viewer

import (
	"image"

	"github.com/egoist/mygo/ui"
)

// Viewport is shared by rendering, pointer hit tests and wheel events.
type Viewport struct {
	Box    ui.Rect
	Pixels image.Point
	Scale  float32
}

func (s *Session) Viewport(bounds ui.Rect) Viewport {
	rect := Fit(bounds.W, bounds.H, s.w, s.h)
	return Viewport{rect, image.Pt(s.w, s.h), rect.W / float32(max(1, s.w))}
}
func (v Viewport) Pixel(x, y float32) (int, int) {
	return ToFramebuffer(x, y, v.Box, v.Pixels.X, v.Pixels.Y)
}
func Fit(width, height float32, cols, rows int) ui.Rect {
	if min(width, height) <= 0 || min(cols, rows) <= 0 {
		return ui.Rect{}
	}
	aspect := float64(cols) / float64(rows)
	out := ui.Rect{W: width, H: height}
	if float64(width) > float64(height)*aspect {
		out.W = float32(float64(height) * aspect)
		out.X = .5 * (width - out.W)
	} else {
		out.H = float32(float64(width) / aspect)
		out.Y = .5 * (height - out.H)
	}
	// Native sizing rounds in physical pixels. Treat a sub-pixel edge
	// (including an odd width rounded for HEVC) as part of the image.
	if min(width, height) >= 96 && max(width-out.W, height-out.H) <= 2 {
		return ui.Rect{W: width, H: height}
	}
	return out
}
func ToFramebuffer(x, y float32, area ui.Rect, w, h int) (int, int) {
	if min(w, h) < 1 || min(area.W, area.H) <= 0 {
		return 0, 0
	}
	axis := func(offset, span float32, pixels int) int {
		u := max(0, min(1, float64(offset)/float64(span)))
		return min(pixels-1, int(u*float64(pixels)))
	}
	return axis(x-area.X, area.W, w), axis(y-area.Y, area.H, h)
}

func (s *Session) present(frame *image.RGBA) {
	size := frame.Bounds().Size()
	if s.Screen == nil || s.w != size.X || s.h != size.Y {
		s.Screen = ui.NewBitmap(frame)
	} else {
		s.Screen.Update(frame)
	}
	s.Shown = frame
	s.w, s.h = size.X, size.Y
	s.FrameID++
}
