package main

import (
	"testing"
	"time"

	"github.com/LeroChen/Tesser/viewer"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"github.com/egoist/mygo/ui"
)

func TestToolbarMotion(t *testing.T) {
	d := newDesk("", sample())
	d.state.Set(live)
	tt := ui.NewTester(d.view, 840, 612)
	defer tt.Close()
	tt.Frame()
	tt.Advance(time.Second)
	level := func() int {
		im := tt.Image()
		sum := 0
		for y := 0; y < 80; y++ {
			for x := 160; x < 680; x += 4 {
				p := im.RGBAAt(x, y)
				sum += int(p.R) + int(p.G) + int(p.B)
			}
		}
		return sum
	}
	base := level()
	tt.MoveTo(ui.Point{X: 80, Y: 2})
	tt.Frame()
	if d.toolbar.Peek() {
		t.Fatal("left side of menu bar activated controls")
	}
	d.buttons = 1
	tt.MoveTo(ui.Point{X: 420, Y: 2})
	tt.Frame()
	if d.toolbar.Peek() {
		t.Fatal("drag interrupted")
	}
	d.buttons = 0
	tt.MoveTo(ui.Point{X: 421, Y: 3})
	tt.Frame()
	tt.Advance(45 * time.Millisecond)
	entering := level()
	tt.Advance(time.Second)
	open := level()
	if entering <= base || entering >= open {
		t.Fatalf("no entry transition %d %d %d", base, entering, open)
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(45 * time.Millisecond)
	leaving := level()
	tt.Advance(time.Second)
	if leaving <= base || leaving >= open || level() != base {
		t.Fatalf("exit %d %d %d base %d", open, leaving, level(), base)
	}
	if _, ok := tt.Find("收起"); ok {
		t.Fatal("hidden toolbar still catches clicks")
	}
	tt.MoveTo(ui.Point{X: 420, Y: 300})
	tt.MoveTo(ui.Point{X: 420, Y: 2})
	tt.Frame()
	if !d.toolbar.Peek() {
		t.Fatal("can't reopen")
	}
	tt.MoveTo(ui.Point{X: 420, Y: 160})
	tt.Frame()
	if d.toolbar.Peek() {
		t.Fatal("did not auto-hide")
	}
	d.toggleToolbar()
	tt.Advance(time.Second)
	tt.MoveTo(ui.Point{X: 420, Y: 215})
	if !d.toolbar.Peek() {
		t.Fatal("keyboard toolbar disappeared")
	}
}

func TestSessionShortcuts(t *testing.T) {
	d := newDesk("", sample())
	f11 := keymap.WinKey{VK: keymap.VK_F1 + 10, Scan: 0x57}
	if d.key(f11) {
		t.Fatal("shortcut active outside session")
	}
	d.session = &viewer.Session{}
	d.state.Set(live)
	if !d.key(f11) || d.full.Peek() {
		t.Fatal("F11 ignored")
	}
	d.key(f11)
	if d.full.Peek() {
		t.Fatal("auto-repeat toggled again")
	}
	f11.Up = true
	d.key(f11)
	f11.Up = false
	d.key(f11)
	if !d.full.Peek() || len(d.clipKeys.held) != 0 {
		t.Fatal("second F11 failed or leaked to Mac")
	}
	d.release()
	if len(d.localKeys) != 0 {
		t.Fatal("stuck key after blur")
	}
	shift := keymap.WinKey{VK: keymap.VK_SHIFT, Scan: 0x2a}
	d.key(shift)
	d.key(f11)
	if len(d.clipKeys.held) != 2 || !d.full.Peek() {
		t.Fatal("modified F11 intercepted")
	}
	shift.Up = true
	d.key(shift)
	d.key(f11)
	if !d.full.Peek() {
		t.Fatal("repeat was rerouted to local client")
	}
	d.release()
	d.sendKeys([]keymap.Event{
		{Code: 29, KeySym: keymap.XK_Control_L, Down: true},
		{Code: 56, KeySym: keymap.XK_Alt_L, Down: true},
		{Code: 28, KeySym: keymap.XK_Return, Down: true},
		{Code: 28, KeySym: keymap.XK_Return},
		{Code: 50, KeySym: keymap.XK_m, Down: true},
		{Code: 50, KeySym: keymap.XK_m},
	})
	if d.full.Peek() || !d.toolbar.Peek() || len(d.clipKeys.held) != 2 {
		t.Fatal("Ctrl+Alt shortcuts failed")
	}
	d.sendKeys([]keymap.Event{{Code: 20, KeySym: keymap.XK_t, Down: true}})
	if len(d.clipKeys.held) != 3 {
		t.Fatal("unexpected capture of Ctrl+Alt+T")
	}
}
