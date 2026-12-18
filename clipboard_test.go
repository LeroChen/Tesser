package main

import (
	"bytes"
	"image"
	"image/png"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LeroChen/Tesser/internal/settings"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestClipboardShortcut(t *testing.T) {
	for _, letter := range []uint32{'c', 'x', 'v'} {
		var keys clipboardKeys
		var trace []int
		down := func(sym uint32, on bool) {
			keys.forward(keymap.Event{KeySym: sym, Code: sym, Down: on}, true, func(code uint32) bool {
				if code != letter {
					t.Fatal(code)
				}
				trace = append(trace, 0)
				return true
			}, func(_, sym uint32, down bool) {
				k := int(sym)
				if !down {
					k = -k
				}
				trace = append(trace, k)
			})
		}
		const cmd = keymap.XK_Super_L
		down(cmd, true)
		down(letter, true)
		down(letter, true)
		down(cmd, false)
		down(letter, false)
		// Prepare once, then preserve the actual repeats and release order.
		if !slices.Equal(trace, []int{cmd, 0, int(letter), int(letter), -cmd, -int(letter)}) || len(keys.held)+len(keys.swallowed) != 0 {
			t.Fatalf("%c: %v", letter, trace)
		}
	}
}

func TestClipboardShortcutPassthrough(t *testing.T) {
	for _, tc := range []struct {
		enabled bool
		keys    []uint32
	}{
		{false, []uint32{keymap.XK_Super_L, 'c'}},
		{true, []uint32{keymap.XK_Control_L, 'z'}},
		{true, []uint32{keymap.XK_Control_R, 'z'}},
		{true, []uint32{keymap.XK_Super_R, keymap.XK_Shift_L, 'v'}},
		{true, []uint32{keymap.XK_Control_R, keymap.XK_Shift_L, 'v'}},
		{true, []uint32{keymap.XK_Control_L, keymap.XK_Alt_L, 'x'}},
		{true, []uint32{'v'}},
	} {
		var k clipboardKeys
		var got []uint32
		for _, sym := range tc.keys {
			k.forward(keymap.Event{Down: true, Code: sym, KeySym: sym}, tc.enabled, func(uint32) bool { t.Fatal("clipboard was read"); return false },
				func(_, sym uint32, _ bool) { got = append(got, sym) })
		}
		if !slices.Equal(got, tc.keys) {
			t.Fatal(got)
		}
	}
}

func TestClipboardSequenceAndFocus(t *testing.T) {
	var l clipboardLink
	now := time.Unix(1000, 0)
	p := clipboardData{text: "你好\nTesser 🟢"}
	if l.pull(now, 10, true) || l.receive(now, 10, p) {
		t.Fatal("unsolicited clipboard")
	}
	l.arm(now, 10, false)
	if l.pull(now, 10, false) {
		t.Fatal("background fetch")
	}
	l.arm(now, 10, true)
	if !l.useMac(now, 10) || l.useMac(now, 11) {
		t.Fatal("paste overtook Mac copy")
	}
	if !l.pull(now, 10, false) || !l.useMac(now, 10) {
		t.Fatal("fast Alt-Tab lost Mac copy")
	}
	if l.receive(now, 11, p) {
		t.Fatal("overwrote newer Windows copy")
	}
	l.arm(now, 11, true)
	if !l.pull(now, 11, true) || !l.receive(now, 11, p) || l.receive(now, 11, p) {
		t.Fatal("copy must arrive once")
	}
	l.arm(now, 12, true)
	if l.pull(now.Add(6*time.Second), 12, true) {
		t.Fatal("expired notification")
	}
	l = clipboardLink{sent: p.hash(), shared: 12}
	l.arm(now, 12, false)
	if !l.pull(now, 12, true) || l.receive(now, 12, p) {
		t.Fatal("echo replaced source clipboard")
	}
	if !l.useMac(now, 12) || l.useMac(now, 13) {
		t.Fatal("sharing outlasted sequence")
	}
	l.arm(now, 13, true)
	if !l.pull(now, 13, true) || l.receive(now.Add(5*time.Second), 13, p) {
		t.Fatal("late reply")
	}
}

func TestNativeCommandPasteFailure(t *testing.T) {
	var k clipboardKeys
	var got []uint32
	for _, e := range []keymap.Event{
		{Code: 0xdc, KeySym: keymap.XK_Super_R, Down: true},
		{Code: 0x2f, KeySym: 'v', Down: true},
		{Code: 0x2f, KeySym: 'v'},
		{Code: 0xdc, KeySym: keymap.XK_Super_R},
	} {
		k.forward(e, true, func(uint32) bool { return false }, func(_, s uint32, _ bool) { got = append(got, s) })
	}
	if !slices.Equal(got, []uint32{keymap.XK_Super_R, keymap.XK_Super_R}) {
		t.Fatal(got)
	}
}

