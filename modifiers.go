// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"slices"
	"strings"

	"github.com/LeroChen/Tesser/internal/settings"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"github.com/egoist/mygo/ui"
)

const (
	commandKey = iota
	optionKey
	controlKey
)

// Indexed by Mac role, with values indexing the physical Windows keys.
type modifierLayout [3]int

var (
	physicalKeys     = []string{"Win", "Alt", "Ctrl"}
	defaultModifiers = modifierLayout{0, 1, 2}
	modifierSymbols  = [3][2]uint32{
		{keymap.XK_Super_L, keymap.XK_Super_R},
		{keymap.XK_Alt_L, keymap.XK_Alt_R},
		{keymap.XK_Control_L, keymap.XK_Control_R},
	}
)

func loadModifiers(cfg settings.ModifierKeys) modifierLayout {
	var m modifierLayout
	for role, name := range []string{cfg.Command, cfg.Option, cfg.Control} {
		key := slices.Index(physicalKeys, name)
		if key < 0 || slices.Contains(m[:role], key) {
			return defaultModifiers
		}
		m[role] = key
	}
	return m
}

func (m modifierLayout) config() settings.ModifierKeys {
	return settings.ModifierKeys{Command: m.key(commandKey), Option: m.key(optionKey), Control: m.key(controlKey)}
}

func (m modifierLayout) assign(role, key int) modifierLayout {
	other := slices.Index(m[:], key)
	m[role], m[other] = m[other], m[role]
	return m
}

func (m modifierLayout) key(role int) string { return physicalKeys[m[role]] }

// The viewer translates Option to the Mac wire symbol after local shortcut
// handling. Keep scan codes, key sides, Shift and AltGr intact here.
func (m modifierLayout) remote(symbol uint32) uint32 {
	for role, key := range m {
		for side, physical := range modifierSymbols[key] {
			if symbol == physical {
				return modifierSymbols[role][side]
			}
		}
	}
	return symbol
}

// A single preference keeps copy and paste paired. These are physical
// Windows modifiers, independent of the Mac modifier assignments.
type clipboardBinding struct {
	id   string
	mods ui.Modifiers
}

var clipboardBindings = []clipboardBinding{
	{"Ctrl+Alt", ui.Ctrl | ui.Alt},
	{"Ctrl+Shift", ui.Ctrl | ui.Shift},
	{"Ctrl+Alt+Shift", ui.Ctrl | ui.Alt | ui.Shift},
	{"Menu", 0},
}

func loadClipboardShortcut(id string) clipboardBinding {
	for _, binding := range clipboardBindings {
		if binding.id == id {
			return binding
		}
	}
	return clipboardBindings[0]
}

func (b clipboardBinding) title() string {
	if b.mods == 0 {
		return "仅用菜单"
	}
	return strings.ReplaceAll(b.id, "+", " + ")
}

func (b clipboardBinding) instruction(letter, name string) string {
	if b.mods == 0 {
		return "选择「剪贴板 → " + name + "」"
	}
	return "按 " + b.title() + " + " + letter
}
