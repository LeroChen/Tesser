// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"image"
	"image/color"
	"math"
)

// A divider has a bar and either one or two detached triangles.
// side is -1 for left/up, +1 for right/down, and 0 for both.
type splitDivider struct {
	vertical bool
	side     int
	bar      image.Point
	head     image.Point
	gap      int
}

func transpose(p image.Point) image.Point { return image.Pt(p.Y, p.X) }

func matchSplitDivider(src *image.RGBA, box image.Rectangle, hot image.Point) (splitDivider, bool) {
	// Single-direction shapes can be nearly square. Test the axis
	// through the hotspot instead of assuming the longer side is correct.
	if max(box.Dx(), box.Dy()) < 10 {
		return splitDivider{}, false
	}
	if d, ok := dividerAlong(src, box, hot, false); ok {
		return d, true
	}
	return dividerAlong(src, box, hot, true)
}

type dividerPart struct {
	image.Rectangle
	count, mass, moment int
}

func dividerAlong(src *image.RGBA, box image.Rectangle, hot image.Point, vertical bool) (splitDivider, bool) {
	d := splitDivider{vertical: vertical}
	if d.vertical {
		box = image.Rectangle{Min: transpose(box.Min), Max: transpose(box.Max)}
		hot = transpose(hot)
	}
	if box.Dx() < 9 || box.Dy() < 2 || box.Dx()*2 < box.Dy() {
		return d, false
	}
	// A thin antialiased bar may be below the alpha threshold used to
	// find the initial bounds. Scan its entire possible length.
	box.Min.Y = 0
	box.Max.Y = src.Rect.Dy()
	if d.vertical {
		box.Max.Y = src.Rect.Dx()
	}
	// Project dark ink only. White borders may touch even when the
	// three black strokes are well separated.
	var parts [3]dividerPart
	n := 0
	for x := box.Min.X; x < box.Max.X; x++ {
		lo, hi, solid, weight := box.Max.Y, 0, 0, 0
		for y := box.Min.Y; y < box.Max.Y; y++ {
			pos := image.Pt(x, y)
			if d.vertical {
				pos = transpose(pos)
			}
			p := src.RGBAAt(pos.X+src.Rect.Min.X, pos.Y+src.Rect.Min.Y)
			ink := int(p.A) - int(p.R)
			// Include partial coverage when measuring the taper, but only
			// count columns with a solid stroke when separating the pieces.
			if ink >= 48 {
				weight += ink
			}
			if ink >= 120 {
				lo, hi = min(lo, y), max(hi, y+1)
				solid++
			}
		}
		if solid == 0 {
			continue
		}
		if n == 0 || x > parts[n-1].Max.X {
			if n == len(parts) {
				return d, false
			}
			n++
		}
		part := &parts[n-1]
		part.Rectangle = part.Union(image.Rect(x, lo, x+1, hi))
		part.count += solid
		part.mass += weight
		part.moment += x * weight
	}
	if n < 2 {
		return d, false
	}
	b := 1
	if n == 2 {
		if hot.In(parts[0].Inset(-1)) {
			b = 0
			d.side = 1
		} else {
			d.side = -1
		}
	}
	bar := parts[b]
	if bar.Dy() < 7 || bar.Dx()*4 > bar.Dy()+1 || bar.count*2 < bar.Dx()*bar.Dy() || !hot.In(bar.Inset(-1)) {
		return d, false
	}
	middleY := bar.Min.Y + bar.Max.Y
	if absInt(2*hot.Y-middleY) > max(4, bar.Dy()/3) {
		return d, false
	}
	// Solid, outward-facing triangles have their centroid about two
	// thirds of the way from tip to base. Check that the ink gets heavier toward the bar.
	// Quantization can flatten one tip on a tiny cursor. Check the
	// combined taper while rejecting a reversed head on either side.
	var taper float64
	minWidth := box.Dx()
	tol := max(2, bar.Dy()/6)
	for i, part := range parts[:n] {
		if i == b {
			continue
		}
		w, h := part.Dx(), part.Dy()
		if w < 2 || h < 2 || w*2 < h || h*2 < w || h*4 < bar.Dy() || h*4 > bar.Dy()*3 ||
			absInt(part.Min.Y+part.Max.Y-middleY) > max(3, h/2) {
			return d, false
		}
		area := w * h
		if part.count*3 < area || part.mass > 255*(area+w) {
			return d, false
		}
		offset := 2*part.moment - (part.Min.X+part.Max.X-1)*part.mass
		gap := bar.Min.X - part.Max.X
		if i > b {
			offset = -offset
			gap = part.Min.X - bar.Max.X
		}
		direction := float64(offset) / float64(part.mass*w)
		if direction*float64(w) < -.25 || gap > bar.Dy() {
			return d, false
		}
		taper += direction
		minWidth = min(minWidth, w)
		if d.gap == 0 {
			d.gap, d.head = gap, part.Size()
		} else {
			if absInt(gap-d.gap) > tol || absInt(w-d.head.X) > tol || absInt(h-d.head.Y) > tol {
				return d, false
			}
			d.gap = (d.gap + gap + 1) / 2
			d.head = d.head.Add(part.Size()).Add(image.Pt(1, 1)).Div(2)
		}
	}
	if n == 2 {
		// A single head has no opposite side to corroborate its direction.
		if taper < .09 || minWidth < 3 || d.gap > bar.Dy()/2 {
			return d, false
		}
	} else if taper < max(.02, 1.0/3-1/float64(minWidth)) {
		return d, false
	}
	d.bar = bar.Size()
	return d, true
}

