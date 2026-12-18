package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keep the DWM frame and resizing edges. Only the controls move into
// the floating strip during a session.
func (d *desk) windowButtons(floating bool) {
	w, h := 46, captionHeight
	if floating {
		w, h = 32, 34
	}
	button := func(label, icon string, click func(), close bool) {
		hoverColor := hover
		hot := ui.NewSignal(false)
		if close {
			hoverColor = s.Hex("#c42b1c")
		}
		b := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Width(w), s.Height(h), s.Justify(s.Center), s.Align(s.Center), s.Hover(s.Background(hoverColor)), s.Pressed(s.Opacity(.7)), feedback)
		if floating {
			b.Style(s.Radius(4))
		}
		b.OnClick(func() {
			if d.win != nil {
				click()
			}
		}).Children(func() {
			font := "Segoe Fluent Icons"
			if !fluentInstalled {
				font = "Segoe MDL2 Assets"
			}
			if close {
				b.OnHover(hot.Set)
			}
			color := func() s.Color {
				if hot.Get() {
					return s.Hex("#ffffff")
				}
				return ink
			}
			ui.Text(icon).Style(s.Font(font), s.FontSize(11), s.TextColor(color))
		})
	}
	button("最小化", "\ue921", func() { d.win.Minimize() }, false)
	ui.Dynamic(func() {
		label, icon := "最大化", "\ue922"
		if d.maximized.Get() {
			label, icon = "还原", "\ue923"
		}
		button(label, icon, func() { d.win.ToggleMaximize() }, false)
	})
	if !floating {
		button("关闭", "\ue8bb", func() { d.win.Close() }, true)
	}
}
