// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"encoding/binary"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LeroChen/Tesser/internal/settings"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"github.com/egoist/mygo/ui"
)

func TestModifierSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	d := newDesk(path, sample())
	g := newWindowSet(d)
	session, _ := g.reserve(connectionRequest{host: "mac-mini.local"})
	tt := ui.NewTester(d.view, 1056, 692)
	defer tt.Close()
	tt.Frame()
	pressControl(t, tt, "设置")
	snap(t, tt, "key-settings")
	pressControl(t, tt, "键盘与快捷键")
	snap(t, tt, "keyboard")
	pressControl(t, tt, "Command 设为 Alt")
	if d.modifiers.Peek() != (modifierLayout{1, 0, 2}) || session.owner().modifiers.Peek().key(commandKey) != "Alt" {
		t.Fatal("Alt swap not applied to open session", d.modifiers.Peek())
	}
	pressControl(t, tt, "跨设备快捷键")
	pressControl(t, tt, "Ctrl + Shift")
	if savedConfig(t, path).ClipboardShortcut != "Ctrl+Shift" || session.owner().clipboardShortcut.Peek().mods != ui.Ctrl|ui.Shift {
		t.Fatal("shortcut preference not applied")
	}
	snap(t, tt, "keyboard-shift")
	pressControl(t, tt, "Command 设为 Ctrl")
	pressControl(t, tt, "Option 设为 Alt")
	want := modifierLayout{2, 1, 0}
	if d.modifiers.Peek() != want || newDesk(path, savedConfig(t, path)).modifiers.Peek() != want {
		t.Fatal("layout was not saved", d.modifiers.Peek())
	}
	tt.Resize(740, 612)
	tt.SetDark(true)
	snap(t, tt, "keyboard-dark")
	if err := tt.Focus("Command 设为 Ctrl"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if d.modifiers.Peek() != (modifierLayout{1, 2, 0}) {
		t.Fatal("keyboard navigation", d.modifiers.Peek())
	}
	pressControl(t, tt, "恢复默认")
	if d.modifiers.Peek() != defaultModifiers || loadModifiers(savedConfig(t, path).ModifierKeys) != defaultModifiers || savedConfig(t, path).ClipboardShortcut != "Ctrl+Alt" || session.owner().clipboardShortcut.Peek() != clipboardBindings[0] {
		t.Fatal("reset failed")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if d.page.Peek() != "settings" || len(tt.Untracked()) != 0 {
		t.Fatal(d.page.Peek(), tt.Untracked())
	}
}

func TestModifierPermutations(t *testing.T) {
	for _, cfg := range []settings.ModifierKeys{{}, {Command: "Alt", Option: "Alt", Control: "Ctrl"}, {Command: "A", Option: "Win", Control: "Ctrl"}} {
		if loadModifiers(cfg) != defaultModifiers {
			t.Fatal("bad configuration accepted", cfg)
		}
	}
	for _, m := range []modifierLayout{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		if loadModifiers(m.config()) != m {
			t.Fatal("round trip", m)
		}
		for role, key := range m {
			for side, physical := range modifierSymbols[key] {
				got := m.remote(physical)
				if got != modifierSymbols[role][side] {
					t.Fatal("mapping", m, role, physical, got)
				}
			}
		}
		for _, sym := range []uint32{'a', keymap.XK_Shift_R, keymap.XK_ISO_Level3_Shift, keymap.XK_Return} {
			if m.remote(sym) != sym {
				t.Fatal("non-modifier changed", sym)
			}
		}
		d := newDesk("", sample())
		d.session = &viewer.Session{}
		d.modifiers.Set(m)
		d.sendKeys([]keymap.Event{{Code: 29, KeySym: keymap.XK_Control_L, Down: true}, {Code: 56, KeySym: keymap.XK_Alt_L, Down: true}, {Code: 50, KeySym: 'm', Down: true}})
		if !d.toolbar.Peek() || !d.localKeys[50] {
			t.Fatal("local shortcut lost", m)
		}
	}
}

func TestModifierChangeWhileHeld(t *testing.T) {
	conn, next := observeClipboardInput(t)
	root := newDesk("", sample())
	d, _ := newWindowSet(root).reserve(connectionRequest{host: "mac-mini.local"})
	d.session = conn
	d.state.Set(live)
	root.modifiers.Set(modifierLayout{1, 0, 2})
	alt := keymap.WinKey{VK: keymap.VK_MENU, Scan: 0x38}
	d.windows.input = d
	if !d.key(alt) {
		t.Fatal("initial key was not routed to the session")
	}
	root.modifiers.Set(defaultModifiers)
	d.release()
	d.windows.input = d
	if !d.key(alt) {
		t.Fatal("new chord was not routed to the session")
	}
	alt.Up = true
	d.key(alt)
	var got []int
	for range 4 {
		p := next()
		if len(p) != 8 || p[0] != 4 {
			t.Fatal("expected key", p)
		}
		k := int(binary.BigEndian.Uint32(p[4:]))
		if p[1] == 0 {
			k = -k
		}
		got = append(got, k)
	}
	if !slices.Equal(got, []int{keymap.XK_Super_L, -keymap.XK_Super_L, keymap.XK_Meta_L, -keymap.XK_Meta_L}) {
		t.Fatal("unbalanced release", got)
	}
}
