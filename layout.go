// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"bytes"
	"embed"
	"image"
	"image/png"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed icons/*.svg tesser.png covers.png
var graphics embed.FS
var glyphs = map[string]*ui.SVG{}
var mark *ui.Bitmap
var coverNames = [...]string{"冰川", "暮光", "晚霞"}
var covers [len(coverNames)]*ui.Bitmap
var markPNG []byte

func init() {
	read := func(file string) []byte {
		b, err := graphics.ReadFile(file)
		if err != nil {
			panic(err)
		}
		return b
	}
	markPNG = read("tesser.png")
	mark, _ = ui.DecodeBitmap(markPNG)
	atlas, err := png.Decode(bytes.NewReader(read("covers.png")))
	if err != nil {
		panic(err)
	}
	b := atlas.Bounds()
	band := b.Dy() / len(covers)
	for i := range covers {
		// Skip the transition pixels on each side of a band.
		r := image.Rect(0, i*band+2, b.Dx(), (i+1)*band-2)
		covers[i] = ui.NewBitmap(atlas.(interface {
			SubImage(image.Rectangle) image.Image
		}).SubImage(r))
	}
	entries, _ := graphics.ReadDir("icons")
	for _, e := range entries {
		svg, err := ui.ParseSVG(read("icons/" + e.Name()))
		if err != nil {
			panic(err)
		}
		glyphs[strings.TrimSuffix(e.Name(), ".svg")] = svg
	}
}

func text(t string, n, weight int, c s.Color) ui.Element {
	return ui.Text(t).Style(s.FontSize(n), s.FontWeight(weight), s.TextColor(c))
}
func row(gap int) ui.Element { return ui.Row().Style(s.Gap(gap), s.Align(s.Center)) }
func roundButton(key, title string, fn func()) ui.Element {
	b := ui.ButtonBase().Label(title).Tooltip(title).Style(s.Size(32), s.Radius(4), s.Cursor(s.CursorPointer), s.Hover(s.Background(hover)), s.Pressed(s.Background(down)), feedback)
	if fn != nil {
		b.OnClick(fn)
	}
	b.Children(func() { glyph(key, 17, ink) })
	return b
}
func (d *desk) view() {
	c := ui.Current()
	applyTheme(c)
	d.notifications()
	material := c.Vibrancy()
	c.Root().Style(s.Background(func() s.Color {
		if material.Get() && !c.Preferences().ReduceTransparency && !c.Preferences().HighContrast {
			return s.Transparent
		}
		return bg
	}))
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Show(func() bool {
			return d.state.Get() == home || d.state.Get() == signIn || d.state.Get() == waiting && !d.full.Get()
		}, d.titleBar)
		ui.Column().Style(s.Width(s.Percent(100)), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Dynamic(func() {
				switch d.state.Get() {
				case home:
					d.homeView()
				case signIn:
					d.sessionLogin()
				case waiting:
					d.waitingPage()
				case live:
					d.remote()
				}
			})
		})
	})
}

func cleanAddress(h string) string {
	if _, addr, ok := strings.Cut(h, "://"); ok {
		return addr
	}
	return h
}
func (d *desk) editor() {
	editing := d.page.Peek() == "edit"
	busy := ui.NewSignal(false)
	commit := func() {
		if !busy.Peek() {
			d.commitDevice()
		}
	}
	title := "添加 Mac"
	if editing {
		title = "编辑设备"
	}
	row(14).Children(func() {
		roundButton("chevron-left", "返回", d.back)
		ui.Column().Style(s.Gap(6), s.Grow(1), s.MinWidth(0)).Children(func() {
			text(title, 26, 600, ink)
			if editing {
				if d.remoteFor(d.current.Peek()) != nil {
					text("会话期间可以修改名称和封面", 13, 400, mist)
				} else {
					single(cleanAddress(d.current.Peek()), 13, 400, mist)
				}
			} else {
				text("在 Mac 的「系统设置 → 通用 → 共享」中开启屏幕共享", 13, 400, mist).Style(s.MaxLines(2))
			}
		})
		ui.Dynamic(func() {
			name := strings.TrimSpace(d.draftName.Get())
			if name == "" {
				name = d.name(d.draftHost.Get())
			}
			wall := covers[coverIndex(name, d.draftCover.Get())]
			if p := d.draftPhoto.Get(); p != nil {
				wall = p.bitmap
			}
			machine(name, 126, 84, wall)
		})
	})
	panel().Style(s.Padding(18, 20), s.Gap(16)).Children(func() {
		ui.Column().Style(s.Gap(6)).Children(func() {
			text("Mac 地址", 14, 400, ink)
			ui.TextInput(d.draftHost).OnChange(d.clearError).Placeholder("IP 地址或主机名，例如 mac-mini.local").OnSubmit(commit).Label("Mac 地址").Disabled(func() bool { d.revision.Get(); return editing && d.remoteFor(d.current.Peek()) != nil }).Style(s.Height(36)).AutoFocus()
			if editing {
				h := d.current.Peek()
				ui.Show(func() bool {
					d.revision.Get()
					return d.cfg.Computers[h].SavedAccount != "" && endpoint(strings.TrimSpace(d.draftHost.Get())) != endpoint(h)
				}, func() {
					row(6).Children(func() {
						glyph("info", 14, mist)
						text("保存新地址后会清除旧地址的登录密码。", 12, 400, mist)
					})
				})
			}
		})
		ui.Column().Style(s.Gap(6)).Children(func() {
			text("设备名称（可选）", 14, 400, ink)
			ui.TextInput(d.draftName).Placeholder("例如，书房的 Mac mini").OnSubmit(commit).Label("设备名称").Style(s.Height(36))
		})
		ui.Divider()
		d.coverPicker(busy)
	})
	d.warning()
	row(8).Children(func() {
		if editing && d.remoteFor(d.current.Peek()) == nil {
			h := d.current.Peek()
			deviceAction("trash-2", "移除设备", red, func() { d.askDevice(h, removeMac) })
			ui.Show(func() bool { d.revision.Get(); return d.cfg.Computers[h].SavedAccount != "" }, func() {
				deviceAction("lock", "忘记密码", ink, func() { d.askDevice(h, forgetPassword) })
			})
		}
		ui.Spacer()
		ui.Button("取消").Style(s.Height(36), s.Width(90)).OnClick(d.back)
		ui.PrimaryButton("保存设备").Style(s.Height(36), s.Width(120)).Disabled(busy).OnClick(commit)
	})
}
func (d *desk) coverPicker(busy *ui.Signal[bool]) {
	choose, cancel := d.photoPicker(busy)
	row(10).Children(func() {
		text("设备封面", 14, 400, ink)
		ui.Spacer()
		ui.Show(busy, func() { ui.Spinner() })
		ui.Button("选取图片…").Disabled(busy).Tooltip("选择 PNG 或 JPEG，仅保存本地缩略图").OnClick(choose)
	})
	row(10).Children(func() {
		ui.Show(func() bool { return d.draftPhoto.Get() != nil }, func() {
			ui.Box().Style(s.Size(84, 48), s.Radius(6), s.BorderWidth(2), s.BorderColor(accent), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Dynamic(func() {
					if p := d.draftPhoto.Get(); p != nil {
						ui.Image(p.bitmap).Fit(ui.Cover).Style(s.Width(76), s.Height(40), s.Radius(3))
					}
				})
				coverCheck()
			})
		})
		for i, title := range coverNames {
			selected := func() bool {
				name := strings.TrimSpace(d.draftName.Get())
				if name == "" {
					name = d.name(d.draftHost.Get())
				}
				return d.draftPhoto.Get() == nil && coverIndex(name, d.draftCover.Get()) == i
			}
			ui.ButtonBase().Label(title).Tooltip(title).AccessSelected(selected).Style(
				s.Width(84), s.Height(48), s.Radius(6), s.BorderWidth(2), s.BorderColor(func() s.Color {
					if selected() {
						return accent
					}
					return surface
				}),
				s.Hover(s.Background(pale)), feedback).OnClick(func() { cancel(); d.clearError(); d.draftPhoto.Set(nil); d.draftCover.Set(i + 1) }).Children(func() {
				ui.Image(covers[i]).Fit(ui.Cover).Style(s.Width(76), s.Height(40), s.Radius(3))
				ui.Show(selected, coverCheck)
			})
		}
	})
}
func coverCheck() {
	ui.Box().Style(s.Position(s.Absolute), s.Right(5), s.Bottom(5), s.Size(16), s.Radius(8), s.Background(accent), s.Align(s.Center), s.Justify(s.Center)).Children(func() { glyph("check", 12, onAccent) })
}
