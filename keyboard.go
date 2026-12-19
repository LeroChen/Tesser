// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"time"

	"github.com/LeroChen/Tesser/internal/win32"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"github.com/egoist/mygo/ui"
)

type keyboardState struct {
	modifiers         *ui.Signal[modifierLayout]
	clipboardShortcut *ui.Signal[clipboardBinding]
	chordClipboard    ui.Modifiers
	chord             modifierLayout
	kb                *keymap.Keyboard
	altGr             *time.Timer
	held              map[uint32]uint32 // physical keys currently forwarded to the Mac
	queuedClipboard   func()
	releaseCommand    func()
	releaseInput      func()
	localKeys         map[uint32]bool
}

func (d *desk) focusRemote() {
	if d.session == nil || d.state.Peek() != live || d.releaseInput != nil || d.win == nil || !d.win.IsFocused() {
		return
	}
	if d.windows != nil {
		d.windows.focus(d)
	}
	uninstall, err := win32.Install(d.hwnd, d.key)
	if err != nil {
		problem(d.sessionUI, "键盘初始化失败，请重新打开此连接。")
		return
	}
	d.releaseInput = uninstall
	release, err := win32.GrabCommand(d.hwnd)
	if err != nil {
		d.win.Update(func() {
			problem(d.sessionUI, "无法接管 Win 键，部分组合键可能由 Windows 处理。")
		})
		return
	}
	d.releaseCommand = release
}

func (d *desk) release() {
	if d.windows != nil && d.windows.input == d {
		d.windows.input = nil
	}
	if d.releaseInput != nil {
		d.releaseInput()
		d.releaseInput = nil
	}
	d.cancelAltGr()
	d.detachCopy()
	if d.releaseCommand != nil {
		d.releaseCommand()
		d.releaseCommand = nil
	}
	d.clearPosition()
	if d.wheelTimer != nil {
		d.wheelTimer.Stop()
		d.wheelTimer = nil
	}
	d.wheel = wheelMotion{}
	keys := d.kb.Reset()
	if d.fromEdge {
		d.hideToolbar()
	}
	d.atEdge = false
	clear(d.held)
	if d.session != nil {
		for _, k := range keys {
			if !d.localKeys[k.Code] {
				d.session.Key(k.Code, d.chord.remote(k.KeySym), false)
			}
		}
	}
	clear(d.localKeys)
	if d.session == nil {
		return
	}
	if d.buttons != 0 {
		d.buttons = 0
		d.sendPosition()
	}
}
func (d *desk) cancelAltGr() {
	if d.altGr != nil {
		d.altGr.Stop()
		d.altGr = nil
	}
}
func (d *desk) key(event keymap.WinKey) bool {
	active := d.session
	if active == nil || d.state.Peek() != live || d.windows != nil && d.windows.input != d || d.win != nil && !d.win.IsFocused() {
		return false
	}
	d.cancelAltGr()
	keys := d.kb
	d.sendKeys(keys.Handle(event))
	ticket, waiting := keys.AltGrTimer()
	if waiting && d.win != nil {
		post := d.win.Update
		d.altGr = time.AfterFunc(100*time.Millisecond, func() {
			post(func() {
				if d.session != active || d.kb != keys {
					return
				}
				d.sendKeys(keys.ExpireAltGr(ticket))
			})
		})
	}
	return true
}

func (d *desk) sendKeys(events []keymap.Event) {
	for _, k := range events {
		if d.localKeys[k.Code] {
			if !k.Down {
				delete(d.localKeys, k.Code)
			}
		} else if k.Down {
			d.keyDown(k)
		} else {
			delete(d.held, k.Code)
			d.session.Key(k.Code, d.chord.remote(k.KeySym), false)
		}
		// Ctrl and Alt may map to any pair of Mac modifiers. Don't send a
		// synthetic Command chord until the entire physical chord is up.
		if d.queuedClipboard != nil && len(d.held)+len(d.localKeys) == 0 {
			run := d.queuedClipboard
			d.queuedClipboard = nil
			d.postShortcut(run)
		}
	}
}

func (d *desk) keyDown(k keymap.Event) {
	if d.held == nil {
		d.held = make(map[uint32]uint32)
		d.localKeys = make(map[uint32]bool)
	}
	if _, repeated := d.held[k.Code]; !repeated {
		if len(d.held)+len(d.localKeys) == 0 {
			d.chord = d.owner().modifiers.Peek()
			d.chordClipboard = d.owner().clipboardShortcut.Peek().mods
		}
		// Alt can precede the Windows task switcher. A modifier alone
		// doesn't change a Finder selection.
		if k.KeySym == keymap.XK_Alt_L || k.KeySym == keymap.XK_Alt_R {
			d.queuedClipboard = nil
		} else {
			d.interruptCopy()
		}
		if action, clipboard := d.shortcut(k.KeySym); action != nil {
			d.localKeys[k.Code] = true
			if clipboard {
				d.queuedClipboard = action
			} else {
				d.postShortcut(action)
			}
			return
		}
		if len(d.held) == 1 && len(d.localKeys) == 0 {
			for _, sym := range d.held {
				if mod := d.chord.remote(sym); mod == keymap.XK_Super_L || mod == keymap.XK_Super_R {
					if !d.nativeClipboard(k.KeySym | 0x20) {
						d.localKeys[k.Code] = true
						return
					}
				}
			}
		}
	}
	d.held[k.Code] = k.KeySym
	d.session.Key(k.Code, d.chord.remote(k.KeySym), true)
}

// Session commands use physical keys, independently of the Mac layout.
func (d *desk) shortcut(sym uint32) (action func(), clipboard bool) {
	if len(d.localKeys) != 0 {
		return nil, false
	}
	if sym == keymap.XK_F1+10 && len(d.held) == 0 {
		return d.toggleFull, false
	}
	if len(d.held) < 2 || len(d.held) > 3 {
		return nil, false
	}
	var mods ui.Modifiers
	for _, held := range d.held {
		var m ui.Modifiers
		switch held {
		case keymap.XK_Control_L, keymap.XK_Control_R:
			m = ui.Ctrl
		case keymap.XK_Alt_L, keymap.XK_Alt_R:
			m = ui.Alt
		case keymap.XK_Shift_L, keymap.XK_Shift_R:
			m = ui.Shift
		default:
			return nil, false
		}
		if mods&m != 0 {
			return nil, false
		}
		mods |= m
	}
	if mods == ui.Ctrl|ui.Alt {
		switch sym {
		case keymap.XK_Return, keymap.XK_KP_Enter:
			return d.toggleFull, false
		case keymap.XK_M, keymap.XK_m:
			return d.toggleToolbar, false
		}
	}
	if mods == d.chordClipboard {
		switch sym {
		case 'C', 'c':
			return d.copyToWindows, true
		case 'V', 'v':
			return d.pasteFromWindows, true
		}
	}
	return nil, false
}

func (d *desk) postShortcut(action func()) {
	if d.win == nil {
		action()
		return
	}
	conn := d.session
	d.win.Update(func() {
		if d.session == conn && d.state.Peek() == live {
			action()
		}
	})
}
