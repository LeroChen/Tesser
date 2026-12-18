package main

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/egoist/mygo/ui"
)

func TestDisplayChoices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	d := newDesk(path, sample())
	if d.resolution.Peek() != originalMode || d.dynamic || d.showStats.Peek() {
		t.Fatal("wrong defaults")
	}
	d.state.Set(live)
	d.toolbar.Set(true)
	tt := ui.NewTester(d.view, 740, 612)
	defer tt.Close()
	tt.Frame()
	choose := func(label string) {
		t.Helper()
		if err := tt.Click("显示"); err != nil {
			t.Fatal(err)
		}
		tt.ChooseMenuItem(label)
		tt.Frame()
	}
	choose("跟随窗口")
	if !d.dynamic {
		t.Fatal("cannot enter dynamic mode")
	}
	d.resizeTimer = time.NewTimer(time.Hour)
	prev := d.resizeID
	choose("3840 × 2160")
	if d.dynamic || d.resizeID == prev || d.resizeTimer != nil {
		t.Fatal("pending resize survived fixed mode")
	}
	d.session = &viewer.Session{}
	d.session.Media = "HEVC 4:4:4 3840×2160"
	d.session.OriginalSize = image.Pt(2560, 1440)
	choose("显示性能信息")
	d.toolbar.Set(false)
	tt.Frame()
	if !d.showStats.Peek() || d.mode.Peek() == "" || !tt.HasText(d.mode.Peek()) {
		t.Fatal("overlay missing", tt.Texts())
	}
	d.toolbar.Set(true)
	tt.Frame()
	restored := newDesk(path, savedConfig(t, path))
	if !restored.showStats.Peek() || restored.resolution.Peek() != "3840 × 2160" || restored.dynamic {
		t.Fatal("settings lost")
	}
	choose("显示性能信息")
	if d.showStats.Peek() || d.mode.Peek() != "" {
		t.Fatal("overlay still active")
	}
	choose("原始分辨率   2560 × 1440")
	if d.dynamic || d.resolution.Peek() != originalMode {
		t.Fatal("failed to restore original")
	}
	for range 30 {
		d.scheduleResize()
		d.fastResize()
	}
	if d.resizeTimer != nil {
		t.Fatal("window event scheduled remote resize")
	}
}

func TestOriginalResolutionBounds(t *testing.T) {
	for _, pair := range [][2]image.Point{
		{image.Pt(2560, 1600), image.Pt(2560, 1600)},
		{image.Pt(5120, 2880), image.Pt(3840, 2160)},
		{image.Pt(5120, 2160), image.Pt(3840, 1620)},
		{image.Pt(3025, 1965), image.Pt(3024, 1964)},
	} {
		if got := rfb.OriginalDisplaySize(pair[0]); got != pair[1] {
			t.Fatalf("%v -> %v", pair[0], got)
		}
	}
}

func TestWheelMotion(t *testing.T) {
	t0 := time.Unix(1, 0)
	var w wheelMotion
	w.add(99, false, "标准", t0)
	first := w.ticks
	if first < 55 || first > 65 {
		t.Fatal(first)
	}
	w.add(99, false, "标准", t0.Add(40*time.Millisecond))
	if w.ticks <= 2*first {
		t.Fatal("no acceleration")
	}
	for range 50 {
		w.add(99, false, "快速", t0.Add(50*time.Millisecond))
	}
	if w.ticks != 144 {
		t.Fatal("unbounded queue")
	}
	w.add(-99, false, "标准", t0.Add(60*time.Millisecond))
	if w.ticks != -first || w.take() != -6 {
		t.Fatal("old direction leaked")
	}
	w = wheelMotion{}
	for range 8 {
		w.add(.25, true, "标准", t0)
	}
	if w.ticks != 1 {
		t.Fatal("precision lost", w)
	}
}

func TestDirectAndTaggedClipboard(t *testing.T) {
	var l clipboardLink
	now := time.Now()
	p := clipboardData{text: "复制造型 ✓"}
	l.arm(now, 55, true)
	if !l.accept(now, 55, true, 0, 1, p) {
		t.Fatal("direct push rejected")
	}
	l.arm(now, 55, true)
	if !l.pull(now.Add(240*time.Millisecond), 55, false) {
		t.Fatal("missed fallback")
	}
	if l.accept(now, 55, true, 1, 2, p) {
		t.Fatal("accepted stale id")
	}
	if !l.accept(now, 55, true, 2, 2, p) {
		t.Fatal("matching response rejected")
	}
	if l.accept(now, 55, true, 2, 2, p) {
		t.Fatal("duplicate write")
	}
	l.arm(now, 55, true)
	if l.accept(now, 56, true, 0, 3, p) {
		t.Fatal("overwrote local copy")
	}
}
