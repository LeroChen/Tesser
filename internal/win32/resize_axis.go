// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"image"
	"image/color"
	"math"
)

// macOS uses both short frame arrows and a divider with a perpendicular
// bar through the shaft. Their outlines can be almost square. Locate the
// dark core before considering aspect ratios or diagonal corner tests.
func paintAxisResize(dst, src *image.RGBA, box image.Rectangle, hot image.Point) bool {
	if min(box.Dx(), box.Dy()) < 7 || max(box.Dx(), box.Dy()) < 12 {
		return false
	}
	ink := func(x, y int) bool {
		p := src.RGBAAt(x+src.Rect.Min.X, y+src.Rect.Min.Y)
		return int(p.A)-int(p.R) >= 120
	}
	var core image.Rectangle
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if ink(x, y) {
				core = core.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if core.Empty() || !ink((core.Min.X+core.Max.X)/2, (core.Min.Y+core.Max.Y)/2) {
		return false
	}
	cx, cy := float64(core.Min.X+core.Max.X)/2, float64(core.Min.Y+core.Max.Y)/2
	if math.Abs(float64(hot.X)-cx) > 2 || math.Abs(float64(hot.Y)-cy) > 2 {
		return false
	}
	// Compare the entire core, including the spaces between the bar and
	// both heads. A plus, an I-beam and a disconnected pair must not match.
axis:
	for _, vertical := range []bool{false, true} {
		width, height := core.Dx(), core.Dy()
		if vertical {
			width, height = height, width
		}
		if width < 10 || height*3 < width || height > width+1 {
			continue
		}
		bar := height*4 >= width*3
		tip := 6.0
		if bar {
			tip = 7
		}
		unit := float64(width) / (2 * tip)
		var mismatch, area int
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				u, v := math.Abs(float64(x)+.5-cx)/unit, math.Abs(float64(y)+.5-cy)/unit
				if vertical {
					u, v = v, u
				}
				head := u >= tip-3 && u+v <= tip
				shaft := u < tip-3 && v < 1
				divider := bar && u < 1 && v < 7
				expected := head || shaft || divider
				if expected {
					area++
				}
				if ink(x, y) != expected {
					if shaft && v < .6 {
						continue axis
					}
					mismatch++
				}
			}
		}
		if area == 0 || mismatch*100 > area*22 {
			continue
		}
		drawAxisResize(dst, src.Rect.Size(), cx, cy, unit, vertical, bar)
		return true
	}
	return false
}

// Build the outline and fill directly on the device grid. Snap straight
// strokes to whole pixels, leaving vector antialiasing only on the slopes.
func drawAxisResize(dst *image.RGBA, size image.Point, cx, cy, unit float64, vertical, bar bool) {
	sx, sy := float64(dst.Rect.Dx())/float64(size.X), float64(dst.Rect.Dy())/float64(size.Y)
	cx, cy = cx*sx, cy*sy
	unit *= min(sx, sy)
	half := max(1, math.Round(unit*2)) / 2
	snap := func(v float64) float64 { return math.Round(v-half) + half }
	cx, cy = snap(cx), snap(cy)
	tip := 6.0
	if bar {
		tip = 7
	}
	paint := func(c color.Color, border float64) {
		shaft := half + border
		base := math.Round((tip-3)*unit-half) + half - border
		end := math.Round(tip*unit-half) + half + 1.5*border
		wing := end - base
		polygon := func(xy ...float64) {
			points := make([]float32, len(xy))
			for i := 0; i < len(xy); i += 2 {
				x, y := xy[i], xy[i+1]
				if vertical {
					x, y = y, x
				}
				points[i], points[i+1] = float32(cx+x), float32(cy+y)
			}
			paintOutline(dst, dst.Rect.Size(), c, points...)
		}
		polygon(-end, 0, -base, -wing, -base, -shaft, base, -shaft, base, -wing, end, 0, base, wing, base, shaft, -base, shaft, -base, wing)
		if bar {
			length := math.Round(7*unit-half) + half + border
			polygon(-shaft, -length, shaft, -length, shaft, length, -shaft, length)
		}
	}
	paint(color.White, max(1, math.Floor(unit)))
	paint(color.Black, 0)
}
