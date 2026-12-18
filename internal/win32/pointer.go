// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

// CursorGeometry rounds only once, in device pixels. A changing
// viewport need not invalidate a cursor whose geometry is unchanged.
func CursorGeometry(size, hot image.Point, scale float32) (image.Point, image.Point) {
	scale = min(scale, 256/float32(max(size.X, size.Y)))
	mul := func(n int) int { return int(math.Round(float64(float32(n) * scale))) }
	w, h := max(1, mul(size.X)), max(1, mul(size.Y))
	tip := image.Pt(min(w-1, max(0, mul(hot.X))), min(h-1, max(0, mul(hot.Y))))
	return image.Pt(w, h), tip
}

// RasterCursor produces the same size and click position for the Windows
// cursor and the software fallback. The returned pixels are read-only.
func RasterCursor(src *image.RGBA, hot image.Point, scale float32) (*image.RGBA, image.Point) {
	size := src.Rect.Size()
	target, tip := CursorGeometry(size, hot, scale)
	w, h := target.X, target.Y
	var box image.Rectangle
	var mono bool
	if max(size.X, size.Y) <= 128 {
		box, mono = pointerBounds(src)
	}
	// Even at 1:1 the remote divider may already have a baked-in blur.
	if mono {
		if divider, ok := matchSplitDivider(src, box, hot); ok {
			dst := image.NewRGBA(image.Rect(0, 0, w, h))
			divider.paint(dst, size, tip)
			return dst, tip
		}
	}
	if size == image.Pt(w, h) {
		return src, tip
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	renderPointer(dst, src, hot, box, mono)
	return dst, tip
}

// Render common monochrome Mac cursors from outlines at the final hardware
// pixel size. Preserve custom shapes and colors from applications.
func renderPointer(dst, src *image.RGBA, hot image.Point, box image.Rectangle, mono bool) {
	size := src.Rect.Size()
	enlarge := dst.Rect.Dx() > size.X
	if mono && enlarge {
		if pair, ok := matchCorners(src, box, hot); ok {
			pair.paint(dst, size, box)
			return
		}
	}
	if mono && dst.Rect.Dx()*4 >= size.X*3 && paintAxisResize(dst, src, box, hot) {
		return
	}
	if enlarge {
		if mono && paintResize(dst, src, box, hot) {
			return
		}
		switch classifyPointer(src, hot, box, mono) {
		case "hand":
			paintHand(dst, src, box)
			return
		case "arrow":
			paintOutline(dst, size, color.White, 4, 3, 16, 15, 11.1, 15, 13.6, 20, 9.6, 21.8, 7.1, 16.5, 4, 19.6)
			paintOutline(dst, size, color.Black, 5, 5.4, 13.5, 14, 9.5, 14, 12.25, 19.5, 10.1, 20.45, 7.45, 14.8, 5, 17.25)
			return
		case "text":
			paintOutline(dst, size, color.White, 8, 2, 10.3, 2, 11.5, 2.85, 12.7, 2, 15, 2, 15, 4.8, 13.9, 4.8, 13, 5.6, 13, 16.4, 13.9, 17.2, 15, 17.2, 15, 20, 12.7, 20, 11.5, 19.15, 10.3, 20, 8, 20, 8, 17.2, 9.1, 17.2, 10, 16.4, 10, 5.6, 9.1, 4.8, 8, 4.8)
			paintOutline(dst, size, color.Black, 9, 3, 10.1, 3, 11.5, 4.05, 12.9, 3, 14, 3, 14, 4, 13.3, 4, 12, 5, 12, 17, 13.3, 18, 14, 18, 14, 19, 12.9, 19, 11.5, 17.95, 10.1, 19, 9, 19, 9, 18, 9.7, 18, 11, 17, 11, 5, 9.7, 4, 9, 4)
			return
		}
	}
	draw.CatmullRom.Scale(dst, dst.Rect, src, src.Rect, draw.Src, nil)
	if enlarge && mono {
		restoreEdges(dst, src)
	}
}

func classifyPointer(src *image.RGBA, hot image.Point, box image.Rectangle, mono bool) string {
	if !mono {
		return ""
	}
	if pointingHand(src, box, hot) {
		return "hand"
	}
	size := src.Rect.Size()
	if size != image.Pt(28, 40) && size != image.Pt(23, 22) {
		return ""
	}
	dark := func(x, y int) bool {
		v := src.RGBAAt(src.Rect.Min.X+x, src.Rect.Min.Y+y)
		return v.A > 170 && v.R < 96 && v.G < 96 && v.B < 96
	}
	if size.X == 28 && hot == image.Pt(5, 5) && dark(5, 7) && dark(6, 12) && dark(10, 12) && !dark(10, 7) && !dark(13, 20) && !dark(8, 25) {
		return "arrow"
	}
	if size.X == 23 && hot == image.Pt(12, 11) && dark(11, 6) && dark(11, 11) && dark(11, 15) && !dark(8, 11) && !dark(14, 11) {
		return "text"
	}
	return ""
}

// Ignore transparent padding and soft shadows when estimating the visible
// outline. Never replace a custom colored pointer with a monochrome outline.
func pointerBounds(src *image.RGBA) (image.Rectangle, bool) {
	size := src.Rect.Size()
	lo, hi := size, image.Point{}
	for y := range size.Y {
		for x := range size.X {
			v := src.RGBAAt(src.Rect.Min.X+x, src.Rect.Min.Y+y)
			// Some system hands use a slightly blue-black outline.
			if v.A > 48 && max(v.R, v.G, v.B)-min(v.R, v.G, v.B) > 24 {
				return image.Rectangle{}, false
			}
			if v.A >= 144 {
				lo.X, lo.Y = min(lo.X, x), min(lo.Y, y)
				hi.X, hi.Y = max(hi.X, x+1), max(hi.Y, y+1)
			}
		}
	}
	return image.Rectangle{Min: lo, Max: hi}, lo.X < hi.X && lo.Y < hi.Y
}

// A white outline and its dark stroke can be narrower than one source
// pixel each. Sharpen their coverage independently: alpha describes the
// silhouette, alpha minus intensity describes the ink over that silhouette.
// Working on RGB alone can turn an antialiased white edge into a dark fringe.
func restoreEdges(dst, src *image.RGBA) {
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	// Keep transitions about one device pixel wide. Cap the slope so that
	// very large zooms don't turn small errors in the input into stair steps.
	gain := min(3, float32(w)/float32(sw)) - 1
	for y := range h {
		sy := (2*y + 1) * sh / (2 * h)
		row := dst.Pix[y*dst.Stride:]
		for x := range w {
			p := row[x*4:][:4]
			a := int(p[3])
			if a == 0 || a == 255 && (p[0] == 0 || p[0] == 255) {
				continue
			}
			sx := (2*x + 1) * sw / (2 * w)
			var mask, ink coverage
			for j := max(0, sy-1); j <= min(sh-1, sy+1); j++ {
				line := src.Pix[j*src.Stride:]
				for i := max(0, sx-1); i <= min(sw-1, sx+1); i++ {
					q := line[4*i:]
					mask.include(int(q[3]))
					ink.include(max(0, int(q[3])-int(q[0])))
				}
			}
			opacity := mask.restore(a, gain)
			for k := range 3 {
				dark := ink.restore(max(0, a-int(p[k])), gain)
				p[k] = byte(max(0, opacity-dark))
			}
			p[3] = byte(opacity)
		}
	}
}

// The zero value describes an empty range. Only sharpen transitions
// supported by nearby source pixels, leaving flat fills and shadows alone.
type coverage struct{ below, above int }

func (c *coverage) include(v int) {
	c.below = max(c.below, 255-v)
	c.above = max(c.above, v)
}

func (c coverage) restore(v int, gain float32) int {
	contrast := min(c.below, c.above)
	if contrast <= 160 || v == 0 || v == 255 {
		return v
	}
	strength := gain * float32(contrast-160) / 95
	return min(255, max(0, int(float32(v)+.5+(float32(v)-127.5)*strength)))
}

func paintOutline(dst *image.RGBA, base image.Point, c color.Color, xy ...float32) {
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	sx, sy := float32(w)/float32(base.X), float32(h)/float32(base.Y)
	path := vector.NewRasterizer(w, h)
	path.MoveTo(xy[0]*sx, xy[1]*sy)
	for i := 2; i < len(xy); i += 2 {
		path.LineTo(xy[i]*sx, xy[i+1]*sy)
	}
	path.ClosePath()
	path.Draw(dst, dst.Rect, image.NewUniform(c), image.Point{})
}
