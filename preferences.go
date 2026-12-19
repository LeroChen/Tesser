// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"slices"

	"github.com/LeroChen/Tesser/internal/settings"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func resolutionHint(mode string) string {
	switch mode {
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
	toggleRow(icon, title, description, value, d.save)
}

func toggleRow(icon, title, description string, value *ui.Signal[bool], changed func()) {
	settingRow(icon, title, func() string { return description }, func() {
		value.Set(!value.Peek())
		changed()
	}, func() {
		ui.Switch(value, "").Label(title).OnChange(changed)
	})
}

func settingGroup(title string, rows func()) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		text(title, 14, 600, ink)
		panel().Children(rows)
	})
}

func segments(title string, index *ui.Signal[int], options []string) ui.Element {
	return labeledSegments(title, index, options, "")
}

func labeledSegments(title string, index *ui.Signal[int], options []string, prefix string) ui.Element {
	group := ui.SegmentedBase(index)
	group.Group.Label(title).Style(s.Direction(s.Horizontal), s.Gap(2), s.Padding(2), s.Background(paper), s.BorderWidth(1), s.BorderColor(stroke), s.Radius(6)).Children(func() {
		for _, option := range options {
			group.Segment().Label(prefix+option).Style(s.Width(0), s.Grow(1), s.Height(30), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.TextColor(ink),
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
	settingGroup("默认显示设置", func() {
		displayOptions(d.resolution, d.full, d.save, d.save)
		ui.Divider()
		d.toggleSetting("monitor-play", "显示性能信息", "在远程画面上显示帧率和分辨率", d.showStats)
	})
	settingGroup("输入与剪贴板", func() {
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
		d.toggleSetting("clipboard", "自动同步文本和图片", "用 Mac 快捷键复制时同步到 Windows，粘贴时读取 Windows 新内容。文件需手动传输。", d.autoSync)
		ui.Divider()
		ui.ButtonBase().Label("键盘与快捷键").OnClick(func() { d.page.Set("keyboard") }).Style(
			s.MinHeight(64), s.Padding(0, 16), s.Justify(s.Start), s.Gap(14), s.Radius(7),
			s.Hover(s.Background(hover)), s.Pressed(s.Background(down)), feedback).Children(func() {
			glyph("keyboard", 18, ink)
			ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
				text("键盘与快捷键", 14, 500, ink)
				ui.Text(func() string {
					m := d.modifiers.Get()
					return m.key(commandKey) + " → Command     " + m.key(optionKey) + " → Option     " + m.key(controlKey) + " → Control"
				}).Style(s.FontSize(12), s.TextColor(mist))
			})
			glyph("chevron-right", 14, mist)
		})
	})
	d.updateSettings()
}
func displayOptions(mode *ui.Signal[string], full *ui.Signal[bool], onMode, onFull func()) {
	settingRow("monitor", "分辨率", func() string { return resolutionHint(mode.Get()) }, nil, func() {
		ui.Select(mode, displayTitles()).Label("分辨率").Style(s.Width(172), s.Height(34)).OnChange(onMode)
	})
	ui.Divider()
	toggleRow("maximize-2", "连接后全屏", "连接时直接进入全屏，按 F11 切换", full, onFull)
}

func (d *desk) displayFor(host string) (string, bool) {
	mode, full := d.resolution.Peek(), d.full.Peek()
	override := d.cfg.Computers[host].Display
	if override.Mode != "" {
		mode = displayChoice(override.Mode).title
	}
	if override.FullScreen != nil {
		full = *override.FullScreen
	}
	return mode, full
}

func (d *desk) deviceDisplayOptions(host string) {
	resolution, fullscreen := d.displayFor(host)
	mode, full := ui.NewSignal(resolution), ui.NewSignal(fullscreen)
	custom := ui.NewSignal(d.cfg.Computers[host].Display != (settings.DisplayOverride{}))
	save := func(override settings.DisplayOverride) {
		c, exists := d.cfg.Computers[host]
		if !exists {
			return
		}
		c.Display = override
		d.cfg.Computers[host] = c
		custom.Set(override != (settings.DisplayOverride{}))
		d.save()
	}
	ui.Column().Style(s.Gap(6)).Children(func() {
		row(8).Style(s.Height(26)).Children(func() {
			text("这台 Mac 的显示设置", 14, 600, ink)
			ui.Spacer()
			ui.Dynamic(func() {
				if !custom.Get() {
					text("沿用默认设置", 12, 400, mist)
					return
				}
				ui.Button("恢复默认设置").Style(s.Height(26), s.FontSize(12)).OnClick(func() {
					mode.Set(d.resolution.Peek())
					full.Set(d.full.Peek())
					save(settings.DisplayOverride{})
				})
			})
		})
		panel().Children(func() {
			displayOptions(mode, full, func() {
				o := d.cfg.Computers[host].Display
				o.Mode = displayChoice(mode.Peek()).key
				save(o)
			}, func() {
				o := d.cfg.Computers[host].Display
				value := full.Peek()
				o.FullScreen = &value
				save(o)
			})
		})
	})
}