func TestClipboardDataLimits(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 17, 25))); err != nil {
		t.Fatal(err)
	}
	if !(clipboardData{image: b.Bytes()}).valid() {
		t.Fatal("PNG rejected")
	}
	for _, p := range []clipboardData{{}, {text: "a\x00b"}, {text: strings.Repeat("x", clipboardTextLimit+1)}, {image: []byte("no PNG")}} {
		if p.valid() {
			t.Fatal("invalid clipboard accepted")
		}
	}
}

func TestClipboardToggle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	d := newDesk(path, sample())
	d.state.Set(live)
	d.toolbar.Set(true)
	tt := ui.NewTester(d.view, 740, 612)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("剪贴板 · 开"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("剪贴板 · 关") || d.clipSync.Peek() {
		t.Fatal(tt.Menu(), tt.Texts())
	}
	cfg, err := settings.Load(path)
	if err != nil || cfg.SendClipboard || cfg.AcceptClipboard {
		t.Fatal("preference did not persist", err)
	}
	for _, name := range []string{"退出全屏", "剪贴板 · 关", "断开", "收起"} {
		r, ok := tt.Find(name)
		if !ok || r.X < 0 || r.X+r.W > 740 {
			t.Fatal(name, r)
		}
	}
}

func TestDisplayTargets(t *testing.T) {
	var d desk
	size := displayPixels(2560, 1440, 2)
	if size != image.Pt(3840, 2160) || !d.changeDisplay(size, 2) {
		t.Fatal(size)
	}
	if d.changeDisplay(displayPixels(3840, 2160, 2), 2) || d.changeDisplay(image.Point{}, 0) {
		t.Fatal("repeated or minimized resize")
	}
	if !d.changeDisplay(size, 1) || d.changeDisplay(size, 1) {
		t.Fatal("density was not applied exactly once")
	}
	if got := displayPixels(1001, 667, 1.5); got != image.Pt(1502, 1000) {
		t.Fatal(got)
	}
}

func TestRichClipboardRepresentations(t *testing.T) {
	p := clipboardData{text: "中文", html: "<b>中文</b>"}
	if !p.valid() {
		t.Fatal("valid rich text rejected")
	}
	item := p.richContent()
	for format, want := range map[transfer.Format]string{transfer.HTML: p.html, transfer.Text: p.text} {
		v, err := item.Read(format)
		if err != nil || string(v) != want {
			t.Fatal(format, err)
		}
	}
	if (clipboardData{html: "a\x00b"}).valid() {
		t.Fatal("embedded NUL accepted")
	}
}

func TestWindowsClipboardTranslation(t *testing.T) {
	for _, mod := range []uint32{keymap.XK_Control_L, keymap.XK_Control_R} {
		for _, key := range []uint32{'c', 'x', 'v'} {
			for _, allow := range []bool{false, true} {
				var k clipboardKeys
				var events []int
				read := 0
				for _, e := range []int{int(mod), int(key), int(key), -int(mod), -int(key)} {
					sym := uint32(max(e, -e))
					k.forward(keymap.Event{Code: sym, KeySym: sym, Down: e > 0}, true, func(letter uint32) bool {
						read++
						if letter != key {
							t.Fatal(letter)
						}
						return allow
					}, func(_, sym uint32, on bool) {
						v := int(sym)
						if !on {
							v = -v
						}
						events = append(events, v)
					})
				}
				want := []int{int(mod), -int(mod)}
				if allow {
					want = append(want, keymap.XK_Super_L, int(key), -int(key), -keymap.XK_Super_L)
				}
				want = append(want, int(mod), -int(mod))
				if read != 1 || !slices.Equal(events, want) || len(k.held)+len(k.swallowed) != 0 {
					t.Fatal(events, read)
				}
			}
		}
	}
}
func TestTerminalInterrupt(t *testing.T) {
	var k clipboardKeys
	var trace []int
	const ctrl, shift = keymap.XK_Control_L, keymap.XK_Shift_L
	for _, v := range []int{ctrl, shift, 'C', -'C', -shift, -ctrl} {
		sym := uint32(max(v, -v))
		k.forward(keymap.Event{Code: sym, KeySym: sym, Down: v > 0}, true, func(uint32) bool { t.Fatal("read clipboard"); return false }, func(_, s uint32, on bool) {
			n := int(s)
			if !on {
				n = -n
			}
			trace = append(trace, n)
		})
	}
	if !slices.Equal(trace, []int{ctrl, shift, -shift, 'c', -'c', shift, -shift, -ctrl}) {
		t.Fatal(trace)
	}
}
