// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

func machine(name string, width, height int, wall *ui.Bitmap) {
	laptop := strings.Contains(strings.ToLower(name), "book")
	mini := strings.Contains(strings.ToLower(name), "mini")
	ui.Box().Style(s.Width(width), s.Height(height), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		k := min(r.W/240, r.H/160)
		bounds := func(x, y, w, h float32) ui.Rect {
			return ui.Rect{X: r.X + (r.W-240*k)/2 + x*k, Y: r.Y + (r.H-160*k)/2 + y*k, W: w * k, H: h * k}
		}
		fill := func(x, y, w, h, rad float32, c string) { p.Fill(bounds(x, y, w, h), s.Hex(c), rad*k) }
		metal := func(x, y, w, h, rad float32, from, to string, angle float32) {
			p.FillGradient(bounds(x, y, w, h), ui.LinearGradient{From: s.Hex(from), To: s.Hex(to), Angle: angle}, rad*k)
		}
		panel := func(x, y, w, h float32) {
			p.Shadow(bounds(x, y, w, h), 9*k, 0, 6*k, 13*k, 0, s.RGBA(21, 35, 64, .16))
			metal(x, y, w, h, 9, "#b5bcc6", "#646875", 155)
			fill(x+1, y+1, w-2, h-2, 8, "#11121a")
			p.Clip(bounds(x+5, y+5, w-10, h-10), 4*k, func() { p.Image(wall, bounds(x+5, y+5, w-10, h-10), ui.FillBox) })
		}
		if laptop {
			p.Shadow(bounds(18, 139, 204, 4), 3*k, 0, 1*k, 8*k, 0, s.RGBA(45, 45, 66, .32))
			panel(24, 13, 192, 120)
			fill(106, 15, 28, 7, 3, "#10131c")
			metal(5, 132, 230, 8, 4, "#edeef0", "#8a8e98", 180)
			fill(99, 132, 42, 3, 1.5, "#9b9ea7")
			return
		}
		p.Shadow(bounds(74, 143, 90, 4), 3*k, 0, 1*k, 6*k, 0, s.RGBA(28, 35, 60, .28))
		metal(99, 118, 42, 26, 1, "#798392", "#ebeef1", 180)
		metal(81, 141, 78, 5, 2, "#edf1f3", "#959aa6", 180)
		panel(20, 6, 200, 120)
		if mini && width > 60 {
			p.Shadow(bounds(164, 143, 69, 5), 3*k, 0, 1*k, 7*k, 0, s.RGBA(30, 35, 49, .28))
			fill(170, 143, 57, 4, 2, "#4e5462")
			metal(159, 119, 76, 26, 6, "#d6d9e0", "#939aa9", 100)
			metal(160, 120, 74, 8, 4, "#f6f8f9", "#dadce2", 160)
			metal(160, 124, 74, 20, 4, "#d0d4db", "#abb1bd", 90)
			fill(173, 133, 6, 2, 1, "#333748")
			fill(182, 133, 6, 2, 1, "#333748")
			fill(217, 133, 2.3, 2.3, 1.2, "#161925")
			fill(224, 133, 2, 2, 1, "#ffffff")
		}
	})
}
