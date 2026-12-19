// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func guide(icon, title, body string) {
	row(16).Style(s.Padding(16, 18), s.Align(s.Start)).Children(func() {
		glyph(icon, 18, ink).Style(s.MarginTop(2))
		ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(6)).Children(func() {
			text(title, 14, 600, ink)
			text(body, 13, 400, mist)
		})
	})
}

func keyGuide(title string, keys ...string) {
	row(6).Style(s.Padding(0, 16), s.MinHeight(48)).Children(func() {
		text(title, 14, 400, ink)
		ui.Spacer()
		for i, key := range keys {
			if i > 0 {
				text("+", 12, 400, mist)
			}
			text(key, 13, 500, ink).Style(s.Padding(3, 8), s.Background(surface), s.Radius(5), s.BorderWidth(1, 1, 2, 1), s.BorderColor(stroke))
		}
	})
}

func (d *desk) helpPage() {
	tab := ui.NewSignal(0)
	row(12).Children(func() { roundButton("chevron-left", "返回", d.back); text("使用 Tesser", 26, 600, ink) })
	segments("帮助主题", tab, []string{"快捷键", "连接与显示", "复制粘贴"})
	ui.Dynamic(func() {
		m := d.modifiers.Get()
		cmd, ctrl := m.key(commandKey), m.key(controlKey)
		switch tab.Get() {
		case 0:
			settingGroup("设备库", func() {
				keyGuide("搜索设备", "Ctrl", "F")
				ui.Divider()
				keyGuide("添加 Mac", "Ctrl", "N")
				ui.Divider()
				keyGuide("返回或取消", "Esc")
			})
			settingGroup("远程控制", func() {
				keyGuide("切换全屏", "F11")
				ui.Divider()
				keyGuide("固定或取消固定控制栏", "Ctrl", "Alt", "M")
				ui.Divider()
				keyGuide("向终端发送中断", ctrl, "C")
			})
			text(cmd+" 键对应 Command，可在「设置 → 键盘与快捷键」更改。Ctrl + Alt + Enter 始终切换全屏。", 13, 400, mist)
		case 1:
			panel().Style(entrance).Children(func() {
				guide("devices", "连接 Mac", "在 Mac 的「系统设置 → 通用 → 共享」中开启屏幕共享。在可信网络中核对地址后，使用 Mac 账户登录。连接期间 Mac 屏幕可能息屏。")
				ui.Divider()
				guide("devices", "同时连接多台 Mac", "每台 Mac 各有一个窗口。点控制栏的「设备库」可连接另一台，窄窗口从「显示」中打开。关闭设备库会保留所有连接。")
				ui.Divider()
				guide("shortcut", "一键直连", "记住密码后，右键设备选择「添加到开始菜单」。点击提示中的「定位」，右键该快捷方式选择「固定到开始」，即可从首页直连。")
				ui.Divider()
				guide("lock", "管理密码", "登录密码保存在 Windows 凭据管理器中。要删除密码，打开「编辑设备」，选择「忘记密码」。")
				ui.Divider()
				guide("monitor", "分辨率", "默认保持 Mac 原始分辨率，最高 4K。选择「跟随窗口」后，松开窗口边框时会调整 Mac 的分辨率。")
				ui.Divider()
				guide("mouse", "控制栏", "将鼠标移到窗口顶边中央展开控制栏，拖动左侧圆点可移动窗口。在「显示」里可查看性能信息。")
			})
		case 2:
			b := d.clipboardShortcut.Get()
			panel().Style(entrance).Children(func() {
				guide("keyboard", "复制与粘贴", "在 Mac 窗口用 "+cmd+" + C 复制、"+cmd+" + V 粘贴。在 Windows 用 Ctrl + C 和 Ctrl + V。")
				ui.Divider()
				guide("devices", "复制到 Windows", "在 Mac 选中内容，"+b.instruction("C", "复制到 Windows")+"。看到成功提示后，在 Windows 按 Ctrl + V。复制文件时请保持 Finder 选中项不变。")
				ui.Divider()
				guide("clipboard-paste", "从 Windows 粘贴", "在 Windows 复制，切回远程窗口，"+b.instruction("V", "从 Windows 粘贴")+"。文件和文件夹会发送到 Mac「下载」，也可直接拖入窗口。")
				ui.Divider()
				guide("clipboard", "自动同步文本和图片", "默认开启。Mac 快捷键复制的文本和图片可在 Windows 粘贴。按 Mac 粘贴快捷键时才读取 Windows 新复制的内容。文件需手动传输。")
				ui.Divider()
				guide("keyboard", "自定义键位", "在「设置 → 键盘与快捷键」分别调整 Mac 修饰键和跨设备快捷键。与其他软件冲突时，可换一组或选择「仅用菜单」。")
			})
		}
	})
}
