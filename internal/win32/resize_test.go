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

// Sample an analytic arrow independently of the renderer. Include
// asymmetric padding and a stride larger than the width.
func resizeSample(angle float64, invert bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 40, 40)).SubImage(image.Rect(3, 4, 31, 32)).(*image.RGBA)
	sin, cos := math.Sincos(angle)
	const n = 8
	for y := range 28 {
		for x := range 28 {
			var alpha, white int
			for i := range n {
				for j := range n {
					px, py := float64(x-13)+(float64(i)+.5)/n, float64(y-14)+(float64(j)+.5)/n
					u, v := math.Abs(px*cos+py*sin), math.Abs(py*cos-px*sin)
					if u <= 5 && v <= 1.75 || u > 5 && u+v <= 11 {
						alpha++
						inside := u <= 6 && v <= .75 || u > 6 && u+v <= 9.5
						if inside == invert {
							white++
						}
					}
				}
			}
			c := uint8(white * 255 / (n * n))
			img.SetRGBA(x+3, y+4, color.RGBA{c, c, c, uint8(alpha * 255 / (n * n))})
		}
	}
	return img
}

func TestResizePointers(t *testing.T) {
	hot := image.Pt(13, 14)
	for i := range 4 {
		for _, invert := range []bool{false, true} {
			src := resizeSample(float64(i)*math.Pi/4, invert)
			box, mono := pointerBounds(src)
			if !mono || !paintResize(image.NewRGBA(image.Rect(0, 0, 56, 56)), src, box, hot) {
				t.Fatalf("unrecognized angle %d, inverted %v, bounds %v", i*45, invert, box)
			}
			for _, scale := range []float32{1, 1.25, 1.5, 2, 3} {
				dst, tip := RasterCursor(src, hot, scale)
				if tip != image.Pt(int(13*scale+.5), int(14*scale+.5)) || dst.Rect.Size() != image.Pt(int(28*scale), int(28*scale)) {
					t.Fatalf("scale %v: size %v tip %v", scale, dst.Rect.Size(), tip)
				}
				if scale == 1 {
					if dst != src {
						t.Fatal("resampled at 1:1")
					}
					continue
				}
				if dst.RGBAAt(tip.X, tip.Y).A < 192 {
					t.Fatal("broken shaft")
				}
				if scale >= 2 {
					soft := image.NewRGBA(dst.Rect)
					draw.CatmullRom.Scale(soft, soft.Rect, src, src.Rect, draw.Src, nil)
					if a, b := transitionPixels(dst), transitionPixels(soft); a >= b {
						t.Errorf("angle %d at %v: %d transition pixels, interpolation %d", i*45, scale, a, b)
					}
				}
			}
		}
	}
}

func transitionPixels(img *image.RGBA) int {
	n := 0
	for i := 0; i < len(img.Pix); i += 4 {
		r, a := img.Pix[i], img.Pix[i+3]
		if a > 40 && a < 215 || r > 40 && r < 215 {
			n++
		}
	}
	return n
}

func TestResizeVariants(t *testing.T) {
	hot := image.Pt(13, 14)
	src := resizeSample(0, false)
	// Deliberately separate the two handles.
	for y := range 28 {
		for x := 11; x < 15; x++ {
			src.SetRGBA(x+3, y+4, color.RGBA{})
		}
	}
	box, _ := pointerBounds(src)
	if paintResize(image.NewRGBA(image.Rect(0, 0, 56, 56)), src, box, hot) {
		t.Fatal("joined a split cursor")
	}
	dst, _ := RasterCursor(src, hot, 2)
	if dst.RGBAAt(26, 28).A != 0 {
		t.Fatal("lost center gap")
	}
	soft := image.NewRGBA(dst.Rect)
	draw.CatmullRom.Scale(soft, soft.Rect, src, src.Rect, draw.Src, nil)
	if transitionPixels(dst) >= transitionPixels(soft) {
		t.Error("no edge improvement for split cursor")
	}
	for i := 0; i < len(dst.Pix); i += 4 {
		p := dst.Pix[i : i+4]
		if max(p[0], p[1], p[2]) > p[3] {
			t.Fatal("invalid premultiplied color")
		}
	}
	// Even a single colored badge must opt out of outline fitting.
	src = resizeSample(0, false)
	src.SetRGBA(16, 18, color.RGBA{255, 72, 0, 255})
	dst, _ = RasterCursor(src, hot, 2)
	draw.CatmullRom.Scale(soft, soft.Rect, src, src.Rect, draw.Src, nil)
	if !bytes.Equal(dst.Pix, soft.Pix) {
		t.Fatal("changed custom artwork")
	}
}
