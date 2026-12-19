// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func panel() ui.Element {
	return ui.Column().Style(s.Background(paper), s.BorderWidth(1), s.BorderColor(stroke), s.Radius(8))
}

func commandButton(icon, label string) ui.Element {
	b := ui.ButtonBase().Label(label).Style(s.Height(34), s.Padding(0, 12), s.Gap(8), s.Radius(5), s.Background(paper), s.BorderWidth(1), s.BorderColor(stroke),
		s.Hover(s.Background(hover)), s.Pressed(s.Background(down)), feedback)
	b.Children(func() { glyph(icon, 14, ink); text(label, 14, 400, ink) })
	return b
}

func (d *desk) connection(h string) {
	size := ui.Current().Size()
	compact := func() bool { return size.Get().Height < 670 }
	edit := func() { d.edit(h) }
	ui.Shortcut(0, ui.KeyF2, edit)
	saved := d.useStoredPassword(h, d.user.Peek()) && d.password.Peek() == ""
	expanded := ui.NewSignal(!saved)
	var login loginFields
	connect := func() { login.submit(d, h, expanded.Peek()) }
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Padding(20, 24)).Children(func() {
			ui.Column().Style(s.Width(s.Percent(100)), s.MaxWidth(704), entrance, s.Gap(func() float32 {
				if compact() {
					return 10
				}
				return 16
			})).Children(func() {
				row(10).Children(func() {
					roundButton("chevron-left", "返回", d.back)
					text("连接设备", 26, 600, ink)
					ui.Spacer()
					d.shortcutButton(h)
					commandButton("pencil", "编辑设备").Tooltip("编辑设备  (F2)").OnClick(edit)
				})
				panel().Children(func() {
					d.identity(h)
					ui.Divider()
					login.render(d, h, expanded, connect)
				})
				d.deviceDisplayOptions(h)
				d.warning()
				row(8).Children(func() {
					glyph("info", 15, mist)
					text("连接时 Mac 本机可能息屏", 12, 400, mist)
					ui.Spacer()
					action := ui.PrimaryButton("连接 Mac").Style(s.Width(172), s.Height(38), s.FontSize(14)).OnClick(connect)
					if saved {
						action.AutoFocus()
					}
				})
			})
		})
	})
}

func (d *desk) identity(h string) {
	title := d.name(h)
	row(18).Style(s.Padding(12, 20)).Children(func() {
		machine(title, 102, 68, d.wallpaper(h))
		ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(4)).Children(func() {
			single(title, 22, 600, ink).Tooltip(title)
			single(cleanAddress(h), 13, 400, mist).Tooltip(cleanAddress(h))
		})
	})
}

func (d *desk) sessionLogin() {
	h := d.addr.Peek()
	saved := d.useStoredPassword(h, d.user.Peek())
	expanded := ui.NewSignal(!saved)
	var login loginFields
	connect := func() { login.submit(d, h, expanded.Peek()) }
	ui.Shortcut(0, ui.KeyEscape, d.disconnect)
	ui.Column().Style(s.Width(548), s.MaxWidth(s.Percent(94)), s.Gap(14), entrance).Children(func() {
		panel().Children(func() {
			d.identity(h)
			ui.Divider()
			login.render(d, h, expanded, connect)
		})
		d.warning()
		row(8).Children(func() {
			commandButton("devices", "设备库").OnClick(d.showDevices)
			ui.Spacer()
			ui.Button("取消").Style(s.Width(86), s.Height(36)).OnClick(d.disconnect)
			button := ui.PrimaryButton("连接 Mac").Style(s.Width(132), s.Height(36)).OnClick(connect)
			if saved {
				button.AutoFocus()
			}
		})
	})
}

func (d *desk) waitingPage() {
	h := d.current.Peek()
	cancel := d.disconnect
	ui.Shortcut(0, ui.KeyEscape, cancel)
	size := ui.Current().Size()
	ui.Column().Style(s.Width(480), s.MaxWidth(s.Percent(90)), s.Align(s.Center), s.Gap(8), entrance).Children(func() {
		ui.Show(func() bool { return size.Get().Height >= 460 }, func() {
			machine(d.name(h), 240, 160, d.wallpaper(h))
		})
		ui.Show(func() bool { return size.Get().Height >= 240 }, func() {
			single(d.name(h), 26, 600, ink).Style(s.MaxWidth(s.Percent(100)))
			single(cleanAddress(h), 14, 400, mist).Style(s.MaxWidth(s.Percent(100)))
		})
		ui.ProgressBar(float64(-1)).Label("连接进度").Style(s.Width(264), s.MaxWidth(s.Percent(90)), s.Height(4), s.MarginTop(8))
		ui.Text(d.notice).Role(ui.RoleStatus).Style(s.FontSize(14), s.TextColor(ink), s.MaxLines(2), s.MaxWidth(s.Percent(100)))
		ui.Button("取消连接").Tooltip("取消连接  (Esc)").Style(s.MarginTop(8), s.Width(124), s.Height(34)).OnClick(cancel)
	})
}

type loginFields struct {
	account, pass ui.Element
}

func (f *loginFields) submit(d *desk, h string, expanded bool) {
	if expanded {
		switch {
		case strings.TrimSpace(d.user.Peek()) == "":
			f.account.Focus()
		case d.password.Peek() == "" && !d.useStoredPassword(h, d.user.Peek()):
			f.pass.Focus()
		}
	}
	d.start()
}

func (f *loginFields) render(d *desk, h string, expanded *ui.Signal[bool], connect func()) {
	ui.Dynamic(func() {
		if !expanded.Get() {
			row(12).Style(s.Padding(14, 20)).Children(func() {
				glyph("lock", 17, ink)
				single(d.user.Peek(), 14, 600, ink).Tooltip(d.user.Peek())
				text("已保存密码", 13, 400, mist).Style(s.NoShrink(true))
				ui.Spacer()
				ui.Button("更改登录信息").Style(s.NoShrink(true)).OnClick(func() { expanded.Set(true) })
			})
			return
		}
		ui.Column().Style(s.Padding(14, 20), s.Gap(12)).Children(func() {
			row(16).Children(func() {
				ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(6)).Children(func() {
					text("账户名称", 14, 400, ink).OnClick(func() { f.account.Focus() })
					f.account = ui.TextInput(d.user).Placeholder("Mac 用户名").OnChange(func() {
						d.clearError()
						d.password.Set("")
						d.remember.Set(d.savedFor(h, d.user.Peek()))
					}).OnSubmit(func() { f.pass.Focus() }).Label("账户名称").Style(s.Height(36))
					if d.user.Peek() == "" {
						f.account.AutoFocus()
					}
				})
				ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(6)).Children(func() {
					text("登录密码", 14, 400, ink).OnClick(func() { f.pass.Focus() })
					f.pass = ui.TextInput(d.password).Password(true).Placeholder(func() string {
						if d.remember.Get() && !d.requirePassword && d.savedFor(h, d.user.Get()) {
							return "使用已保存的密码"
						}
						return "输入 Mac 登录密码"
					}).OnChange(d.clearError).OnSubmit(connect).Label("登录密码").Style(s.Height(36))
					if d.user.Peek() != "" {
						f.pass.AutoFocus()
					}
				})
			})
			row(8).Children(func() {
				ui.Checkbox(d.remember, "记住密码").Tooltip("登录成功后存入 Windows 凭据管理器").OnChange(d.clearError)
				ui.Spacer()
				ui.Show(d.remember, func() { glyph("lock", 12, mist); text("Windows 凭据管理器", 12, 400, mist) })
			})
		})
	})
}
