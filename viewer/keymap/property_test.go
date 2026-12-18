// Property-based tests covering historical keymap bug fixes and O(1) UCS table invariants.
// SPDX-License-Identifier: GPL-2.0-or-later

package keymap

import (
	"math/rand/v2"
	"testing"
)

// TestPropertyHeldModifierNoRepeats turns commit 0f8b02f (#86: send one press
// for a held modifier, not Windows' repeats) into a randomized property test.
func TestPropertyHeldModifierNoRepeats(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x86, 0x0f8b02f))
	type modSpec struct {
		vk   uint16
		scan uint16
		ext  bool
	}
	mods := []modSpec{
		{VK_SHIFT, 0x2a, false},
		{VK_SHIFT, 0x36, false},
		{VK_CONTROL, 0x1d, false},
		{VK_CONTROL, 0x1d, true},
		{VK_MENU, 0x38, false},
		{VK_LWIN, 0x5b, true},
		{VK_CAPITAL, 0x3a, false},
	}
	for trial := range 200 {
		kb := NewKeyboard(usLayout())
		m := mods[rng.IntN(len(mods))]
		repeats := 1 + rng.IntN(20)
		presses := 0
		for i := range repeats {
			evs := kb.Handle(at(down(m.vk, m.scan, m.ext), uint32(100+i*30)))
			for _, ev := range evs {
				if ev.Down {
					presses++
				}
			}
		}
		if presses != 1 {
			t.Fatalf("trial %d (vk=0x%x, repeats=%d): got %d presses, want exactly 1", trial, m.vk, repeats, presses)
		}
		evs := kb.Handle(at(up(m.vk, m.scan, m.ext), 2000))
		releases := 0
		for _, ev := range evs {
			if !ev.Down {
				releases++
			}
		}
		if releases != 1 {
			t.Fatalf("trial %d (vk=0x%x): got %d releases, want 1", trial, m.vk, releases)
		}
	}
}

// TestPropertyLetterRepeatsPassThrough verifies non-modifier keys continue
// emitting press events on every auto-repeat (complement of 0f8b02f).
func TestPropertyLetterRepeatsPassThrough(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x86, 0x1234))
	letters := []struct {
		vk   uint16
		scan uint16
	}{
		{'A', 0x1e}, {'B', 0x30}, {'C', 0x2e}, {'Z', 0x2c}, {'0', 0x0b},
	}
	for trial := range 100 {
		kb := NewKeyboard(usLayout())
		l := letters[rng.IntN(len(letters))]
		repeats := 2 + rng.IntN(10)
		presses := 0
		for i := range repeats {
			evs := kb.Handle(at(down(l.vk, l.scan, false), uint32(100+i*30)))
			for _, ev := range evs {
				if ev.Down {
					presses++
				}
			}
		}
		if presses != repeats {
			t.Fatalf("trial %d: got %d presses for %d repeats", trial, presses, repeats)
		}
	}
}

func TestUnicodePlanes(t *testing.T) {
	for _, cp := range []uint32{0x4e00, 0x1f680, 0x2277, 0x0305, 0x3400} {
		if got := UCSToKeysym(cp); got != 0x1000000+cp {
			t.Fatal(cp, got)
		}
	}
}
