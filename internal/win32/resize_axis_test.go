// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"image"
	"image/color"
	"testing"
)

// Draw independent low-resolution masks with a one-pixel halo, offset
// within a larger canvas. The two cursors have similar outer bounds.
func shortArrow(vertical, bar bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	var pixels []image.Point
	for y := -7; y < 7; y++ {
		for x := -7; x < 7; x++ {
			u, v := max(x, -1-x), max(y, -1-y)
			if vertical {
				u, v = v, u
			}
			tip := 6
			if bar {
				tip = 7
			}
			if v == 0 && u < tip || u >= tip-3 && u+v < tip || bar && u == 0 {
				p := image.Pt(x+15, y+16)
				pixels = append(pixels, p)
				for i := -1; i <= 1; i++ {
					for j := -1; j <= 1; j++ {
						img.Set(p.X+i, p.Y+j, color.White)
					}
				}
			}
		}
	}
	for _, p := range pixels {
		img.Set(p.X, p.Y, color.Black)
	}
	return img
}

func TestShortResizeCursors(t *testing.T) {
	hot := image.Pt(15, 16)
	for _, vertical := range []bool{false, true} {
		for _, bar := range []bool{false, true} {
			src := shortArrow(vertical, bar)
			box, _ := pointerBounds(src)
			if !paintAxisResize(image.NewRGBA(src.Rect), src, box, hot) {
				t.Fatalf("vertical=%t bar=%t", vertical, bar)
			}
			for _, scale := range []float32{.75, 1, 1.25, 1.5, 2, 3} {
				dst, tip := RasterCursor(src, hot, scale)
				if tip != image.Pt(int(15*scale+.5), int(16*scale+.5)) {
					t.Fatal("hotspot moved", tip)
				}
				if scale == 1 && src != dst {
					t.Fatal("native bitmap changed")
				}
				at := func(delta int) color.RGBA {
					x, y := tip.X, tip.Y
					if vertical {
						x += delta
					} else {
						y += delta
					}
					return dst.RGBAAt(x, y)
				}
				if p := at(0); p.A != 255 || p.R != 0 {
					t.Fatal("shaft lost contrast", scale, p)
				}
				if p := at(int(5 * scale)); (p.A == 255 && p.R == 0) != bar {
					t.Fatal("wrong divider", scale, p)
				}
			}
			src.SetRGBA(15, 16, color.RGBA{})
			if paintAxisResize(image.NewRGBA(src.Rect), src, box, hot) {
				t.Fatal("filled center hole")
			}
		}
	}
}