func absInt(n int) int { return max(n, -n) }

// Snap the bar and the flat bases to pixel boundaries. The two arrowheads
// keep independent outlines, leaving the gaps open on both backgrounds.
func (d splitDivider) paint(dst *image.RGBA, size, tip image.Point) {
	target := dst.Rect.Size()
	if d.vertical {
		target = transpose(target)
		size = transpose(size)
		tip = transpose(tip)
	}
	sx, sy := float64(target.X)/float64(size.X), float64(target.Y)/float64(size.Y)
	scale := func(n int, k float64) int { return int(math.Round(float64(n) * k)) }
	// The click must stay on the bar even when its width rounds to
	// a single pixel. Rounding the two edges independently can miss it.
	width, height := max(1, scale(d.bar.X, sx)), max(1, scale(d.bar.Y, sy))
	x0, y0 := tip.X-width/2, tip.Y-height/2
	x1, y1 := x0+width, y0+height
	center := float32(y0+y1) / 2
	gap := max(1, scale(d.gap, sx))
	w := float32(max(2, scale(d.head.X, sx)))
	h := float32(max(3, scale(d.head.Y, sy))) / 2
	edge := max(1, min((gap-1)/2, (x1-x0+1)/2))
	polygon := func(c color.Color, xy ...float32) {
		if d.vertical {
			for i := 0; i < len(xy); i += 2 {
				xy[i], xy[i+1] = xy[i+1], xy[i]
			}
		}
		paintOutline(dst, dst.Rect.Size(), c, xy...)
	}
	for _, border := range []int{edge, 0} {
		c := color.Black
		if border > 0 {
			c = color.White
		}
		l, r, t, b := float32(x0-border), float32(x1+border), float32(y0-border), float32(y1+border)
		polygon(c, l, t, r, t, r, b, l, b)
		pad := float32(border)
		wing := h + 1.5*pad
		for _, side := range []float32{-1, 1} {
			if d.side != 0 && side != float32(d.side) {
				continue
			}
			base := float32(x0 - gap)
			if side > 0 {
				base = float32(x1 + gap)
			}
			apex := base + side*(w+2*pad)
			base -= side * pad
			polygon(c, apex, center, base, center-wing, base, center+wing)
		}
	}
}
