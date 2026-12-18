// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"image"
	"image/color"
	"testing"
)

// Sample each triangle using the two slopes of its sides. Mirror the
// second one through the center, with either side optionally disabled.
func cornerSample(slope, disabled int) *image.RGBA {
	src := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for _, side := range []int{-1, 1} {
		for x := -3; x <= 8; x++ {
			for y := -3; y <= 8; y++ {
				if x+y < 2 || max(3*x-y, 3*y-x) > 16 {
					continue
				}
				v := uint8(255)
				if x+y >= 4 && max(3*x-y, 3*y-x) <= 12 {
					v = 0
					if side == disabled {
						v = 190
					}
				}
				src.SetRGBA(16+side*x+(side-1)/2, 16+slope*side*y+(slope*side-1)/2, color.RGBA{v, v, v, 255})
			}
		}
	}
	return src
}

func TestCornerDirections(t *testing.T) {
	hot := image.Pt(16, 16)
	for _, slope := range []int{-1, 1} {
		for _, disabled := range []int{-1, 0, 1} {
			src := cornerSample(slope, disabled)
			box, _ := pointerBounds(src)
			pair, ok := matchCorners(src, box, hot)
			if !ok || pair.slope != float64(slope) {
				t.Fatalf("missed slope %d disabled %d: %v %+v", slope, disabled, box, pair)
			}
			dst, tip := RasterCursor(src, hot, 2)
			if dst.RGBAAt(tip.X, tip.Y).A != 0 {
				t.Fatal("joined separate arrows")
			}
			for _, side := range []int{-1, 1} {
				p := dst.RGBAAt(tip.X+side*8, tip.Y+slope*side*8)
				if p.A != 255 || side == disabled && absInt(int(p.R)-190) > 1 || side != disabled && p.R != 0 {
					t.Fatalf("side %d disabled %d: got %v", side, disabled, p)
				}
			}
			src.SetRGBA(hot.X, hot.Y, color.RGBA{A: 255})
			if _, ok := matchCorners(src, box, hot); ok {
				t.Fatal("accepted connected center")
			}
		}
	}
}

func TestCursorGeometry(t *testing.T) {
	for _, tc := range []struct {
		scale     float32
		size, tip int
	}{{1.5, 48, 24}, {1.501, 48, 24}, {1.52, 49, 24}, {1.54, 49, 25}, {10, 256, 128}} {
		size, tip := CursorGeometry(image.Pt(32, 32), image.Pt(16, 16), tc.scale)
		if size != image.Pt(tc.size, tc.size) || tip != image.Pt(tc.tip, tc.tip) {
			t.Errorf("scale %v: size %v, tip %v", tc.scale, size, tip)
		}
	}
}
