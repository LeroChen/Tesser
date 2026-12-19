// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"os"
	"path/filepath"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const captionHeight = 48
const widePane = 216
const rail = 56

func tone(light, dark string) s.Color { return s.LightDark(s.Hex(light), s.Hex(dark)) }

var (
	ink        = s.Palette.Text
	mist       = s.Palette.TextMuted
	paper      = s.Palette.Surface
	stroke     = s.Palette.Border
	accent     = s.Palette.Accent
	onAccent   = s.Palette.AccentText
	bg         = s.Palette.Background
	red        = s.Palette.Danger
	surface    = tone("#f7f8fa", "#27282c")
	pale       = tone("#e7efff", "#253d59")
	hover      = s.LightDark(s.RGBA(20, 26, 40, .052), s.RGBA(255, 255, 255, .075))
	down       = s.LightDark(s.RGBA(20, 26, 40, .09), s.RGBA(255, 255, 255, .13))
	dangerFill = tone("#fff0ef", "#49272c")
	feedback   = ui.Animate(&ui.Transition{Colors: true, Shadow: true, Pose: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}})
	entrance   = s.Of(s.Enter(s.Opacity(0), s.Y(6)), ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: ui.Animation{Duration: 160 * time.Millisecond}}))
)

func applyTheme(c *ui.Context) {
	light, dark := ui.LightTheme(), ui.DarkTheme()
	light.Background = s.Hex("#edf0f6")
	light.Surface = s.Hex("#ffffff")
	light.Text = s.Hex("#1b1d24")
	light.TextMuted = s.Hex("#5b616d")
	light.Border = s.Hex("#dfe2e8")
	light.Danger = s.Hex("#b42132")
	dark.Background = s.Hex("#202126")
	dark.Surface = s.Hex("#323339")
	dark.Text = s.Hex("#fafaff")
	dark.TextMuted = s.Hex("#bec1cd")
	dark.Border = s.Hex("#46484f")
	dark.Danger = s.Hex("#ff9aa6")
	light = light.WithAccent(s.Hex("#155ec3"))
	dark = dark.WithAccent(s.Hex("#86bcff"))
	for _, t := range []*ui.Theme{light, dark} {
		t.Radius = 4
		t.FontSize = 14
		t.Focus = t.Text
		t.FocusRingOffset = 1
	}
	ui.Effect(func() {
		p := c.Preferences()
		if !p.HighContrast {
			p.Accent = s.Color{}
		}
		c.SetThemes(light.WithPreferences(p), dark.WithPreferences(p))
	})
}

// Use the installed Windows glyphs. No system font files are redistributed.
var fluentInstalled = func() bool {
	_, e := os.Stat(filepath.Join(os.Getenv("WINDIR"), "Fonts", "SegoeIcons.ttf"))
	return e == nil
}()
var symbols = map[string]rune{
	"more": 0xe712, "menu": 0xe700, "devices": 0xe772, "star": 0xe734, "starred": 0xe735,
	"monitor": 0xe7f4, "laptop": 0xe770, "settings": 0xe713, "info": 0xe946,
	"plus": 0xe710, "grid": 0xe80a, "list": 0xea37, "pencil": 0xe70f,
	"arrow": 0xe72a, "chevron-left": 0xe830, "chevron-right": 0xe76c,
	"check": 0xe73e, "x": 0xe711, "search": 0xe721, "power": 0xe7e8,
	"maximize-2": 0xe740, "minimize-2": 0xe73f,
	"clipboard-paste": 0xe77f, "clipboard": 0xe8c8, "mouse": 0xe962,
	"monitor-play": 0xe7f8, "alert-circle": 0xe783,
	"clock": 0xe823, "keyboard": 0xe765, "lock": 0xe72e, "trash-2": 0xe74d,
	"pin": 0xe718, "unpin": 0xe77a, "shortcut": 0xe8a7, "chevron-up": 0xe70e, "sort": 0xe8cb,
}

func glyph(key string, n int, c s.Color) ui.Element {
	if r, ok := symbols[key]; fluentInstalled && ok {
		return ui.Text(string(r)).Style(s.Font("Segoe Fluent Icons"), s.FontSize(n), s.TextColor(c), s.NoShrink(true))
	}
	if glyphs[key] == nil {
		key = "monitor"
	}
	return ui.Icon(glyphs[key]).Style(s.Size(n), s.TextColor(c), s.NoShrink(true))
}

