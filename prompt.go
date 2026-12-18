// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type deviceActionKind int

const (
	removeMac deviceActionKind = iota
	forgetPassword
)

type devicePrompt struct {
	open *ui.Signal[bool]
	host string
	kind deviceActionKind
}

func deviceAction(icon, label string, color s.Color, click func()) {
	ui.ButtonBase().Label(label).OnClick(click).Style(s.Padding(8), s.Gap(8), s.Radius(5), s.Hover(s.Background(hover)), s.Pressed(s.Background(down)), feedback, s.Cursor(s.CursorPointer)).Children(func() {
		glyph(icon, 14, color)
		text(label, 13, 500, color)
	})
}

// Keep the dialog's target independent of the editor and the active device.
func (d *desk) askDevice(host string, kind deviceActionKind) {
	if d.prompt.open.Peek() {
		return
	}
	d.prompt.host, d.prompt.kind = host, kind
	d.prompt.open.Set(true)
}

func (d *desk) deviceDialog() {
	ctx := ui.Current()
	ui.DialogBase(d.prompt.open, func(back, box ui.Element) {
		h, kind := d.prompt.host, d.prompt.kind
		title, button, done := "移除这台设备？", "确认移除", "已移除设备"
		detail := "这会从 Tesser 移除设备和已保存的密码。Mac 上的文件不会受到影响。"
		if kind == forgetPassword {
			title, button, done = "忘记登录密码？", "确认忘记", "已忘记登录密码"
			detail = "将从 Windows 凭据管理器删除这台 Mac 的登录密码。下次连接时需要重新输入。"
		}
		failure := ui.NewSignal("")
		closeDialog := func() { d.prompt.open.Set(false) }
		confirm := func() {
			if !d.prompt.open.Peek() {
				return
			}
			if d.remoteFor(h) != nil {
				failure.Set("请先断开这台 Mac，再进行此操作。")
				return
			}
			var err error
			if kind == removeMac {
				err = d.removeDevice(h)
			} else if err = d.forget(h); err == nil {
				d.remember.Set(false)
				d.revision.Update(func(i int) int { return i + 1 })
				d.updateTasks()
				d.save()
			}
			if err != nil {
				failure.Set(err.Error())
				return
			}
			closeDialog()
			success(ctx, done)
		}
		back.Style(s.Background(s.RGBA(0, 5, 16, .36)))
		box.Role(ui.RoleAlertDialog).Label(title).Style(s.Width(424), s.MaxWidth(s.Percent(92)), s.Radius(12), s.Background(paper), s.BorderWidth(1), s.BorderColor(stroke),
			s.Shadow(s.BoxShadow{Y: 14, Blur: 40, Color: s.RGBA(0, 0, 0, .22)}),
			s.Enter(s.Opacity(0), s.Y(8)), s.Exit(s.Opacity(0), s.Y(4)), ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: ui.Animation{Duration: 150 * time.Millisecond}}))
		ui.Column().Style(s.Gap(16), s.Padding(22, 24, 24, 24)).Children(func() {
			text(title, 21, 600, ink)
			row(14).Children(func() {
				ui.Image(d.wallpaper(h)).Fit(ui.Cover).Style(s.Size(76, 46), s.Radius(6), s.NoShrink(true))
				ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(3)).Children(func() {
					single(d.name(h), 15, 600, ink).Tooltip(d.name(h))
					single(cleanAddress(h), 13, 400, mist).Tooltip(cleanAddress(h))
				})
			})
			text(detail, 14, 400, ink)
			alert(failure)
		})
		row(10).Style(s.Padding(18, 24), s.Background(surface), s.Radius(0, 0, 11, 11), s.BorderWidth(1, 0, 0, 0), s.BorderColor(stroke)).Children(func() {
			equal := s.Of(s.Width(0), s.Grow(1), s.Height(36))
			ui.PrimaryButton(button).Style(equal, s.Background(s.Hex("#b42132")), s.TextColor(s.Hex("#ffffff")), s.Hover(s.Background(s.Hex("#95212c"))), s.Pressed(s.Background(s.Hex("#721520")))).OnClick(confirm)
			ui.Button("取消").Style(equal).OnClick(closeDialog).AutoFocus()
		})
	})
}
