// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func single(t string, size, weight int, c s.Color) ui.Element {
	return text(t, size, weight, c).Style(s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
}
func (d *desk) clearError() { d.notice.Set("") }
func (d *desk) warning()    { alert(d.notice) }
func (d *desk) showLibrary(name string) {
	d.password.Set("")
	d.clearError()
	d.query.Set("")
	d.library.Set(name)
	d.page.Set("library")
}
func (d *desk) back() {
	if d.prompt.open.Peek() {
		d.prompt.open.Set(false)
		return
	}
	switch d.page.Peek() {
	case "keyboard":
		d.page.Set("settings")
	case "edit":
		if d.fromLibrary || d.remoteFor(d.current.Peek()) != nil {
			d.clearError()
			d.page.Set("library")
			return
		}
		d.pick(d.current.Peek())
	case "library":
		d.query.Set("")
	default:
		d.password.Set("")
		d.clearError()
		d.page.Set("library")
	}
}
func (d *desk) homeView() {
	d.libraryUI = ui.Current()
	d.deviceDialog()
	ui.Shortcut(0, ui.KeyEscape, d.back)
	ui.Shortcut(ui.Alt, ui.KeyLeft, d.back)
	ui.Shortcut(ui.Ctrl, ui.KeyN, func() {
		if d.page.Peek() != "add" {
			d.edit("")
		}
	})
	ui.Row().Style(s.Align(s.Stretch), s.Width(s.Percent(100)), s.Grow(1), s.MinHeight(0)).Children(func() {
		d.sidebar()
		ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Radius(8, 0, 0, 0), s.Background(surface), s.BorderWidth(1, 0, 0, 1), s.BorderColor(stroke)).Children(func() {
			ui.Dynamic(func() {
				switch d.page.Get() {
				case "library":
					d.deviceLibrary()
				case "settings":
					pageContent(704, d.settingsPage)
				case "keyboard":
					pageContent(704, d.keyboardPage)
				case "help":
					pageContent(704, d.helpPage)
				case "connect":
					d.connection(d.current.Get())
				default:
					pageContent(600, d.editor)
				}
			})
		})
	})
}
func pageContent(width int, content func()) {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Padding(24)).Children(func() {
			ui.Column().Style(s.Width(s.Percent(100)), s.MaxWidth(width), s.Gap(18), entrance).Children(content)
		})
	})
}
func deviceIcon(title string) string {
	if strings.Contains(strings.ToLower(title), "book") {
		return "laptop"
	}
	return "monitor"
}
func coverIndex(title string, choice int) int {
	if choice >= 1 && choice <= len(covers) {
		return choice - 1
	}
	if deviceIcon(title) == "laptop" {
		return 1
	}
	if strings.Contains(strings.ToLower(title), "studio") {
		return 2
	}
	return 0
}
func (d *desk) results(section, search, order string) []string {
	q := strings.ToLower(strings.TrimSpace(search))
	var hosts []string
	for _, h := range d.cfg.Servers {
		if section == "我的收藏" && !d.cfg.Computers[h].Favorite {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(d.name(h)+" "+cleanAddress(h)), q) {
			hosts = append(hosts, h)
		}
	}
	slices.SortStableFunc(hosts, func(a, b string) int {
		if order == "设备名称" {
			return strings.Compare(strings.ToLower(d.name(a)), strings.ToLower(d.name(b)))
		}
		return d.cfg.Computers[b].Last.Compare(d.cfg.Computers[a].Last)
	})
	return hosts
}
func (d *desk) deviceLibrary() {
	ctx := ui.Current()
	size := ctx.Size()
	pane := d.paneWidth()
	// Only refresh the time labels. Leave keyboard focus and scroll intact.
	minute := ui.NewSignal(0)
	var tick func()
	var cancel func()
	tick = func() {
		minute.Update(func(n int) int { return n + 1 })
		cancel = ctx.After(time.Minute, tick)
	}
	cancel = ctx.After(time.Minute, tick)
	ui.OnCleanup(func() { cancel() })
	visible := ui.NewMemoFunc(func() []string { d.revision.Get(); return d.results(d.library.Get(), d.query.Get(), d.ordering.Get()) }, nil)
	row(8).Style(s.Padding(22, 28, 18, 28)).Children(func() {
		ui.Text(d.library).Style(s.FontSize(28), s.FontWeight(600), s.TextColor(ink))
		ui.Spacer()
		matches := func() int { return len(visible.Get()) }
		ui.Show(func() bool { return matches() > 1 }, func() {
			ui.Select(d.ordering, []string{"最近使用", "设备名称"}).Label("排序方式").OnChange(d.save).Style(s.Width(118), s.MinWidth(118), s.Height(32), s.Background(paper))
		})
		ui.Show(func() bool { return matches() > 0 }, func() {
			row(0).Style(s.BorderWidth(1), s.BorderColor(stroke), s.Radius(4), s.Background(paper)).Children(func() {
				for _, v := range [][2]string{{"grid", "网格视图"}, {"list", "列表视图"}} {
					list := v[0] == "list"
					active := func() bool { return list == d.listMode.Get() }
					ui.ButtonBase().Label(v[1]).Tooltip(v[1]).AccessSelected(active).OnClick(func() { d.listMode.Set(list); d.save() }).Style(s.Width(34), s.Height(30), s.Radius(3), s.Background(func() s.Color {
						if active() {
							return pale
						}
						return s.Transparent
					}), s.Hover(s.Background(hover)), s.Pressed(s.Background(down)), feedback).Children(func() {
						glyph(v[0], 16, ink).Style(s.TextColor(func() s.Color {
							if active() {
								return accent
							}
							return mist
						}))
					})
				}
			})
		})
		ui.ButtonBase().Label("添加 Mac").Tooltip("添加 Mac  (Ctrl + N)").OnClick(func() { d.edit("") }).Style(s.Height(32), s.Gap(8), s.Radius(4), s.Padding(0, 14), s.MarginLeft(4), s.Background(accent), s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Background(s.Palette.AccentPressed)), feedback).Children(func() { glyph("plus", 14, onAccent); text("添加 Mac", 14, 500, onAccent) })
	})
	d.warning()
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Dynamic(func() {
			hosts := visible.Get()
			list := d.listMode.Get()
			available := int(size.Get().Width) - pane() - 57
			cols := max(1, min(len(hosts), (available+16)/280))
			if list {
				cols = 1
			}
			tileWidth := (available+16)/cols - 16
			if !list {
				if len(d.cfg.Servers) == 1 && available >= 622 {
					tileWidth = min(790, tileWidth)
				} else {
					tileWidth = min(416, tileWidth)
				}
			}
			ui.Column().Style(s.Padding(4, 28, 24, 28), s.Gap(16)).Children(func() {
				if len(hosts) == 0 {
					heading, line, key := "没有匹配的设备", "试试其他设备名称或地址。", "search"
					if strings.TrimSpace(d.query.Peek()) == "" {
						heading, line, key = "还没有收藏", "在设备库点击星标，即可在这里快速找到常用的 Mac。", "star"
						if d.library.Peek() == "全部设备" {
							heading, line, key = "添加第一台 Mac", "在 Mac 的系统设置中打开屏幕共享，再添加设备。", "monitor"
						}
					}
					ui.Column().Style(s.Align(s.Center), s.Gap(12), s.MarginTop(84)).Children(func() {
						if key == "monitor" {
							machine("Mac mini", 204, 140, covers[0])
						} else {
							ui.Box().Style(s.Size(72), s.Radius(36), s.Background(pale), s.Align(s.Center), s.Justify(s.Center), entrance).Children(func() { glyph(key, 30, accent) })
						}
						text(heading, 20, 600, ink)
						text(line, 14, 400, mist)
						if key == "monitor" {
							ui.PrimaryButton("添加第一台设备").Style(s.MarginTop(8)).OnClick(func() { d.edit("") })
						} else if key == "search" {
							ui.Button("清除搜索").OnClick(func() {
								d.query.Set("")
								if d.focusSearch != nil {
									d.focusSearch()
								}
							})
						} else {
							ui.Button("查看全部设备").OnClick(func() { d.showLibrary("全部设备") })
						}
					})
				}
				for i := 0; i < len(hosts); i += cols {
					row(16).Style(s.Justify(s.Start)).Children(func() {
						for _, h := range hosts[i:min(i+cols, len(hosts))] {
							d.tile(h, list, tileWidth, minute)
						}
					})
				}
			})
		})
	})
}
func hintForDevice(h string, active *desk) string {
	if active != nil {
		return "切换到已有窗口 · " + cleanAddress(h)
	}
	return "查看连接详情 · " + cleanAddress(h)
}

