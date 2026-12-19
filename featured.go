package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Give the single-Mac library a clear primary action. The title and
// address still open settings, just like the normal grid and list.
func (d *desk) featuredDevice(h string, width int, quick bool, activate func(), menu func(*ui.Menu), seen, toggle func()) {
	name := d.name(h)
	imageWidth := int(.46 * float64(width))
	height := max(216, imageWidth*2/3)
	favorite := d.cfg.Computers[h].Favorite
	action, verb := "连接", "打开连接页"
	active := d.remoteFor(h)
	if active != nil {
		action, verb = "切回", "切换到已有窗口"
	} else if quick {
		action, verb = "直连", "直接连接"
	}
	row(0).ContextMenu(menu).Style(s.Width(width), s.Radius(12), s.Background(paper), s.BorderWidth(1), s.BorderColor(stroke), s.Shadow(s.BoxShadow{Y: 3, Blur: 12, Color: s.RGBA(10, 25, 58, .06)})).Children(func() {
		ui.ButtonBase().Label(verb+" "+name).Tooltip(verb).OnClick(activate).Style(s.Width(imageWidth), s.Height(height), s.Cursor(s.CursorPointer), s.Radius(11, 0, 0, 11), s.Pressed(s.Opacity(.86)), feedback).Children(func() {
			ui.Image(d.wallpaper(h)).Fit(ui.Cover).Style(s.Width(imageWidth), s.Height(height), s.Radius(11, 0, 0, 11))
		})
		ui.Column().Style(s.Width(width-imageWidth-2), s.Height(height), s.Padding(20, 22, 22, 22)).Children(func() {
			row(6).Children(func() {
				glyph(deviceIcon(name), 16, mist)
				ui.Text(func() string {
					resolution, full := d.displayFor(h)
					if active != nil {
						resolution, full = active.resolution.Get(), active.full.Get()
					}
					mode := "窗口"
					if full {
						mode = "全屏"
					}
					return mode + "  ·  " + resolution
				}).Style(s.TextColor(mist), s.FontSize(13), s.SingleLine(true), s.MinWidth(0), s.Ellipsis("…"))
				ui.Spacer()
				if favorite {
					roundButton("starred", "取消收藏 "+name, toggle)
				} else {
					roundButton("star", "收藏 "+name, toggle)
				}
				roundButton("more", "更多操作 "+name, nil).Menu(menu)
			})
			ui.Box().Style(s.Height(10))
			ui.ButtonBase().Label(name).Tooltip(hintForDevice(h, active)).OnClick(func() { d.pick(h) }).Style(s.Cursor(s.CursorPointer), s.Direction(s.Vertical), s.Align(s.Start), s.Gap(4), s.MaxWidth(s.Percent(100))).Children(func() {
				single(name, 24, 600, ink)
				single(cleanAddress(h), 14, 400, mist)
			})
			ui.Spacer()
			row(6).Children(seen)
			ui.Box().Style(s.Height(14))
			row(8).Children(func() {
				ui.PrimaryButton(action).Label(action+" "+name).Tooltip(verb).OnClick(activate).Style(s.Grow(1), s.Height(36))
				if quick && active == nil {
					ui.Button("连接详情").OnClick(func() { d.pick(h) }).Style(s.Height(36))
				} else {
					ui.Button("编辑设备").OnClick(func() { d.edit(h) }).Style(s.Height(36))
				}
				d.shortcutButton(h).Style(s.Height(36))
			})
		})
	})
}
