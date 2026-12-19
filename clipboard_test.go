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
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestClipboardSequenceAndFocus(t *testing.T) {
	var l clipboardLink
	now := time.Now()
	if l.accepts(now, 10, 0, 0) {
		t.Fatal("unsolicited clipboard")
	}
	l.arm(now, 10, true)
	if !l.accepts(now, 10, 0, 1) || !l.accepts(now, 10, 1, 1) || l.accepts(now, 11, 1, 1) || l.accepts(now, 10, 1, 2) || l.accepts(now.Add(6*time.Second), 10, 1, 1) {
		t.Fatal("wrong request boundary")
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
	if !d.autoSync.Peek() {
		t.Fatal("new connections should sync text and images")
	}
	pressControl(t, tt, "剪贴板")
	if !slices.Equal(tt.Menu(), []string{"复制到 Windows", "从 Windows 粘贴", "-", "自动同步文本和图片"}) {
		t.Fatal(tt.Menu())
	}
	snap(t, tt, "clipboard-menu")
	if err := tt.ChooseMenuItem("自动同步文本和图片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	cfg, err := settings.Load(path)
	if err != nil || cfg.AutoSyncClipboard || d.autoSync.Peek() {
		t.Fatal("preference did not persist", err)
	}
	for _, name := range []string{"退出全屏", "剪贴板", "断开", "收起"} {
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
