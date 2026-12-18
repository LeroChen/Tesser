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
				keyGuide("向终端发送中断", "Ctrl", "Shift", "C")
			})
			text("Win 键对应 Mac 的 Command 键。也可按 Ctrl + Alt + Enter 切换全屏。", 13, 400, mist)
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
			panel().Style(entrance).Children(func() {
				guide("clipboard", "跨设备复制", "在「设置」或会话控制栏中开启剪贴板同步。用 Ctrl + C 复制、Ctrl + X 剪切、Ctrl + V 粘贴。")
				ui.Divider()
				guide("clipboard-paste", "Windows 到 Mac", "把文件或文件夹拖进远程窗口，或在 Windows 复制后切回远程窗口按 Ctrl + V。文件会保存在 Mac 的「下载」文件夹。")
				ui.Divider()
				guide("devices", "Mac 到 Windows", "在 Finder 中选中文件，右键选择「拷贝」或按 Win + C。看到「已复制」后，切回 Windows 资源管理器，按 Ctrl + V 粘贴。")
				ui.Divider()
				guide("info", "只能粘贴文件名？", "回到 Finder，重新选中文件，按 Win + Alt + C 拷贝路径。等待传输完成后，再到 Windows 粘贴。")
			})
		}
	})
}
