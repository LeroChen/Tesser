package main

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Sample the already-rendered remote image only under the transient
// controls. A window backdrop would sample the local desktop instead.
type acrylic struct{}

var (
	glassTint = s.LightDark(s.RGBA(248, 250, 254, .73), s.RGBA(28, 31, 38, .79))
	glassEdge = s.LightDark(s.RGBA(255, 255, 255, .72), s.RGBA(255, 255, 255, .19))
)

func (acrylic) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	pref := p.Preferences()
	if pref.ReduceTransparency || pref.HighContrast {
		p.FillRadii(box, radii, paper)
		return
	}
	glass.Blur{Radius: 14}.PaintMaterial(p, box, radii)
	p.FillRadii(box, radii, glassTint)
}
