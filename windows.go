// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"image"
	"log/slog"
	"slices"
	"strings"

	"github.com/LeroChen/Tesser/internal/settings"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// All access is on MyGo's UI thread. Only the library owns the persisted
// configuration. A session never inherits a reference to its mutable map.
type windowSet struct {
	library          *desk
	sessions         map[string]*desk
	input            *desk
	lastRemote       *desk
	hidden, quitting bool
}

func newWindowSet(library *desk) *windowSet {
	g := &windowSet{library: library, sessions: make(map[string]*desk)}
	library.windows = g
	return g
}

func endpoint(h string) string {
	t, err := viewer.ParseURL(h)
	if err != nil {
		return ""
	}
	return strings.ToLower(t.Addr())
}

func (d *desk) remoteFor(h string) *desk {
	if d.windows == nil {
		return nil
	}
	return d.windows.sessions[endpoint(h)]
}
func (d *desk) owner() *desk {
	if d.windows == nil {
		return d
	}
	return d.windows.library
}

func (d *desk) createWindow(o mygo.WindowOptions) {
	d.win = mygo.NewWindow(o)
	d.hwnd = d.win.NativeHandle()
	if e := d.win.SetIcon(markPNG); e != nil {
		slog.Warn("Window icon unavailable", "error", e)
	}
	d.win.OnMaximize(func() {
		d.maximized.Set(true)
		if d.state.Peek() == live {
			d.fastResize()
		}
	})
	d.win.OnUnmaximize(func() { d.maximized.Set(false); d.restoreRemoteWindow() })
}

// Apply Hidden before creating the HWND. Hiding an already visible
// library can briefly flash it and steal focus from a direct connection.
func (g *windowSet) libraryOptions(args []string) mygo.WindowOptions {
	o := g.library.windowOptions()
	g.hidden = g.library.resolveLaunch(args) != ""
	o.Hidden = g.hidden
	return o
}

func (g *windowSet) bindLibrary() {
	d := g.library
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { g.quitting = true })
	mygo.App.OnQuitCanceled(func() { g.quitting = false })
	d.win.OnClose(func(e *mygo.CloseEvent) {
		if g.quitting || len(g.sessions) == 0 {
			return
		}
		// The library can be reopened from any remote or a second launch.
		e.PreventDefault()
		g.hidden = true
		d.password.Set("")
		d.prompt.open.Set(false)
		d.win.Hide()
	})
}

func (d *desk) bringForward() {
	if d.win == nil || d.win.IsDestroyed() {
		return
	}
	if d == d.owner() && d.windows != nil {
		d.windows.hidden = false
	}
	if d.win.IsMinimized() {
		d.win.Restore()
	}
	if !d.win.IsVisible() {
		d.win.Show()
	}
	d.win.Focus()
}

func (d *desk) showDevices() {
	main := d.owner()
	if main == d {
		return
	}
	if d.win != nil && d.win.IsFullScreen() {
		d.win.Minimize()
	}
	main.bringForward()
}

func (g *windowSet) reserve(r connectionRequest) (*desk, bool) {
	k := endpoint(r.host)
	if current := g.sessions[k]; current != nil {
		return current, false
	}
	root := g.library
	cfg := root.cfg
	cfg.Servers = []string{r.host}
	cfg.Computers = map[string]settings.Computer{r.host: root.cfg.Computers[r.host]}
	d := newDesk("", cfg)
	d.windows = g
	d.store = root.store
	d.full.Set(root.full.Peek())
	d.wheelSpeed.Set(root.wheelSpeed.Peek())
	d.clipSync.Set(root.clipSync.Peek())
	d.resolution.Set(root.resolution.Peek())
	d.showStats.Set(root.showStats.Peek())
	d.user.Set(r.user)
	d.remember.Set(r.remember)
	d.state.Set(waiting)
	d.notice.Set("正在连接 Mac…")
	g.sessions[k] = d
	root.refreshDevices()
	return d, true
}

func (d *desk) refreshDevices() { d.revision.Update(func(i int) int { return i + 1 }) }

func (g *windowSet) open(r connectionRequest) {
	d, fresh := g.reserve(r)
	if !fresh {
		d.bringForward()
		return
	}
	d.openRemoteWindow(false)
	d.begin(r)
}

