// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	slideIn       = ui.Animation{Duration: 190 * time.Millisecond, Ease: ui.EaseOut}
	toolbarMotion = s.Of(
		s.Enter(s.Opacity(0), s.Y(-14)),
		s.Exit(s.Opacity(0), s.Y(-18)),
		ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: slideIn, ExitDuration: 140 * time.Millisecond, ExitEase: ui.EaseIn}),
	)
)

type toolbarState struct {
	toolbar, maximized, pinned *ui.Signal[bool]
	fromEdge, atEdge           bool
}

func (b *toolbarState) hideToolbar() {
	b.fromEdge = false
	b.pinned.Set(false)
	b.toolbar.Set(false)
}

func (b *toolbarState) toggleToolbar() {
	b.fromEdge = false
	b.pinned.Set(!b.toolbar.Peek())
	b.toolbar.Set(b.pinned.Peek())
}

// Observe canvas motion without mounting an invisible control over the
// Mac menu bar. Allow a generous travel corridor from the edge to the row.
// A keyboard-opened toolbar stays up until explicitly dismissed.
func (b *toolbarState) trackEdge(x, y, width float32) bool {
	dx := x - width/2
	if y > 10 || dx < -100 || dx > 100 {
		b.atEdge = false
	}
	if b.fromEdge && (y > 94 || dx < -310 || dx > 310) {
		b.hideToolbar()
	}
	if y < 0 || y > 10 || dx < -90 || dx > 90 {
		return false
	}
	if !b.atEdge && !b.toolbar.Peek() {
		b.pinned.Set(false)
		b.fromEdge = true
		b.toolbar.Set(true)
	}
	b.atEdge = true
	return b.toolbar.Peek()
}

