package main

import (
	"context"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"github.com/egoist/mygo/transfer"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFileCopyGesture(t *testing.T) {
	var link clipboardLink
	now := time.Now()
	link.arm(now, 8, false)
	if link.claimFiles(now, 8, 0, 2) {
		t.Fatal("mouse motion imported files")
	}
	link.arm(now, 8, true)
	if link.claimFiles(now, 8, 1, 2) || link.claimFiles(now, 9, 2, 2) {
		t.Fatal("stale selection")
	}
	if !link.claimFiles(now, 8, 2, 2) || link.claimFiles(now, 8, 2, 2) {
		t.Fatal("selection not consumed exactly once")
	}
	if !link.useMac(now.Add(time.Minute), 8) {
		t.Fatal("paste inside Mac replaced native selection")
	}
}

func TestFileCopyOverlay(t *testing.T) {
	d := newDesk("", sample())
	d.state.Set(live)
	tt := ui.NewTester(d.view, 740, 612)
	defer tt.Close()
	tt.Frame()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d.job = &fileJob{cancel: cancel}
	d.transferNote.Set("发送到 Mac  ·  12.3 MB  ·  42%")
	d.transferProgress.Set(.42)
	snap(t, tt, "filecopy")
	hint(d.sessionUI, "已有文件正在传输。")
	snap(t, tt, "filecopy-feedback")
	tip, ok := tt.Find("关闭提示")
	progress, shown := tt.Find("取消传输")
	if !ok || !shown || tip.Y+tip.H >= progress.Y {
		t.Fatal("transfer overlap", tip, progress)
	}

	if err := tt.Click("取消传输"); err != nil || ctx.Err() == nil || d.job != nil {
		t.Fatal("cancel did not stop transfer", err)
	}
}

func TestCopyPathnamesOnlyOnCommandOptionC(t *testing.T) {
	for _, tc := range []struct {
		keys    []uint32
		gesture uint32
	}{
		{[]uint32{keymap.XK_Super_R, keymap.XK_Alt_L, 'c'}, copyPathnames},
		{[]uint32{keymap.XK_Super_L, 'c'}, 'c'},
		{[]uint32{keymap.XK_Control_L, keymap.XK_Alt_L, 'c'}, 0},
	} {
		var keys clipboardKeys
		var gesture uint32
		for _, sym := range tc.keys {
			keys.forward(keymap.Event{KeySym: sym, Code: sym, Down: true}, true, func(letter uint32) bool { gesture = letter; return true }, func(uint32, uint32, bool) {})
		}
		if gesture != tc.gesture {
			t.Fatal("unexpected gesture", gesture)
		}
	}
	if !slices.Equal(finderPaths("/Users/a/中文 1\r\n/Users/b/test/\n"), []string{"/Users/a/中文 1", "/Users/b/test"}) {
		t.Fatal("multi-selection")
	}
	for _, bad := range []string{"file:///tmp/demo", "/", "/tmp/../../private", "/one\nrelative", "plain text"} {
		if finderPaths(bad) != nil {
			t.Fatal("accepted", bad)
		}
	}
}
func TestExplorerFileClipboard(t *testing.T) {
	base := t.TempDir()
	input := []string{filepath.Join(base, "文稿 #1.txt"), filepath.Join(base, "照片 💡")}
	data, err := explorerFiles(input)
	if err != nil {
		t.Fatal(err)
	}
	paths, err := data.Files()
	if err != nil || !slices.Equal(paths, input) {
		t.Fatal(paths, err)
	}
	effect, err := data.Read("Preferred DropEffect")
	if err != nil || !slices.Equal(effect, []byte{1, 0, 0, 0}) || slices.Contains(data.Formats(), transfer.URIList) {
		t.Fatal(data.Formats(), err)
	}
}
func TestFinderCopyFromMenu(t *testing.T) {
	now := time.Now()
	var l clipboardLink
	l.contextMenu(now)
	if l.claimFiles(now, 11, 0, 2) {
		t.Fatal("opening context menu triggered download")
	}
	l.arm(now.Add(time.Second), 11, false)
	if !l.pull(now.Add(2*time.Second), 11, false) {
		t.Fatal("switching to Windows lost menu copy")
	}
	if l.claimFiles(now.Add(2*time.Second), 11, 1, 2) {
		t.Fatal("stale id")
	}
	if !l.claimFiles(now.Add(2*time.Second), 11, 2, 2) {
		t.Fatal("menu copy lost")
	}
	if l.claimFiles(now.Add(2*time.Second), 11, 2, 2) {
		t.Fatal("duplicate")
	}
	l.contextMenu(now)
	l.arm(now.Add(time.Minute), 11, false)
	if l.claimFiles(now.Add(time.Minute), 11, 0, 3) {
		t.Fatal("expired menu")
	}
}
func TestFileReplyWinsOverText(t *testing.T) {
	now := time.Now()
	var l clipboardLink
	l.arm(now, 14, true)
	if !l.pull(now, 14, true) {
		t.Fatal("initial pull")
	}
	if !l.claimFiles(now.Add(80*time.Millisecond), 14, 6, 6) {
		t.Fatal("file missing")
	}
	if l.active(now.Add(175*time.Millisecond), 14) || l.accept(now.Add(175*time.Millisecond), 14, true, 0, 6, clipboardData{text: "name.txt"}) {
		t.Fatal("late text consumed clipboard")
	}
}
