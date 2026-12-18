// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"image"
	"image/color"
	"math"
)

// Frame corners have two detached triangles. macOS dims a direction
// that is unavailable. Match both silhouettes before replacing any pixels.
type cornerArrows struct {
	slope float64
	tone  [2]uint8
}

func matchCorners(src *image.RGBA, box image.Rectangle, hot image.Point) (cornerArrows, bool) {
	w, h := box.Dx(), box.Dy()
	if min(w, h) < 12 || absInt(w-h) > 2 || absInt(box.Min.X+box.Max.X-2*hot.X) > 3 || absInt(box.Min.Y+box.Max.Y-2*hot.Y) > 3 {
		return cornerArrows{}, false
	}
	if src.RGBAAt(src.Rect.Min.X+hot.X, src.Rect.Min.Y+hot.Y).A > 96 {
		return cornerArrows{}, false
	}
	// Look along both diagonals. The space between the arrowheads is
	// transparent and the colored interior on each side has a white rim.
	for _, slope := range []float64{1, -1} {
		pair := cornerArrows{slope: slope, tone: [2]uint8{255, 255}}
		var mismatch, opaque, rim int
		for y := range h {
			for x := range w {
				p := src.RGBAAt(src.Rect.Min.X+x+box.Min.X, src.Rect.Min.Y+y+box.Min.Y)
				dx := (float64(x)+.5)/float64(w) - .5
				dy := slope * ((float64(y)+.5)/float64(h) - .5)
				// Distances in the diagonal coordinate system, in units of
				// the bounding square. The heads are twice as long as a half-base.
				u, v := math.Abs(dx+dy)/math.Sqrt2, math.Abs(dx-dy)/math.Sqrt2
				inside := u >= .11 && u+2*v <= .73
				if p.A >= 144 {
					opaque++
					if int(p.R)*5 > int(p.A)*4 {
						rim++
					}
				}
				if inside != (p.A >= 144) {
					mismatch++
				}
				if p.A >= 215 && u >= .21 && u+2*v < .57 {
					side := 0
					if dx+dy > 0 {
						side = 1
					}
					tone := uint8(int(p.R) * 255 / int(p.A))
					pair.tone[side] = min(pair.tone[side], tone)
				}
			}
		}
		if rim*8 < opaque || mismatch*3 > opaque || min(pair.tone[0], pair.tone[1]) > 72 || max(pair.tone[0], pair.tone[1]) > 225 {
			continue
		}
		return pair, true
	}
	return cornerArrows{}, false
}

func (a cornerArrows) paint(dst *image.RGBA, size image.Point, box image.Rectangle) {
	cx, cy := float64(box.Min.X+box.Max.X)/2, float64(box.Min.Y+box.Max.Y)/2
	unit := float64(box.Dx()+box.Dy()) / (2 * math.Sqrt2)
	for i, direction := range []float64{-1, 1} {
		side := direction * unit
		triangle := func(c color.Color, tip, base, wing float64) {
			paintOutline(dst, size, c,
				float32(cx+side*tip), float32(cy+a.slope*side*tip),
				float32(cx+side*(base+wing)), float32(cy+a.slope*side*(base-wing)),
				float32(cx+side*(base-wing)), float32(cy+a.slope*side*(base+wing)))
		}
		triangle(color.White, .73, .11, .31)
		triangle(color.Gray{Y: a.tone[i]}, .59, .185, .2025)
	}
}
