// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"image"
	"image/color"
	"math"
)

// A resize arrow is two nested silhouettes. Fit both to the received
// artwork in a coordinate system along its shaft. Do not depend on a
// particular server's cursor IDs, padding, colors or point size.
type arrowProfile struct {
	// Distances from the center along and perpendicular to the shaft.
	tip, base   float64
	wing, shaft float64
}

type arrowAxis struct {
	x, y, cos, sin float64
}

func resizeAxis(box image.Rectangle, hot image.Point, src *image.RGBA) (arrowAxis, bool) {
	w, h := box.Dx(), box.Dy()
	a := arrowAxis{x: float64(box.Min.X+box.Max.X) / 2, y: float64(box.Min.Y+box.Max.Y) / 2}
	if min(w, h) < 5 || max(w, h) < 12 || math.Abs(float64(hot.X)-a.x) > 2 || math.Abs(float64(hot.Y)-a.y) > 2 {
		return a, false
	}
	switch {
	case w*2 >= h*3:
		a.cos = 1
	case h*2 >= w*3:
		a.sin = 1
	default:
		// Check both ends of the diagonal. Rounded tips may leave the
		// extreme corner transparent.
		tip := func(x, y, dx, dy int) bool {
			x += src.Rect.Min.X
			y += src.Rect.Min.Y
			return max(src.RGBAAt(x, y).A, src.RGBAAt(x+dx, y).A, src.RGBAAt(x, y+dy).A) >= 144
		}
		left, top, right, bottom := box.Min.X, box.Min.Y, box.Max.X-1, box.Max.Y-1
		falling := tip(left, top, 1, 1) && tip(right, bottom, -1, -1)
		rising := tip(left, bottom, 1, -1) && tip(right, top, -1, 1)
		if falling == rising {
			return a, false
		}
		a.cos, a.sin = math.Sqrt2/2, math.Sqrt2/2
		if rising {
			a.sin = -a.sin
		}
	}
	return a, true
}

func (a arrowAxis) project(x, y int) (float64, float64) {
	dx, dy := float64(x)+.5-a.x, float64(y)+.5-a.y
	return math.Abs(dx*a.cos + dy*a.sin), math.Abs(dy*a.cos - dx*a.sin)
}

func (a arrowAxis) fit(src *image.RGBA, box image.Rectangle, coverage func(color.RGBA) uint8) (arrowProfile, bool) {
	var p arrowProfile
	// A vertical slice through a diagonal shaft is sqrt(2) times as
	// long as its true width. Integrate antialiased coverage in the
	// center slice, then project the width onto the normal.
	step := max(a.cos, math.Abs(a.sin))
	// Account for partially covered tips outside the opaque bounds.
	box = box.Inset(-1).Intersect(image.Rectangle{Max: src.Rect.Size()})
	var area float64
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			v := coverage(src.RGBAAt(src.Rect.Min.X+x, src.Rect.Min.Y+y))
			u, d := a.project(x, y)
			if v >= 48 { // Disregard faint drop shadows.
				area += float64(v) / 255
			}
			if (a.cos != 0 && x == int(a.x) || a.cos == 0 && y == int(a.y)) && u < 3 {
				p.shaft += step * float64(v) / (2 * 255)
			}
			if v >= 128 {
				p.tip = max(p.tip, u+.5/step)
				p.wing = max(p.wing, d+.5/step)
			}
		}
	}
	if p.shaft < .28 || p.wing < p.shaft+1 || p.tip < 1.6*p.wing {
		return p, false
	}
	p.base = p.tip
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			u, d := a.project(x, y)
			v := coverage(src.RGBAAt(src.Rect.Min.X+x, src.Rect.Min.Y+y))
			if d > p.shaft+.4 && v >= 128 {
				p.base = min(p.base, u-.5*step)
			}
			if u < p.tip*.4 && d <= .5 && v < 80 {
				return p, false
			}
		}
	}
	// Preserve the measured area of both heads. Antialiasing at a tip
	// can move the last fully covered pixel by a whole source pixel.
	headArea := area/2 - 2*p.shaft*p.base
	length := p.tip - p.base
	if headArea <= 0 || length <= 0 {
		return p, false
	}
	ratio := math.Sqrt(headArea / (length * p.wing))
	if ratio < .78 || ratio > 1.25 {
		return p, false
	}
	if step < 1 && math.Abs(length-p.wing) <= 1.1 {
		p.wing = length
		ratio = math.Sqrt(headArea) / length
	}
	length *= ratio
	p.tip = p.base + length
	p.wing *= ratio
	return p, p.base >= p.tip*.32 && length >= p.wing*.65 && length <= p.wing*1.6
}

func (a arrowAxis) paint(dst *image.RGBA, size image.Point, p arrowProfile, c color.Color) {
	t, b, w, s := p.tip, p.base, p.wing, p.shaft
	xy := [...]float64{-t, 0, -b, -w, -b, -s, b, -s, b, -w, t, 0, b, w, b, s, -b, s, -b, w}
	var path [len(xy)]float32
	for i := 0; i < len(xy); i += 2 {
		path[i] = float32(a.x + xy[i]*a.cos - xy[i+1]*a.sin)
		path[i+1] = float32(a.y + xy[i]*a.sin + xy[i+1]*a.cos)
	}
	paintOutline(dst, size, c, path[:]...)
}

func paintResize(dst, src *image.RGBA, box image.Rectangle, hot image.Point) bool {
	a, ok := resizeAxis(box, hot, src)
	if !ok {
		return false
	}
	outer, ok := a.fit(src, box, func(p color.RGBA) byte { return p.A })
	if !ok {
		return false
	}
	center := src.RGBAAt(src.Rect.Min.X+int(a.x), src.Rect.Min.Y+int(a.y))
	light := center.R > center.A/2
	inner, ok := a.fit(src, box, func(p color.RGBA) byte {
		if light {
			return p.R
		}
		return p.A - p.R
	})
	if !ok || inner.base <= outer.base || inner.wing >= outer.wing || inner.shaft >= outer.shaft || inner.tip >= outer.tip {
		return false
	}
	bg, fg := color.White, color.Black
	if light {
		bg, fg = fg, bg
	}
	size := src.Rect.Size()
	paint := func(img *image.RGBA) {
		a.paint(img, size, outer, bg)
		a.paint(img, size, inner, fg)
	}
	// Require both outlines to match the original at native resolution.
	// Split dividers, grab handles and custom symbols keep their own pixels.
	check := image.NewRGBA(image.Rectangle{Max: size})
	paint(check)
	var difference, weight int
	for y := range size.Y {
		for x := range size.X {
			p, q := src.RGBAAt(x+src.Rect.Min.X, y+src.Rect.Min.Y), check.RGBAAt(x, y)
			difference += int(math.Abs(float64(p.A)-float64(q.A)) + math.Abs(float64(p.R)-float64(q.R)))
			weight += int(p.A)
		}
	}
	// Allow for quantization of the two antialiased layers.
	const maxErrorPercent = 35
	if difference*100 > weight*maxErrorPercent {
		return false
	}
	paint(dst)
	return true
}
