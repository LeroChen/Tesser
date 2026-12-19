package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/LeroChen/Tesser/internal/ardtest"
	"github.com/LeroChen/Tesser/internal/mf"
	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/rfb/apple"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"github.com/egoist/mygo/ui"
)

// This exercises the real writer and framing without opening the host clipboard.
func observeClipboardInput(t *testing.T) (*viewer.Session, func() []byte) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	observed := make(chan []byte, 32)
	go func() {
		peer, e := listener.Accept()
		if e == nil {
			ardtest.ObserveInput(peer, observed)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	t.Cleanup(cancel)
	conn, err := viewer.Connect(ctx, listener.Addr().String(), rfb.Options{Password: ardtest.Login, HighPerformance: &rfb.HighPerformance{AudioOff: true}}, mf.Software, func(f func()) { f() })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	go conn.Run()
	for !conn.Encrypted() {
		select {
		case <-ctx.Done():
			t.Fatal("handshake timeout")
		case <-time.After(time.Millisecond):
		}
	}
	return conn, func() []byte {
		t.Helper()
		select {
		case p := <-observed:
			return p
		case <-ctx.Done():
			t.Fatal("timed out waiting for input")
			return nil
		}
	}
}

// Exercise real session input, including the UI and RFB writer, while
// keeping the host clipboard and all delayed callbacks private to the test.
type testClipboard struct {
	changeOnRead             bool
	seq                      uint32
	blurred, files           bool
	data                     clipboardData
	reads, fileReads, writes int
	timers                   []func()
	offered                  []string
}

func (h *testClipboard) sequence() uint32 { return h.seq }
func (h *testClipboard) focused() bool    { return !h.blurred }
func (h *testClipboard) read(files bool) (clipboardData, []string) {
	h.reads++
	if h.changeOnRead {
		h.seq++
	}
	if h.files {
		if files {
			h.fileReads++
		}
		return clipboardData{fileList: true}, nil
	}
	return h.data, nil
}
func (h *testClipboard) offerFiles(paths []string, seq uint32) {
	if seq == h.seq {
		h.offered = paths
		h.seq++
	}
}

func (h *testClipboard) write(p clipboardData) error {
	h.seq++
	h.data = p
	h.writes++
	return nil
}
func (h *testClipboard) after(delay time.Duration, f func()) {
	if delay < 1500*time.Millisecond {
		h.timers = append(h.timers, f)
	}
}
func (h *testClipboard) flush() {
	for _, f := range h.timers {
		f()
	}
	h.timers = nil
}

func clipboardDesk(t *testing.T) (*desk, *testClipboard, func() []byte) {
	t.Helper()
	conn, next := observeClipboardInput(t)
	d := newDesk("", sample())
	d.session = conn
	d.state.Set(live)
	h := &testClipboard{seq: 42, data: clipboardData{text: "Windows 文稿"}}
	d.localClipboard = h
	d.bindClipboard(conn)
	return d, h, next
}
func pressKeys(d *desk, keys ...int) {
	for _, sym := range keys {
		k := uint32(max(sym, -sym))
		d.sendKeys([]keymap.Event{{Code: k, KeySym: k, Down: sym > 0}})
	}
}
func expectKeys(t *testing.T, next func() []byte, keys ...int) {
	t.Helper()
	for _, sym := range keys {
		p := next()
		if len(p) != 8 || p[0] != 4 || int(binary.BigEndian.Uint32(p[4:])) != max(sym, -sym) || (p[1] != 0) != (sym > 0) {
			t.Fatalf("wanted key %d got %x", sym, p)
		}
	}
}
func expectText(t *testing.T, next func() []byte, want string) {
	t.Helper()
	p := next()
	if len(p) < 16 || p[0] != 31 {
		t.Fatalf("missing pasteboard %x", p)
	}
	item, err := apple.ReadSelection(bytes.NewReader(p[16:]), int(binary.BigEndian.Uint32(p[8:])), 1024, 0)
	if err != nil || item.Text != want {
		t.Fatal("clipboard content", err)
	}
}

func TestEncryptedNativeFinderCopyPaste(t *testing.T) {
	d, h, next := clipboardDesk(t)
	d.autoSync.Set(false)
	for _, cmd := range []int{keymap.XK_Super_L, keymap.XK_Super_R, keymap.XK_Control_L, keymap.XK_Control_R} {
		pressKeys(d, cmd, 'c', -'c', -cmd)
		d.session.OnClipboardAnnounced(true)
		d.session.OnPasteboard(0, apple.Selection{FinderIcon: true, Text: "稿件.pdf"})
		h.seq++
		pressKeys(d, cmd, 'v', -'v', -cmd, cmd, 'v', -'v', -cmd)
		expectKeys(t, next, cmd, 'c', -'c', -cmd, cmd, 'v', -'v', -cmd, cmd, 'v', -'v', -cmd)
		if h.reads+h.writes != 0 || d.clip.explicit || d.clip.pathnames || len(h.timers) > 0 {
			t.Fatal("native key accessed cross-device clipboard")
		}
	}
}

func TestCrossDeviceShortcuts(t *testing.T) {
	d, h, next := clipboardDesk(t)
	const ctrl, alt, cmd = keymap.XK_Control_L, keymap.XK_Alt_L, keymap.XK_Super_L
	for _, m := range []modifierLayout{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		d.modifiers.Set(m)
		mac := func(k uint32) int {
			sym := m.remote(k)
			if sym == alt {
				return keymap.XK_Meta_L
			}
			return int(sym)
		}
		a, b := mac(ctrl), mac(alt)
		pressKeys(d, ctrl, alt, 'c', 'c', -'c', -alt)
		if d.clip.explicit {
			t.Fatal("copy before modifiers released")
		}
		pressKeys(d, -ctrl)
		expectKeys(t, next, a, b, -b, -a, cmd, 'c', -'c', -cmd)
		if !d.clip.explicit {
			t.Fatal("missing explicit copy", m)
		}
		d.session.OnPasteboard(d.copyID, apple.Selection{Text: "文稿", HTML: "<b>文稿</b>"})
		if h.data.text != "文稿" {
			t.Fatal("copy failed")
		}
		h.data = clipboardData{text: "Windows 文稿"}
		h.seq++
		pressKeys(d, alt, ctrl, 'v', 'v', -ctrl, -alt, -'v')
		expectKeys(t, next, b, a, -a, -b)
		expectText(t, next, h.data.text)
		expectKeys(t, next, cmd, 'v', -'v', -cmd)
		if len(d.held)+len(d.localKeys) != 0 {
			t.Fatal("stuck keys")
		}
	}
	if h.reads != 6 || h.writes != 6 {
		t.Fatal("duplicate operation", h.reads, h.writes)
	}
	d.session.ScrollBurst(1, 120, 60, -2)
	for _, mask := range []byte{9, 1, 9, 1} {
		if got := next(); !bytes.Equal(got, []byte{5, mask, 0, 120, 0, 60}) {
			t.Fatalf("wheel %x", got)
		}
	}
}

func TestClipboardMenuFinderLookup(t *testing.T) {
	d, h, next := clipboardDesk(t)
	d.toolbar.Set(true)
	tt := ui.NewTester(d.view, 740, 612)
	defer tt.Close()
	tt.Frame()
	choose := func(name string) {
		pressControl(t, tt, "剪贴板")
		if err := tt.ChooseMenuItem(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	const cmd, opt = keymap.XK_Super_L, keymap.XK_Meta_L
	choose("从 Windows 粘贴")
	expectText(t, next, h.data.text)
	expectKeys(t, next, cmd, 'v', -'v', -cmd)
	choose("复制到 Windows")
	expectKeys(t, next, cmd, 'c', -'c', -cmd)
	d.session.OnClipboardAnnounced(true)
	id := d.copyID
	if p := next(); !bytes.Equal(p, apple.RequestMessage(id)) {
		t.Fatal("missing tagged request", p)
	}
	d.session.OnClipboard("文稿.pdf")
	d.session.OnPasteboard(id, apple.Selection{Text: "文稿.pdf", FinderIcon: true})
	expectKeys(t, next, cmd, opt, 'c', -'c', -opt, -cmd)
	if !d.clip.pathnames || id == d.copyID {
		t.Fatal("lookup missing")
	}
	d.interruptCopy()
	h.flush()
	if h.writes != 0 || d.clip.pathnames {
		t.Fatal("late name replaced clipboard")
	}
}

func TestClipboardDefaultSync(t *testing.T) {
	d, h, next := clipboardDesk(t)
	if !d.autoSync.Peek() {
		t.Fatal("sync disabled by default")
	}
	const cmd = keymap.XK_Super_L
	paste := func() { pressKeys(d, cmd, 'v', -'v', -cmd) }
	paste()
	expectKeys(t, next, cmd, 'v', -'v', -cmd)
	if h.reads != 0 || h.writes != 0 {
		t.Fatal("pre-connection clipboard accessed")
	}
	h.seq++
	h.files = true
	paste()
	expectKeys(t, next, cmd, 'v', -'v', -cmd)
	if h.reads != 1 || h.fileReads != 0 {
		t.Fatal("automatic file read")
	}
	h.files = false
	h.seq++
	paste()
	expectKeys(t, next, cmd)
	expectText(t, next, h.data.text)
	expectKeys(t, next, 'v', -'v', -cmd)
	paste()
	expectKeys(t, next, cmd, 'v', -'v', -cmd)
	for _, item := range []apple.Selection{{Text: "文稿.pdf", FinderIcon: true}, {Paths: []string{"/tmp/demo"}}, {FileHint: true}} {
		pressKeys(d, cmd, 'c', -'c', -cmd)
		d.session.OnClipboard("文稿.pdf")
		d.session.OnPasteboard(d.copyID, item)
		h.flush()
		if d.clip.pathnames || h.offered != nil || h.writes != 0 {
			t.Fatal("automatic file export")
		}
		expectKeys(t, next, cmd, 'c', -'c', -cmd)
	}
	pressKeys(d, cmd, 'c', -'c', -cmd)
	d.session.OnPasteboard(d.copyID, apple.Selection{Text: "普通文字。"})
	h.flush()
	if h.writes != 1 || h.data.text != "普通文字。" {
		t.Fatal("text was not shared")
	}
}

func TestClipboardStaleAndInterrupted(t *testing.T) {
	d, h, _ := clipboardDesk(t)
	d.copyToWindows()
	id := d.copyID
	d.session.OnClipboard("old")
	d.copyToWindows()
	d.session.OnPasteboard(id, apple.Selection{Text: "old", HTML: "old"})
	d.session.OnClipboard("new")
	h.seq++
	h.flush()
	if h.writes != 0 {
		t.Fatal("stale copy")
	}
	d.resetCopy()
	const ctrl, alt = keymap.XK_Control_L, keymap.XK_Alt_L
	pressKeys(d, ctrl, alt, 'v')
	d.interruptCopy()
	pressKeys(d, -'v', -ctrl, -alt)
	h.blurred = true
	d.copyToWindows()
	d.pasteFromWindows()
	if h.reads+h.writes != 0 || d.clip.explicit {
		t.Fatal("unfocused action")
	}
}

func TestFinderCopyToWindows(t *testing.T) {
	d, h, next := clipboardDesk(t)
	const cmd, opt = keymap.XK_Super_L, keymap.XK_Meta_L
	d.copyToWindows()
	expectKeys(t, next, cmd, 'c', -'c', -cmd)
	d.session.OnClipboardAnnounced(true)
	first := d.copyID
	if !bytes.Equal(next(), apple.RequestMessage(first)) {
		t.Fatal("missing initial request")
	}
	d.session.OnClipboard("报告")
	d.session.OnPasteboard(first, apple.Selection{Text: "报告", FinderIcon: true})
	expectKeys(t, next, cmd, opt, 'c', -'c', -opt, -cmd)
	d.session.OnClipboardAnnounced(true)
	if !bytes.Equal(next(), apple.RequestMessage(d.copyID)) {
		t.Fatal("missing path request")
	}
	reply := apple.Selection{Text: "/tmp/报告.pdf"}
	d.session.OnPasteboard(first, reply)
	d.session.OnPasteboard(0, reply)
	if len(h.offered) > 0 {
		t.Fatal("unverified path accepted")
	}
	d.session.OnPasteboard(d.copyID, reply)
	expectKeys(t, next, cmd, 'c', -'c', -cmd)
	h.flush()
	if len(h.offered) != 1 || h.offered[0] != reply.Text || h.writes != 0 || d.clip.pathnames {
		t.Fatal("file offer or restoration failed")
	}
}

func TestNativeModifierShortcuts(t *testing.T) {
	d, h, next := clipboardDesk(t)
	const ctrl, alt, cmd, opt, shift = keymap.XK_Control_L, keymap.XK_Alt_L, keymap.XK_Super_L, keymap.XK_Meta_L, keymap.XK_Shift_L
	for _, m := range []modifierLayout{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		d.modifiers.Set(m)
		for role, want := range []int{cmd, opt, ctrl} {
			key := int(modifierSymbols[m[role]][0])
			pressKeys(d, key, 'c', -'c', -key)
			expectKeys(t, next, want, 'c', -'c', -want)
		}
	}
	d.modifiers.Set(defaultModifiers)
	pressKeys(d, cmd, alt, 'c', -'c', -alt, -cmd, ctrl, shift, 'C', -'C', -shift, -ctrl)
	expectKeys(t, next, cmd, opt, 'c', -'c', -opt, -cmd, ctrl, shift, 'C', -'C', -shift, -ctrl)
	if d.clip.explicit || h.reads+h.writes > 0 {
		t.Fatal("unexpected cross-device shortcut")
	}
}

func TestClipboardShortcutChoices(t *testing.T) {
	d, h, next := clipboardDesk(t)
	const ctrl, alt, cmd, shift = keymap.XK_Control_L, keymap.XK_Alt_L, keymap.XK_Super_L, keymap.XK_Shift_L
	d.modifiers.Set(modifierLayout{1, 0, 2})
	d.clipboardShortcut.Set(loadClipboardShortcut("Ctrl+Shift"))
	// Alt is Command on this computer. Native copy and paste stay on the Mac.
	pressKeys(d, alt, 'c', -'c', -alt, alt, 'v', -'v', -alt)
	expectKeys(t, next, cmd, 'c', -'c', -cmd, cmd, 'v', -'v', -cmd)
	pressKeys(d, ctrl, alt, 'c', -'c', -alt, -ctrl)
	expectKeys(t, next, ctrl, cmd, 'c', -'c', -cmd, -ctrl)
	if d.clip.explicit || h.reads+h.writes != 0 {
		t.Fatal("old binding still active")
	}
	pressKeys(d, ctrl, shift, 'C', 'C', -'C', -shift, -ctrl)
	expectKeys(t, next, ctrl, shift, -shift, -ctrl, cmd, 'c', -'c', -cmd)
	if !d.clip.explicit {
		t.Fatal("Shift+C missing")
	}
	pressKeys(d, shift, ctrl, 'V', -'V', -ctrl, -shift)
	expectKeys(t, next, shift, ctrl, -ctrl, -shift)
	expectText(t, next, h.data.text)
	expectKeys(t, next, cmd, 'v', -'v', -cmd)
	d.clipboardShortcut.Set(loadClipboardShortcut("Ctrl+Alt+Shift"))
	pressKeys(d, ctrl, alt, shift, 'C', -'C', -shift, -alt, -ctrl)
	expectKeys(t, next, ctrl, cmd, shift, -shift, -cmd, -ctrl, cmd, 'c', -'c', -cmd)
	d.resetCopy()
	d.clipboardShortcut.Set(loadClipboardShortcut("Menu"))
	pressKeys(d, ctrl, shift, 'C', -'C', -shift, -ctrl)
	expectKeys(t, next, ctrl, shift, 'C', -'C', -shift, -ctrl)
	if d.clip.explicit || h.reads != 1 || loadClipboardShortcut("invalid") != clipboardBindings[0] {
		t.Fatal("menu-only or invalid binding")
	}
	d.copyToWindows()
	expectKeys(t, next, cmd, 'c', -'c', -cmd)
}

func TestClipboardResumeSkipsPreviousSelection(t *testing.T) {
	d, h, next := clipboardDesk(t)
	d.toolbar.Set(true)
	tt := ui.NewTester(d.view, 740, 612)
	defer tt.Close()
	tt.Frame()
	toggle := func() {
		pressControl(t, tt, "剪贴板")
		if err := tt.ChooseMenuItem("自动同步文本和图片"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	const cmd = keymap.XK_Super_L
	pressKeys(d, cmd, 'c', -'c', -cmd)
	expectKeys(t, next, cmd, 'c', -'c', -cmd)
	d.session.OnClipboard("delayed text")
	toggle()
	h.flush()
	if h.writes != 0 {
		t.Fatal("delayed copy survived disabling sync")
	}
	h.seq++
	toggle()
	pressKeys(d, cmd, 'v', -'v', -cmd)
	expectKeys(t, next, cmd, 'v', -'v', -cmd)
	if h.reads != 0 || !d.autoSync.Peek() {
		t.Fatal("content from disabled period imported")
	}
	d.pasteFromWindows()
	expectText(t, next, h.data.text)
	expectKeys(t, next, cmd, 'v', -'v', -cmd)
}

func TestMacMenuCopySupersedesWindows(t *testing.T) {
	d, h, next := clipboardDesk(t)
	const cmd = keymap.XK_Super_L
	h.seq++
	d.session.OnClipboardAnnounced(true)
	d.session.OnPasteboard(0, apple.Selection{Text: "Mac"})
	h.flush()
	pressKeys(d, cmd, 'v', -'v', -cmd)
	expectKeys(t, next, cmd, 'v', -'v', -cmd)
	if h.reads+h.writes != 0 {
		t.Fatal("unsolicited clipboard access")
	}
	h.seq++
	pressKeys(d, cmd, 'v', -'v', -cmd)
	expectKeys(t, next, cmd)
	expectText(t, next, h.data.text)
	expectKeys(t, next, 'v', -'v', -cmd)
}

func TestFailedImportSuppressesWholePaste(t *testing.T) {
	d, h, next := clipboardDesk(t)
	const cmd = keymap.XK_Super_L
	for _, value := range []string{"", strings.Repeat("a", clipboardTextLimit+1), "changed"} {
		h.seq++
		h.changeOnRead = value == "changed"
		h.data = clipboardData{text: value}
		pressKeys(d, cmd, 'v', 'v', -'v', -cmd)
		expectKeys(t, next, cmd, -cmd)
		if len(d.localKeys)+len(d.held) != 0 {
			t.Fatal("paste left key down")
		}
	}
}

func TestFinderLookupAfterBlur(t *testing.T) {
	const cmd, opt = keymap.XK_Super_L, keymap.XK_Meta_L
	for _, changed := range []bool{false, true} {
		d, h, next := clipboardDesk(t)
		d.copyToWindows()
		expectKeys(t, next, cmd, 'c', -'c', -cmd)
		d.session.OnClipboardAnnounced(true)
		next()
		first := d.copyID
		d.session.OnPasteboard(first, apple.Selection{Text: "文稿.pdf", FinderIcon: true})
		expectKeys(t, next, cmd, opt, 'c', -'c', -opt, -cmd)
		id := d.copyID
		pressKeys(d, keymap.XK_Alt_L, -keymap.XK_Alt_L)
		expectKeys(t, next, opt, -opt)
		h.blurred = true
		d.release()
		d.session.OnClipboardAnnounced(true)
		if !bytes.Equal(next(), apple.RequestMessage(id)) {
			t.Fatal("lost pending request")
		}
		reply := apple.Selection{Text: "/tmp/文稿.pdf"}
		d.session.OnPasteboard(first, reply)
		d.session.OnPasteboard(0, reply)
		d.session.OnPasteboard(id, apple.Selection{Text: "/tmp/other.pdf"})
		if h.offered != nil {
			t.Fatal("unverified path accepted")
		}
		if changed {
			h.seq++
		}
		d.session.OnPasteboard(id, reply)
		h.flush()
		if (len(h.offered) == 1) == changed || h.writes != 0 {
			t.Fatal("wrong clipboard generation", changed, h.offered)
		}
		// Sentinel after any accidental synthetic Command+C.
		d.session.PullPasteboard(1234)
		if !bytes.Equal(next(), apple.RequestMessage(1234)) {
			t.Fatal("sent keys after blur")
		}
	}
}