func sessionStatus(active *desk) {
	ui.Dynamic(func() {
		if active.state.Get() == live {
			c := tone("#137449", "#83dead")
			row(5).Style(s.Padding(3, 8), s.Radius(11), s.Background(tone("#e1f5eb", "#153d32"))).Children(func() {
				ui.Box().Style(s.Size(7), s.Background(c), s.Radius(4))
				text("已连接", 12, 600, c)
			})
		} else if active.state.Get() == signIn {
			ui.Box().Style(s.Size(7), s.Background(mist), s.Radius(4))
			text("等待登录", 12, 500, mist)
		} else {
			ui.Box().Style(s.Size(7), s.Background(accent), s.Radius(4))
			text("连接中", 12, 500, accent)
		}
	})
}

func lastSeen(t time.Time) string {
	if t.IsZero() {
		return "尚未连接"
	}
	mins := int(time.Since(t).Minutes())
	switch {
	case mins < 1:
		return "刚刚连接"
	case mins < 60:
		return fmt.Sprintf("%d 分钟前", mins)
	case mins < 24*60:
		return fmt.Sprintf("%d 小时前", mins/60)
	default:
		return t.Local().Format("2006/01/02")
	}
}
func (d *desk) tile(h string, list bool, width int, minute *ui.Signal[int]) {
	ctx := ui.Current()
	name := d.name(h)
	info := d.cfg.Computers[h]
	idx := coverIndex(name, info.Cover)
	wall := d.wallpaper(h)
	key, fav := "star", "收藏"
	if info.Favorite {
		key, fav = "starred", "取消收藏"
	}
	toggle := func() {
		c := d.cfg.Computers[h]
		c.Favorite = !c.Favorite
		d.cfg.Computers[h] = c
		d.revision.Update(func(i int) int { return i + 1 })
		d.save()
	}
	active := d.remoteFor(h)
	quick := d.savedFor(h, info.Username)
	action, hint := "连接", "打开连接页"
	if active != nil {
		action, hint = "切回", "切换到已有窗口"
	} else if quick {
		action, hint = "直连", "使用已保存的账户和当前设置连接"
	}
	activate := func() { d.activateDevice(h) }
	shortcuts := d.shortcutMenu(h)
	menu := func(m *ui.Menu) {
		if active != nil {
			m.Item("切回窗口").OnClick(activate)
		} else if quick {
			m.Item("直接连接").OnClick(activate)
		}
		if active == nil {
			m.Item("打开连接页").OnClick(func() { d.pick(h) })
		}
		shortcuts(m)
		m.Separator()
		m.Item(fav).OnClick(toggle)
		m.Item("复制地址").OnClick(func() {
			ctx.WriteClipboardThen(cleanAddress(h), func(err error) {
				if err != nil {
					problem(ctx, "无法复制地址，请重试。")
					return
				}
				success(ctx, "已复制设备地址")
			})
		})
		m.Submenu("更换封面", func(m *ui.Menu) {
			for i, label := range coverNames {
				m.Item(label).Radio(idx == i && info.CoverJPEG == "").OnClick(func() {
					if idx == i && info.CoverJPEG == "" {
						return
					}
					oldCover, oldPhoto := info.Cover, info.CoverJPEG
					d.changeCover(h, i+1, "")
					toastAction(ctx, "success", "封面已更新", "撤销", func() {
						if c, ok := d.cfg.Computers[h]; ok && c.Cover == i+1 && c.CoverJPEG == "" {
							d.changeCover(h, oldCover, oldPhoto)
						}
					})
				})
			}
		})
		m.Item("编辑设备").OnClick(func() { d.edit(h) })
		if active == nil {
			m.Separator()
			m.Item("移除设备…").Danger().OnClick(func() { d.askDevice(h, removeMac) })
		}
	}
	seen := func() {
		if active != nil {
			sessionStatus(active)
			return
		}
		glyph("clock", 13, mist)
		ui.Text(func() string { minute.Get(); return lastSeen(info.Last) }).Style(s.FontSize(12), s.TextColor(mist)).Tooltip(func() string {
			if info.Last.IsZero() {
				return "尚未连接"
			}
			return "上次连接  " + info.Last.Local().Format("2006/01/02 15:04")
		})
	}
	if !list && width > 416 {
		d.featuredDevice(h, width, quick, activate, menu, seen, toggle)
		return
	}
	ui.Column().ContextMenu(menu).Style(s.Width(width), s.Radius(9), s.BorderWidth(1), s.BorderColor(stroke), s.Background(paper),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 5, Color: s.RGBA(15, 24, 57, .05)}),
		s.Hover(s.BorderColor(tone("#b2c3da", "#67798e")), s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(14, 31, 64, .11)})), feedback).Children(func() {
		ui.ButtonBase().Label(name).Tooltip(hintForDevice(h, active)).OnClick(func() { d.pick(h) }).Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Radius(8), s.Cursor(s.CursorPointer), s.Pressed(s.Background(pale)), s.Hover(s.Background(tone("#fcfdff", "#373940"))), feedback).Children(func() {
			if !list {
				height := min(180, max(120, int(float64(width)*.445)))
				ui.Image(wall).Fit(ui.Cover).Style(s.Width(width-2), s.Height(height), s.Radius(8, 8, 0, 0))
			}
			line := row(14)
			if list {
				line.Style(s.Padding(13, 16))
			} else {
				line.Style(s.Padding(14, 18, 0, 18))
			}
			line.Children(func() {
				if list {
					ui.Image(wall).Fit(ui.Cover).Style(s.Size(76, 50), s.Radius(5))
				}
				ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(4)).Children(func() {
					single(name, 16, 600, ink)
					if list && width <= 550 && active != nil {
						row(6).Children(seen)
					} else {
						single(cleanAddress(h), 13, 400, mist)
					}
				})
				if list {
					if width > 550 {
						row(6).Children(seen)
					}
					ui.Box().Style(s.Width(158))
				} else {
					ui.Box().Style(s.Width(30))
				}
			})
			if !list {
				row(6).Style(s.Height(52), s.Padding(0, 18)).Children(seen)
			}
		})
		btn := ui.ButtonBase().Label(action+" "+name).Tooltip(hint).OnClick(activate).Style(s.Position(s.Absolute), s.Bottom(11), s.Right(14), s.Height(31), s.Padding(0, 12), s.Gap(8), s.Radius(5), s.Background(pale), s.Hover(s.Background(tone("#d8e7ff", "#344e6c"))), s.Pressed(s.Background(down)), feedback)
		if list {
			btn.Style(s.Bottom(23), s.Right(90))
		}
		buttonInk := accent
		if quick || active != nil {
			buttonInk = onAccent
			btn.Style(s.Background(accent), s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Background(s.Palette.AccentPressed)))
		}
		btn.Children(func() { text(action, 14, 500, buttonInk); glyph("arrow", 13, buttonInk) })
		more := ui.ButtonBase().Label("更多操作 "+name).Tooltip("更多操作").Menu(menu).Style(s.Position(s.Absolute), s.Bottom(58), s.Right(12), s.Size(32), s.Radius(4), s.Hover(s.Background(hover)), s.Pressed(s.Background(down)), feedback)
		if list {
			more.Style(s.Bottom(22))
		}
		more.Children(func() { glyph("more", 16, ink) })
		label := fav + " " + name
		star := ui.ButtonBase().Label(label).Tooltip(label).OnClick(toggle).Style(s.Position(s.Absolute), s.Top(12), s.Right(12), s.Size(32), s.Radius(16), feedback)
		if list {
			star.Style(s.Top(22), s.Right(48), s.Radius(4), s.Hover(s.Background(hover)), s.Pressed(s.Background(down)))
		} else {
			star.Style(s.Background(s.LightDark(s.RGBA(255, 255, 255, .87), s.RGBA(26, 30, 45, .80))), s.Hover(s.Background(paper)), s.Pressed(s.Background(pale)))
		}
		star.Children(func() {
			if info.Favorite {
				glyph(key, 16, accent)
			} else {
				glyph(key, 16, ink)
			}
		})
	})
}
