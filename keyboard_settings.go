// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (d *desk) keyboardPage() {
	choice := ui.NewSignal(d.clipboardShortcut.Peek().title())
	options := make([]string, len(clipboardBindings))
	for i, binding := range clipboardBindings {
		options[i] = binding.title()
	}
	var selected [3]*ui.Signal[int]
	for role, key := range d.modifiers.Peek() {
		selected[role] = ui.NewSignal(key)
	}
	apply := func(next modifierLayout) {
		for role, key := range next {
			selected[role].Set(key)
		}
		d.modifiers.Set(next)
		d.save()
	}
	row(12).Children(func() {
		roundButton("chevron-left", "返回设置", d.back)
		text("键盘与快捷键", 26, 600, ink)
		ui.Spacer()
		ui.Button("恢复默认").Disabled(func() bool {
			return d.modifiers.Get() == defaultModifiers && d.clipboardShortcut.Get() == clipboardBindings[0]
		}).OnClick(func() {
			d.clipboardShortcut.Set(clipboardBindings[0])
			choice.Set(clipboardBindings[0].title())
			apply(defaultModifiers)
		})
	})
	d.warning()
	ui.Column().Style(s.Gap(8)).Children(func() {
		row(8).Children(func() {
			text("Mac 修饰键", 14, 600, ink)
			ui.Spacer()
			text("Windows 键盘", 13, 400, mist)
		})
		panel().Children(func() {
			for role, name := range []string{"Command", "Option", "Control"} {
				if role != 0 {
					ui.Divider()
				}
				row(12).Style(s.Padding(0, 16), s.MinHeight(64)).Children(func() {
					text(name, 15, 500, ink)
					ui.Spacer()
					ui.Column().Style(s.Width(222)).Children(func() {
						labeledSegments(name, selected[role], physicalKeys, name+" 设为 ").OnChange(func() {
							apply(d.modifiers.Peek().assign(role, selected[role].Peek()))
						})
					})
				})
			}
		})
		text("选择已占用的键会自动交换。更改自动保存，对所有 Mac 会话生效。", 12, 400, mist)
	})
	settingGroup("快捷键预览", func() {
		ui.Dynamic(func() {
			keyGuide("Mac 内复制 / 粘贴", d.modifiers.Get().key(commandKey), "C / V")
		})
		ui.Divider()
		row(12).Style(s.Padding(0, 16), s.MinHeight(56)).Children(func() {
			text("跨设备快捷键", 14, 500, ink)
			ui.Spacer()
			ui.Select(choice, options).Label("跨设备快捷键").Style(s.Width(222), s.Height(34)).OnChange(func() {
				for _, binding := range clipboardBindings {
					if binding.title() == choice.Peek() {
						d.clipboardShortcut.Set(binding)
						d.save()
						return
					}
				}
			})
		})
		ui.Dynamic(func() {
			b := d.clipboardShortcut.Get()
			if b.mods == 0 {
				return
			}
			keys := strings.Split(b.id, "+")
			ui.Divider()
			keyGuide("复制到 Windows", append(keys, "C")...)
			ui.Divider()
			keyGuide("从 Windows 粘贴", append(keys, "V")...)
		})
	})
	ui.Dynamic(func() {
		b := d.clipboardShortcut.Get()
		m := d.modifiers.Get()
		switch {
		case b.mods == 0:
			text("在远程窗口顶部的「剪贴板」菜单中选择复制或粘贴。", 12, 400, mist)
		case b.mods == ui.Ctrl|ui.Alt && m.key(controlKey) == "Win":
			text("此组合与 Mac 的 Command + Option 重合。可换一组快捷键或选择「仅用菜单」。", 12, 400, mist)
		case b.mods == ui.Ctrl|ui.Shift && m.key(commandKey) == "Ctrl":
			text("此组合与 Mac 的 Command + Shift 重合。可换一组快捷键或选择「仅用菜单」。", 12, 400, mist)
		default:
			text("跨设备快捷键仅在远程窗口生效。与截图等快捷键冲突时，可换一组或选择「仅用菜单」。", 12, 400, mist)
		}
	})
}
