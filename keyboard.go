// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"time"

	"github.com/LeroChen/Tesser/internal/win32"
	"github.com/LeroChen/Tesser/viewer/keymap"
)

type keyboardState struct {
	kb             *keymap.Keyboard
	altGr          *time.Timer
	clipKeys       clipboardKeys
	releaseCommand func()
	releaseInput   func()
	localKeys      map[uint32]bool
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
			problem(d.sessionUI, "无法接管 Win 键，部分 Command 快捷键可能由 Windows 处理。")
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
	d.clip.menuUntil = time.Time{}
	d.clip.interrupted = true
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
	if d.session == nil {
		d.clipKeys = clipboardKeys{}
		clear(d.localKeys)
		return
	}
	for _, k := range keys {
		if !d.localKeys[k.Code] {
			d.clipKeys.forward(k, false, nil, d.session.Key)
		}
	}
	clear(d.localKeys)
	d.clipKeys = clipboardKeys{}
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
		if k.Down {
			d.clip.interrupted = true
		}
		if d.shortcut(k) {
			continue
		}
		d.clipKeys.forward(k, d.clipSync.Peek(), d.clipboardAction, d.session.Key)
	}
}

// Decide ownership on the first press. Repeats and release must stay
// with the same recipient even if the modifier keys change mid-press.
func (d *desk) shortcut(k keymap.Event) bool {
	if d.localKeys[k.Code] {
		if !k.Down {
			delete(d.localKeys, k.Code)
		}
		return true
	}
	if !k.Down {
		return false
	}
	if _, sent := d.clipKeys.held[k.Code]; sent {
		return false
	}
	var action func()
	switch {
	case k.KeySym == keymap.XK_F1+10 && len(d.clipKeys.held) == 0:
		action = d.toggleFull
	case len(d.clipKeys.held) == 2:
		var ctrl, alt bool
		for _, held := range d.clipKeys.held {
			switch held.KeySym {
			case keymap.XK_Control_L, keymap.XK_Control_R:
				ctrl = true
			case keymap.XK_Alt_L, keymap.XK_Alt_R:
				alt = true
			}
		}
		if ctrl && alt {
			switch k.KeySym {
			case keymap.XK_Return, keymap.XK_KP_Enter:
				action = d.toggleFull
			case keymap.XK_M, keymap.XK_m:
				action = d.toggleToolbar
			}
		}
	}
	if action == nil {
		return false
	}
	if d.localKeys == nil {
		d.localKeys = make(map[uint32]bool)
	}
	d.localKeys[k.Code] = true
	if d.win == nil {
		action()
		return true
	}
	// A Win32 message hook runs outside the normal MyGo event dispatch.
	// Post only local UI work and discard it if the session has changed.
	conn := d.session
	d.win.Update(func() {
		if d.session == conn && d.state.Peek() == live {
			action()
		}
	})
	return true
}
