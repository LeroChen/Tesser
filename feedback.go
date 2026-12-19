// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const compactOverlayHeight = 280

const finderProgressID = "finder-lookup"

func (d *desk) showFinderHint() {
	if d.sessionUI != nil && d.sessionUI.Size().Peek().Height >= compactOverlayHeight {
		d.sessionUI.AddToast(ui.Toast{ID: finderProgressID, Title: "正在获取 Finder 文件路径…", Type: "info", Timeout: 3 * time.Second})
	}
}

func (d *desk) clearFinderHint() {
	if d.sessionUI != nil {
		d.sessionUI.CloseToast(finderProgressID)
	}
}

func feedbackToast(ctx *ui.Context, kind, message string, duration time.Duration) {
	if ctx == nil {
		return
	}
	id := message
	if ctx.Size().Peek().Height < compactOverlayHeight {
		id = "compact-status"
	}
	ctx.AddToast(ui.Toast{ID: id, Title: message, Type: kind, Timeout: duration})
}

func success(ctx *ui.Context, message string) {
	feedbackToast(ctx, "success", message, 2500*time.Millisecond)
}

func hint(ctx *ui.Context, message string) {
	feedbackToast(ctx, "info", message, 4*time.Second)
}

func problem(ctx *ui.Context, message string) {
	feedbackToast(ctx, "error", message, 8*time.Second)
}

func toastAction(ctx *ui.Context, kind, message, action string, run func()) {
	ctx.AddToast(ui.Toast{ID: message, Title: message, Type: kind, Action: action, OnAction: run, Timeout: 8 * time.Second})
}

func alert(message *ui.Signal[string]) {
	ui.Show(func() bool { return message.Get() != "" }, func() {
		row(10).Role(ui.RoleAlert).Label(message.Get).Style(s.Padding(9, 12), s.Radius(7), s.Background(dangerFill), entrance).Children(func() {
			glyph("alert-circle", 17, red)
			ui.Text(message).Style(s.FontSize(13), s.TextColor(ink), s.Width(0), s.Grow(1))
		})
	})
}

func (d *desk) notifications() {
	size := ui.Current().Size()
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(s.AlignSelf(s.Center), s.Align(s.Center), s.Gap(8), s.MaxWidth(s.Percent(94)), s.MarginTop(s.AutoMargin), s.MarginBottom(func() float32 {
			if d.transferNote.Get() != "" {
				if size.Get().Height < compactOverlayHeight {
					return 56
				}
				return 92
			}
			return 22
		}))
	}, func(t ui.ToastParts) {
		t.Root.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.MaxWidth(458), s.Padding(8, 8, 8, 14), s.Background(paper), s.Radius(10),
			s.BorderWidth(1), s.BorderColor(stroke), s.Shadow(s.BoxShadow{Y: 5, Blur: 18, Color: s.RGBA(0, 0, 0, .17)}), entrance, s.Exit(s.Opacity(0), s.Y(4)))
		switch t.Type {
		case "success":
			ui.Box().Style(s.Size(18), s.NoShrink(true), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Background(tone("#10734c", "#81e2b6"))).Children(func() { glyph("check", 12, tone("#ffffff", "#11382b")) })
		case "error":
			glyph("alert-circle", 18, red)
		default:
			glyph("info", 18, accent)
		}
		if t.Description == "" {
			text(t.Title, 14, 400, ink).Style(s.MinWidth(0), s.MaxLines(2)).Tooltip(t.Title)
		} else {
			ui.Column().Style(s.MinWidth(0), s.Gap(3), s.Padding(3, 0)).Children(func() {
				text(t.Title, 14, 600, ink)
				text(t.Description, 12, 400, mist)
			})
		}
		button := s.Of(s.Height(30), s.Radius(5), s.NoShrink(true), s.Hover(s.Background(hover)), s.Pressed(s.Background(down)), s.Cursor(s.CursorPointer), feedback)
		if t.Action != "" {
			t.ActionButton().Style(button, s.Padding(0, 10), s.Background(pale)).Children(func() { text(t.Action, 13, 600, accent) })
		}
		t.CloseButton().Label("关闭提示").Tooltip("关闭提示").Style(button, s.Width(30)).Children(func() { glyph("x", 12, mist) })
	})
}
