// SPDX-License-Identifier: GPL-2.0-or-later
package viewer

import "image"

func (s *Session) ARDDisplayScale(w, h, density int) {
	s.post(func() {
		s.layoutSize, s.layoutDensity = image.Pt(w, h), density
	})
}

// CursorDensity is the number of framebuffer pixels per cursor unit.
// A layout may arrive before or after its first video frame.
func (s *Session) CursorDensity(requested int) int {
	if !s.CursorInPoints {
		return 1
	}
	if s.layoutSize == image.Pt(s.w, s.h) && s.layoutDensity > 0 {
		return s.layoutDensity
	}
	return min(2, max(1, requested))
}

func (s *Session) ARDCursor(img *image.RGBA, hotspot image.Point) {
	s.setCursor(img, hotspot, true)
}

func (s *Session) Cursor(img *image.RGBA, hotspot image.Point) {
	s.setCursor(img, hotspot, false)
}

func (s *Session) setCursor(img *image.RGBA, hotspot image.Point, inPoints bool) {
	// A transparent or missing shape must not suppress the local arrow.
	if img == nil || blank(img) {
		img, hotspot, inPoints = nil, image.Point{}, false
	}
	s.post(func() {
		s.CursorPixels, s.Hotspot, s.CursorInPoints = img, hotspot, inPoints
	})
}

// Scan visible pixels only. A subimage may share opaque padding
// with another shape in the backing allocation.
func blank(img *image.RGBA) bool {
	size := img.Rect.Size()
	for row := range size.Y {
		line := img.Pix[row*img.Stride:][:size.X*4]
		for col := range size.X {
			if line[4*col+3] > 0 {
				return false
			}
		}
	}
	return true
}