func (d *desk) openRemoteWindow(hidden bool) {
	o := d.windowOptions()
	o.Title = d.name(d.addr.Peek()) + " · Tesser"
	o.FullScreen = d.full.Peek() && d.state.Peek() != signIn
	o.Hidden = hidden
	o.Width, o.Height = 1120, 700
	o.MinWidth, o.MinHeight = 364, 180
	o.Vibrancy = ""
	if d.state.Peek() == signIn {
		o.MinWidth, o.MinHeight = 560, 448
	}
	if !hidden {
		// Keep the new window on the library's display. Stagger adjacent sessions.
		w := d.owner().win
		work := mygo.Screen.DisplayMatching(w.Bounds()).WorkArea
		if work.Width >= 364 && work.Height >= 180 {
			o.Width = min(o.Width, work.Width)
			o.Height = min(o.Height, work.Height)
			offset := ((len(d.windows.sessions) - 1) % 5) * 28
			o.Position = &mygo.Point{X: work.X + min(work.Width-o.Width, (work.Width-o.Width)/2+offset), Y: work.Y + min(work.Height-o.Height, (work.Height-o.Height)/2+offset)}
		}
	}
	d.createWindow(o)
	w := d.win
	w.OnFocus(d.focusRemote)
	w.OnBlur(d.release)
	w.OnMinimize(func() {
		if d.session != nil && d.state.Peek() == live {
			d.session.SetBackground(true)
		}
	})
	w.OnRestore(func() {
		if d.session != nil {
			d.session.SetBackground(false)
			d.restoreRemoteWindow()
			d.focusRemote()
		}
	})
	w.OnResize(func() {
		if d.state.Peek() == live {
			d.clearPosition()
			if d.canvas.Valid() {
				d.canvas.Repaint()
			}
			d.scheduleResize()
		}
	})
	w.OnEnterFullScreen(d.fastResize)
	w.OnLeaveFullScreen(d.restoreRemoteWindow)
	w.OnMove(d.scheduleResize)
	w.OnClosed(func() {
		d.shutdown()
		d.windows.detach(d)
	})
}

// Keep the existing Windows keyboard binding exclusive to the focused
// view. Release held keys on the old Mac before accepting new events.
func (g *windowSet) focus(d *desk) {
	if old := g.input; old != nil && old != d {
		old.release()
	}
	if old := g.lastRemote; old != nil && old != d {
		// A late pasteboard reply from the last Mac must not replace the
		// clipboard of a newly focused session. Switching to Explorer alone
		// still allows explicit copies to finish.
		old.copyID++
		old.clip = clipboardLink{shared: old.clip.shared}
	}
	g.input = d
	g.lastRemote = d
}
func (g *windowSet) detach(d *desk) {
	k := endpoint(d.addr.Peek())
	if g.sessions[k] != d {
		return
	}
	delete(g.sessions, k)
	if g.lastRemote == d {
		g.lastRemote = nil
	}
	if g.input == d {
		g.input = nil
	}
	if g.quitting {
		return
	}
	g.library.refreshDevices()
	if g.hidden && len(g.sessions) == 0 {
		g.library.win.Close()
	}
}

func (d *desk) disconnect() {
	if d.win != nil {
		d.win.Close()
	}
}

// Never navigate away from another device's form when a background dial fails.
func (d *desk) failed(message string) {
	main := d.owner()
	host := d.addr.Peek()
	if main == d || d.windows.quitting {
		return
	}
	if d.fromShortcut || d.windows.hidden {
		d.shutdown()
		d.cfg.Computers[host] = main.cfg.Computers[host]
		d.hideToolbar()
		d.hasCursor.Set(false)
		d.canvas = ui.Element{}
		d.framePixels = image.Point{}
		d.notice.Set(message)
		d.state.Set(signIn)
		d.win.SetAspectRatio(0)
		if d.win.IsFullScreen() {
			d.win.SetFullScreen(false)
		}
		d.win.SetMinimumSize(560, 448)
		if w, h := d.win.ContentSize(); w < 560 || h < 448 {
			d.win.SetContentSize(max(w, 560), max(h, 448))
		}
		main.refreshDevices()
		return
	}
	requirePassword := d.requirePassword
	check := func() {
		if !slices.Contains(main.cfg.Servers, host) {
			return
		}
		if main.remoteFor(host) != nil || main.prompt.open.Peek() {
			return
		}
		main.pickLogin(host, requirePassword)
		main.notice.Set(message)
		main.bringForward()
	}
	show := d.win.IsFocused()
	d.disconnect()
	if show && main.page.Peek() == "library" && !main.prompt.open.Peek() {
		check()
	} else {
		if show {
			main.bringForward()
		}
		main.win.Update(func() {
			if main.win.IsDestroyed() || main.libraryUI == nil {
				return
			}
			toastAction(main.libraryUI, "error", main.name(host)+" · "+message, "查看", check)
		})
	}
}
