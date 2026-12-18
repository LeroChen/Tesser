// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"image"
	"image/color"

	"golang.org/x/image/vector"
)

// Detect an extended index finger above a broad, light palm with a thumb
// on the left. Padding and hotspot vary across servers. A closed or open
// grab hand must retain its original gesture.
func pointingHand(img *image.RGBA, box image.Rectangle, hot image.Point) bool {
	w, h := box.Dx(), box.Dy()
	if w < 11 || h < 13 || w*10 < 6*h || w*10 > 11*h || hot.Y > box.Min.Y+h/4 || hot.Y < box.Min.Y-3 {
		return false
	}
	at := func(x, y int) color.RGBA {
		return img.RGBAAt(img.Rect.Min.X+box.Min.X+x, img.Rect.Min.Y+box.Min.Y+y)
	}
	left, right := w, 0
	for y := h / 12; y <= h/5; y++ {
		for x := range w {
			if at(x, y).A >= 144 {
				left = min(left, x)
				right = max(right, x+1)
			}
		}
	}
	center := (left + right) / 2
	if right-left < 2 || (right-left)*10 > 4*w || center*5 < w || center*10 > 6*w ||
		hot.X < box.Min.X+left-1 || hot.X > box.Min.X+right+1 {
		return false
	}
	var white, black, solid int
	thumb, knuckles := false, false
	for y := h / 3; y < 9*h/10; y++ {
		for x := range w {
			c := at(x, y)
			if c.A < 160 {
				continue
			}
			solid++
			if c.R < 80 {
				black++
			}
			if c.R > 160 {
				white++
			}
			if x < left && x <= w/6 && y >= h*2/5 && y <= h*3/4 {
				thumb = true
			}
			if x >= 4*w/5 && y < h*3/5 {
				knuckles = true
			}
		}
	}
	return thumb && knuckles && solid*10 >= w*h*3 && white*3 >= solid && black*10 >= solid
}

// The contour is in a local 18×22 coordinate space. Map the raised index
// finger to the source position, even when the thumb is unusually wide.
func paintHand(dst, src *image.RGBA, box image.Rectangle) {
	base := src.Rect.Size()
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	sx, sy := float32(w)/float32(base.X), float32(h)/float32(base.Y)
	r := vector.NewRasterizer(w, h)
	start, end := box.Dx(), 0
	y0 := src.Rect.Min.Y + box.Min.Y + box.Dy()/6
	for col := range box.Dx() {
		if src.RGBAAt(src.Rect.Min.X+box.Min.X+col, y0).A >= 144 {
			start, end = min(start, col), max(end, col+1)
		}
	}
	finger := float32(start+end) * .5
	pt := func(x, y float32) (float32, float32) {
		if x < 6.7 {
			x = x * finger / 6.7
		} else {
			x = finger + (x-6.7)*(float32(box.Dx())-finger)/11.3
		}
		return sx * (float32(box.Min.X) + x), sy * (float32(box.Min.Y) + y*float32(box.Dy())/22)
	}
	move := func(x, y float32) { r.MoveTo(pt(x, y)) }
	line := func(x, y float32) { r.LineTo(pt(x, y)) }
	curve := func(x, y, u, v float32) {
		a, b := pt(x, y)
		c, d := pt(u, v)
		r.QuadTo(a, b, c, d)
	}
	fill := func(c color.Color) {
		r.ClosePath()
		r.Draw(dst, dst.Rect, image.NewUniform(c), image.Point{})
		r.Reset(w, h)
	}
	// Rounded outside edge and three curled fingers.
	move(4.5, 11)
	line(4.5, 2.25)
	curve(4.5, 0, 6.7, 0)
	curve(8.9, 0, 8.9, 2.25)
	line(8.9, 5.9)
	curve(10.9, 5.25, 11.95, 6.8)
	curve(14, 6.25, 15, 7.95)
	curve(18, 7.7, 18, 10.55)
	line(18, 14.2)
	curve(18, 16.6, 16.35, 19.3)
	curve(15.95, 20, 15.95, 21.25)
	curve(15.95, 22, 15.2, 22)
	line(7.45, 22)
	curve(6.7, 22, 6.65, 21.25)
	curve(6.55, 20, 5.5, 18.95)
	line(1.15, 13.85)
	curve(-1.1, 11.25, 1.05, 10.05)
	curve(2.55, 9.2, 4.5, 11)
	fill(color.Black)

	move(5.7, 13.9)
	line(5.7, 2.25)
	curve(5.7, 1.18, 6.7, 1.18)
	curve(7.7, 1.18, 7.7, 2.25)
	line(7.7, 9.4)
	curve(8.25, 10.3, 8.83, 9.4)
	line(8.83, 7.22)
	curve(10.75, 6.2, 10.86, 8.3)
	line(10.86, 10.04)
	curve(11.42, 10.93, 11.95, 10.04)
	line(11.95, 8.1)
	curve(13.9, 7.36, 13.98, 9.42)
	line(13.98, 10.83)
	curve(14.54, 11.7, 15.05, 10.83)
	line(15.05, 9.21)
	curve(16.8, 9, 16.8, 10.62)
	line(16.8, 14.2)
	curve(16.8, 16.4, 15.35, 18.7)
	curve(14.8, 19.65, 14.75, 20.8)
	line(7.8, 20.8)
	curve(7.5, 19.3, 6.45, 18.2)
	line(2.05, 13.07)
	curve(.7, 11.55, 1.65, 11.05)
	curve(2.6, 10.6, 4.25, 12.62)
	line(5.2, 13.9)
	curve(5.45, 14.15, 5.7, 13.9)
	fill(color.White)

	for _, x := range []float32{8.6, 11.45, 14.1} {
		move(x-.48, 13.5)
		curve(x, 12.65, x+.48, 13.5)
		line(x+.48, 17.35)
		curve(x, 18.2, x-.48, 17.35)
		fill(color.Black)
	}
}
