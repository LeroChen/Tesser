// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"golang.org/x/image/draw"
)

// Integrate an analytic cursor into low-resolution pixels independently
// of the renderer. Vary the padding, stroke placement and sampling phase.
func dividerSample(width int, vertical bool, shift float64) (*image.RGBA, image.Point) {
	buf := image.NewRGBA(image.Rect(0, 0, 58, 56))
	img := buf.SubImage(image.Rect(3, 4, 51, 52)).(*image.RGBA)
	hot := image.Pt(23, 22)
	const samples = 8
	for y := range 48 {
		for x := range 48 {
			var light, alpha int
			for i := range samples {
				for j := range samples {
					u := float64(x-hot.X) + (float64(i)+.5)/samples - shift
					v := float64(y-hot.Y) + (float64(j)+.5)/samples
					if vertical {
						u, v = v, u
					}
					u, v = math.Abs(u)*24/float64(width), math.Abs(v)*24/float64(width)
					switch {
					case u <= 1 && v <= 7 || u >= 6 && u+2*v <= 12:
						alpha += 255
					case u <= 2 && v <= 8 || u >= 5 && u+2*v <= 14:
						alpha += 255
						light += 255
					case u <= 3 && v <= 9 || u >= 4 && u+2*v <= 16:
						alpha += 40
					}
				}
			}
			c := uint8(light / (samples * samples))
			img.SetRGBA(x+3, y+4, color.RGBA{c, c, c, uint8(alpha / (samples * samples))})
		}
	}
	return img, hot
}

func TestSplitDivider(t *testing.T) {
	for _, width := range []int{14, 16, 18, 20, 22, 24, 28, 36} {
		for _, vertical := range []bool{false, true} {
			for _, shift := range []float64{-.25, 0, .375} {
				src, hot := dividerSample(width, vertical, shift)
				box, mono := pointerBounds(src)
				divider, ok := matchSplitDivider(src, box, hot)
				if !ok || !mono || divider.vertical != vertical {
					t.Errorf("missed width %d vertical %t offset %.3f: bounds %v", width, vertical, shift, box)
					continue
				}
				for _, scale := range []float32{.5, .75, 1, 1.25, 1.5, 1.75, 2, 3} {
					dst, tip := RasterCursor(src, hot, scale)
					want := image.Pt(int(23*scale+.5), int(22*scale+.5))
					if tip != want {
						t.Fatal("hotspot", tip, want)
					}
					// The center scan must have three dark runs separated by two
					// gaps. Both edges of the bar should be fully opaque device pixels.
					x, y := tip.X, tip.Y
					if vertical {
						x, y = y, x
					}
					runs := 0
					dark := false
					for i := range dst.Rect.Dx() {
						p := dst.RGBAAt(i, y)
						if vertical {
							p = dst.RGBAAt(y, i)
						}
						black := int(p.A)-int(p.R) > 100
						if black && !dark {
							runs++
						}
						if i == x && !black {
							t.Errorf("bar missed click %.2f %d vertical %t offset %.3f", scale, width, vertical, shift)
						}
						if black && runs == 2 && (p.A != 255 || p.R != 0) {
							t.Fatal("soft bar", p)
						}
						dark = black
					}
					if runs != 3 {
						t.Errorf("%d runs width %d at %.2f vertical %t offset %.3f center %d", runs, width, scale, vertical, shift, x)
					}
				}
			}
		}
	}
}

func TestSplitDividerExclusions(t *testing.T) {
	src, hot := dividerSample(24, false, 0)
	box, _ := pointerBounds(src)
	if _, ok := matchSplitDivider(src, box, image.Pt(2, 2)); ok {
		t.Fatal("accepted remote hotspot")
	}
	// A colored mark must suppress monochrome reconstruction.
	pos := src.Rect.Min.Add(hot)
	src.SetRGBA(pos.X, pos.Y, color.RGBA{40, 130, 240, 255})
	got, _ := RasterCursor(src, hot, 2)
	ordinary := image.NewRGBA(got.Rect)
	draw.CatmullRom.Scale(ordinary, ordinary.Rect, src, src.Rect, draw.Src, nil)
	if !bytes.Equal(got.Pix, ordinary.Pix) {
		t.Fatal("custom color lost")
	}
	for _, reverse := range []bool{false, true} {
		src, hot = dividerSample(24, false, 0)
		for _, side := range []int{-1, 1} {
			for i := range 6 {
				for j := -3; j < 3; j++ {
					x := hot.X + side*(6+i)
					if side < 0 {
						x--
					}
					c := color.Black
					if reverse && max(j, -j-1) > i/2 {
						c = color.White
					}
					src.Set(src.Rect.Min.X+x, src.Rect.Min.Y+hot.Y+j, c)
				}
			}
		}
		box, _ = pointerBounds(src)
		if _, ok := matchSplitDivider(src, box, hot); ok {
			t.Fatal("accepted blocks or inward-facing triangles")
		}
	}
}

func oneWaySample(vertical bool, side int) (*image.RGBA, image.Point) {
	src, hot := dividerSample(24, vertical, 0)
	for y := range src.Rect.Dy() {
		for x := range src.Rect.Dx() {
			offset := x - hot.X
			if vertical {
				offset = y - hot.Y
			}
			if side > 0 && offset < -3 || side < 0 && offset >= 3 {
				src.SetRGBA(x+src.Rect.Min.X, y+src.Rect.Min.Y, color.RGBA{})
			}
		}
	}
	return src, hot
}

func TestOneWayDivider(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		for _, side := range []int{-1, 1} {
			src, hot := oneWaySample(vertical, side)
			box, _ := pointerBounds(src)
			d, ok := matchSplitDivider(src, box, hot)
			if !ok || d.vertical != vertical || d.side != side {
				t.Fatalf("vertical=%t side=%d got %+v, %t", vertical, side, d, ok)
			}
			for _, scale := range []float32{1, 1.25, 1.5, 2} {
				dst, tip := RasterCursor(src, hot, scale)
				step := image.Pt(side*int(8*scale), 0)
				if vertical {
					step = transpose(step)
				}
				head, empty := tip.Add(step), tip.Sub(step)
				if dst.RGBAAt(tip.X, tip.Y) != (color.RGBA{A: 255}) ||
					dst.RGBAAt(head.X, head.Y).A < 220 || dst.RGBAAt(empty.X, empty.Y).A != 0 {
					t.Fatalf("wrong arrow or hotspot for %+v at %.2f", d, scale)
				}
			}
		}
	}
}