func (d *desk) titleBar() {
	c := ui.Current()
	active, size := c.WindowActive(), c.Size()
	row(0).Style(s.Width(s.Percent(100)), s.Height(captionHeight), s.NoShrink(true)).Children(func() {
		row(12).DragWindow().Style(s.Padding(0, 16), s.Width(0), s.Grow(1), s.MinWidth(138), s.Height(captionHeight), s.Opacity(func() float32 {
			if active.Get() {
				return 1
			}
			return .65
		})).Children(func() {
			ui.Image(mark).Style(s.Size(22))
			text("Tesser", 14, 600, ink)
			ui.Show(func() bool { return d.state.Get() != home }, func() {
				glyph("chevron-right", 12, mist)
				single(d.name(d.current.Peek()), 14, 400, ink)
			})
		})
		ui.Show(func() bool { return d.state.Get() == home && d.page.Get() == "library" }, func() {
			search := ui.SearchField(d.query).Placeholder("搜索设备名称或地址").OnSubmit(func() {
				hosts := d.results(d.library.Peek(), d.query.Peek(), d.ordering.Peek())
				if len(hosts) > 0 {
					d.pick(hosts[0])
				}
			}).Label("搜索设备").Tooltip("搜索设备  (Ctrl + F)").Style(s.Height(32), s.Width(func() float32 { return min(404, size.Get().Width*.39) }), s.Background(paper))
			d.focusSearch = func() { search.Focus() }
			ui.OnCleanup(func() { d.focusSearch = nil })
			ui.Shortcut(ui.Ctrl, ui.KeyF, d.focusSearch)
		})
		ui.Box().DragWindow().Style(s.Width(0), s.Grow(1), s.Height(captionHeight))
		d.windowButtons(false)
	})
}
func (d *desk) paneWidth() func() int {
	size := ui.Current().Size()
	return func() int {
		switch d.navMode.Get() {
		case 1:
			return widePane
		case -1:
			return rail
		}
		if size.Get().Width < 1008 {
			return rail
		}
		return widePane
	}
}
func (d *desk) sidebar() {
	width := d.paneWidth()
	expanded := func() bool { return width() == widePane }
	ui.Column().Style(s.Width(func() float32 { return float32(width()) }), s.NoShrink(true), s.Padding(8, 8, 12, 8), s.Gap(4)).Children(func() {
		ui.ButtonBase().Label("切换导航栏").Tooltip("展开或收起导航栏").Style(s.Size(40), s.Radius(4), s.AlignSelf(s.Start), s.Hover(s.Background(hover)), s.Pressed(s.Background(down)), feedback).OnClick(func() {
			if expanded() {
				d.navMode.Set(-1)
			} else {
				d.navMode.Set(1)
			}
		}).Children(func() { glyph("menu", 16, ink) })
		for _, name := range []string{"全部设备", "我的收藏"} {
			key := "devices"
			if name == "我的收藏" {
				key = "star"
			}
			d.nav(key, name, expanded, func() bool { return d.page.Get() == "library" && d.library.Get() == name }, func() { d.showLibrary(name) }, func() {
				ui.Text(func() string { d.revision.Get(); return strconv.Itoa(len(d.results(name, "", ""))) }).Style(s.FontSize(12), s.TextColor(mist))
			})
		}
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(expanded, func() {
				ui.Dynamic(func() {
					d.revision.Get()
					for i, h := range d.results("全部设备", "", "最近使用") {
						if d.cfg.Computers[h].Last.IsZero() || i >= 5 {
							break
						}
						if i == 0 {
							text("最近连接", 12, 600, mist).Style(s.Padding(20, 12, 8, 12), s.MarginTop(12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(stroke))
						}
						title := d.name(h)
						d.nav(deviceIcon(title), title, expanded, func() bool { return d.page.Get() == "connect" && d.current.Get() == h }, func() {
							if d.page.Peek() != "connect" || d.current.Peek() != h {
								d.pick(h)
							}
						}, nil)
					}
				})
			})
		})
		for _, v := range [][3]string{{"help", "info", "使用帮助"}, {"settings", "settings", "设置"}} {
			d.nav(v[1], v[2], expanded, func() bool {
				page := d.page.Get()
				return page == v[0] || v[0] == "settings" && page == "keyboard"
			}, func() { d.password.Set(""); d.clearError(); d.page.Set(v[0]) }, nil)
		}
	})
}
func (d *desk) nav(key, name string, expanded, active func() bool, action, tail func()) {
	ui.ButtonBase().Label(name).Tooltip(name).AccessSelected(active).OnClick(action).Style(s.Height(40), s.Padding(0, 12, 0, 0), s.Justify(s.Start), s.Radius(4),
		s.Background(func() s.Color {
			if active() {
				return down
			}
			return s.Transparent
		}), s.Hover(s.Background(hover)), s.Pressed(s.Background(down)), feedback).Children(func() {
		ui.Box().Style(s.Width(3), s.Height(16), s.Radius(2), s.MarginRight(9), s.Background(func() s.Color {
			if active() {
				return accent
			}
			return s.Transparent
		}))
		glyph(key, 16, ink)
		ui.Show(expanded, func() {
			single(name, 14, 400, ink).Style(s.MarginLeft(12), s.Grow(1))
			if tail != nil {
				tail()
			}
		})
	})
}
