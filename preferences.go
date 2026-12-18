// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (d *desk) resolutionHint() string {
	switch d.resolution.Get() {
	case originalMode:
		return "保留 Mac 原始尺寸，仅缩放画面"
	case windowMode:
		return "调整窗口后，Mac 分辨率随之改变"
	default:
		return "固定所选分辨率，仅缩放画面"
	}
}

func settingRow(icon, title string, description func() string, click func(), control func()) {
	line := row(0).Style(s.Padding(0, 16), s.MinHeight(68))
	if click != nil {
		line.Style(s.Radius(7), s.Hover(s.Background(hover)), s.Pressed(s.Background(down)), feedback)
	}
	line.Children(func() {
		label := row(14).Style(s.Width(0), s.Grow(1), s.MinHeight(66), s.Padding(9, 12, 9, 0))
		if click != nil {
			label.OnClick(click).Style(s.Cursor(s.CursorPointer))
		}
		label.Children(func() {
			glyph(icon, 18, ink)
			ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(3)).Children(func() {
				text(title, 14, 500, ink)
				ui.Text(description).Style(s.TextColor(mist), s.FontSize(12), s.MaxLines(2))
			})
		})
		control()
	})
}

func (d *desk) toggleSetting(icon, title, description string, value *ui.Signal[bool]) {
	settingRow(icon, title, func() string { return description }, func() {
		value.Set(!value.Peek())
		d.save()
	}, func() {
		ui.Switch(value, "").Label(title).OnChange(d.save)
	})
}

func settingGroup(title string, rows func()) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		text(title, 14, 600, ink)
		panel().Children(rows)
	})
}

func segments(title string, index *ui.Signal[int], options []string) ui.Element {
	group := ui.SegmentedBase(index)
	group.Group.Label(title).Style(s.Direction(s.Horizontal), s.Gap(2), s.Padding(2), s.Background(paper), s.BorderWidth(1), s.BorderColor(stroke), s.Radius(6)).Children(func() {
		for _, option := range options {
			group.Segment().Label(option).Style(s.Width(0), s.Grow(1), s.Height(30), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.TextColor(ink),
				s.Hover(s.Background(hover)), s.Pressed(s.Background(down)), s.Checked(s.Background(pale), s.TextColor(accent), s.FontWeight(600)), feedback).Children(func() {
				ui.Text(option).Style(s.FontSize(14), s.SingleLine(true))
			})
		}
	})
	return group.Group
}

func (d *desk) settingsPage() {
	row(12).Children(func() {
		roundButton("chevron-left", "返回设备库", d.back)
		text("设置", 26, 600, ink)
		ui.Spacer()
		text("更改自动保存", 12, 400, mist)
	})
	d.warning()
	settingGroup("显示", func() {
		d.displayOptions()
		ui.Divider()
		d.toggleSetting("monitor-play", "显示性能信息", "在远程画面上显示帧率和分辨率", d.showStats)
	})
	settingGroup("鼠标与剪贴板", func() {
		settingRow("mouse", "滚轮速度", func() string { return "调整在 Mac 上滚动页面的速度" }, nil, func() {
			// Keep the on-disk speed indices stable while presenting slow to fast.
			speeds := []string{"舒缓", "标准", "快速"}
			index := ui.NewSignal(slices.Index(speeds, d.wheelSpeed.Peek()))
			ui.Column().Style(s.Width(172)).Children(func() {
				segments("滚轮速度", index, speeds).OnChange(func() {
					d.wheelSpeed.Set(speeds[index.Peek()])
					d.save()
				})
			})
		})
		ui.Divider()
		d.toggleSetting("clipboard", "剪贴板同步", "在两台电脑间复制文本、图片和文件", d.clipSync)
	})
	d.updateSettings()
}
func (d *desk) displayOptions() {
	settingRow("monitor", "分辨率", d.resolutionHint, nil, func() {
		ui.Select(d.resolution, displayTitles()).Label("分辨率").Style(s.Width(172), s.Height(34)).OnChange(d.save)
	})
	ui.Divider()
	d.toggleSetting("maximize-2", "连接后全屏", "连接时直接进入全屏，按 F11 切换", d.full)
}