func (d *desk) overlays() {
	size := ui.Current().Size()

	d.fileOverlay()
	ui.Show(d.toolbar, func() {
		row(2).Material(acrylic{}).OnHover(func(on bool) {
			if on {
				d.atEdge = false
			}
		}).Style(s.Attach(s.AnchorTop, s.AnchorTop), s.Top(12), toolbarMotion, s.Radius(12), s.Padding(5, 7),
			s.BorderWidth(1), s.BorderColor(glassEdge),
			s.Shadow(s.BoxShadow{Y: 5, Blur: 18, Color: s.RGBA(0, 0, 0, .19)})).Children(func() {
			ui.Show(func() bool { return !d.full.Get() }, func() {
				row(3).DragWindow().Label("拖动窗口").Tooltip("拖动窗口").Style(s.Padding(0, 9), s.Height(34)).Children(func() {
					for range 2 {
						ui.Column().Style(s.Gap(3)).Children(func() {
							for range 3 {
								ui.Box().Style(s.Size(2), s.Radius(1), s.Background(mist))
							}
						})
					}
				})
			})
			if d.windows != nil {
				ui.Show(func() bool { return size.Get().Width >= 620 }, func() {
					ui.ButtonBase().Label("设备库").Tooltip("打开设备库").OnClick(d.showDevices).Style(
						feedback, s.Height(34), s.Radius(7), s.Padding(0, 8), s.Gap(7), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(hover)), s.Pressed(s.Background(down))).Children(func() {
						glyph("devices", 17, ink)
						ui.Show(func() bool { return size.Get().Width >= 840 }, func() {
							ui.Dynamic(func() {
								d.revision.Get()
								single(d.name(d.addr.Peek()), 13, 500, ink).Style(s.MaxWidth(140))
							})
						})
					})
					ui.Box().Style(s.Width(1), s.Height(20), s.Background(down), s.Margin(0, 4))
				})
			}
			ui.Dynamic(func() {
				key, title := "maximize-2", "全屏"
				if d.full.Get() {
					key, title = "minimize-2", "退出全屏"
				}
				toolItem(key, title, accent, d.toggleFull, "F11").Tooltip("切换全屏  (F11 或 Ctrl + Alt + Enter)")
			})
			toolItem("monitor", "显示", ink, nil).Menu(d.displayMenu).Tooltip("分辨率和性能信息")
			toolItem("clipboard", "剪贴板", ink, nil).Menu(d.clipboardMenu).Tooltip(func() string {
				binding := d.owner().clipboardShortcut.Get()
				if binding.mods == 0 {
					return "跨设备复制与粘贴"
				}
				return "跨设备复制与粘贴  (" + binding.title() + " + C / V)"
			})
			ui.Box().Style(s.Width(1), s.Height(20), s.Background(down), s.Margin(0, 4))
			ui.Show(func() bool { return size.Get().Width >= 410 }, func() {
				ui.Dynamic(func() {
					icon, label := "pin", "固定控制栏"
					if d.pinned.Get() {
						icon, label = "unpin", "取消固定"
					}
					b := roundButton(icon, label, func() { d.fromEdge = d.pinned.Peek(); d.pinned.Set(!d.pinned.Peek()) })
					if d.pinned.Get() {
						b.Style(s.Background(pale))
					}
				})
			})
			toolItem("chevron-up", "收起", ink, d.hideToolbar).Tooltip("隐藏控制栏  (Ctrl + Alt + M)")
			ui.Show(func() bool { return !d.full.Get() }, func() {
				ui.Box().Style(s.Width(1), s.Height(18), s.Background(down), s.Margin(0, 2))
				d.windowButtons(true)
			})
			toolItem("power", "断开", red, d.disconnect).Tooltip("断开与 Mac 的连接")
		})
	})
	ui.Show(func() bool {
		return d.showStats.Get() && d.mode.Get() != "" && (size.Get().Height >= compactOverlayHeight || !d.toolbar.Get())
	}, func() {
		ui.Text(d.mode).PassThrough(true).Style(s.Attach(s.AnchorTop, s.AnchorTop), s.Top(16), ui.Animate(&ui.Transition{Pose: true, Animation: slideIn}), s.Y(func() float32 {
			if d.toolbar.Get() {
				return 58
			}
			return 0
		}), s.TextColor(s.Hex("#ffffff")), s.Background(s.RGBA(26, 30, 42, .86)), s.Radius(5), s.Padding(6, 13), s.FontSize(12))
	})
}
func toolItem(icon, title string, c s.Color, action func(), shortcut ...string) ui.Element {
	size := ui.Current().Size()
	button := ui.ButtonBase().Label(title).Tooltip(title)
	if action != nil {
		button.OnClick(action)
	}
	button.Style(feedback, s.Height(34), s.Radius(7), s.Padding(0, 8), s.Gap(6), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(hover)), s.Pressed(s.Background(down))).Children(func() {
		glyph(icon, 16, c)
		ui.Show(func() bool { return size.Get().Width >= 600 && title != "收起" }, func() {
			text(title, 13, 500, c)
			if len(shortcut) > 0 {
				text(shortcut[0], 11, 500, mist).Style(s.BorderWidth(1), s.BorderColor(stroke), s.Padding(1, 4), s.Radius(4))
			}
		})
	})
	return button
}

func (d *desk) clipboardMenu(m *ui.Menu) {
	copyItem := m.Item("复制到 Windows").OnClick(d.copyToWindows)
	pasteItem := m.Item("从 Windows 粘贴").OnClick(d.pasteFromWindows)
	if mods := d.owner().clipboardShortcut.Peek().mods; mods != 0 {
		copyItem.Shortcut(mods, ui.KeyC)
		pasteItem.Shortcut(mods, ui.KeyV)
	}
	m.Separator()
	m.Item("自动同步文本和图片").Checked(d.autoSync.Peek()).OnClick(func() {
		d.autoSync.Set(!d.autoSync.Peek())
		if !d.clip.explicit {
			d.resetCopy()
		}
		d.baselineClipboard()
		d.save()
	})
}
