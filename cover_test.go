// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"bytes"
	"encoding/base64"
	"image/jpeg"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestThumbnailAndMenu(t *testing.T) {
	if _, err := thumbnail(bytes.NewBufferString("not a photo")); err == nil {
		t.Fatal("invalid image")
	}
	if decodePhoto("bad") != nil {
		t.Fatal("invalid preview")
	}
	src, err := graphics.ReadFile("covers.png")
	if err != nil {
		t.Fatal(err)
	}
	s, err := thumbnail(bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != 768 || cfg.Height != 384 {
		t.Fatal("unexpected saved cover size")
	}
	if _, err := thumbnail(bytes.NewReader(raw)); err != nil {
		t.Fatal("JPEG", err)
	}
	root := t.TempDir()
	path := filepath.Join(root, "config.json")
	h := "mac-mini.local"
	d := newDesk(path, sample())
	d.edit(h)
	d.draftPhoto.Set(decodePhoto(s))
	d.commitDevice()
	d = newDesk(path, savedConfig(t, path))
	if d.photo(h) == nil || d.photo(h).encoded != s || d.wallpaper(h) == covers[0] {
		t.Fatal("lost photo after relaunch")
	}
	tt := ui.NewTester(d.view, 810, 614)
	defer tt.Close()
	tt.Frame()
	choose := func(labels ...string) {
		t.Helper()
		if err := tt.RightClick("Mac mini"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(labels...); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	choose("更换封面", "晚霞")
	if d.wallpaper(h) != covers[2] || d.photo(h) != nil || d.page.Peek() != "library" {
		t.Fatal("switch failed")
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.photo(h) == nil || d.photo(h).encoded != s {
		t.Fatal("undo lost previous cover")
	}
	choose("复制地址")
	if tt.Clipboard() != h {
		t.Fatal(tt.Clipboard())
	}
	choose("移除设备…")
	tt.Key(0, ui.KeyEscape)
	if d.page.Peek() != "library" || d.photo(h) == nil {
		t.Fatal("cancel removal from menu")
	}
	choose("编辑设备")
	snap(t, tt, "custom")
	if err := tt.Click("冰川"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if d.page.Peek() != "library" || d.photo(h) == nil {
		t.Fatal("cancel edit from menu")
	}
	if len(tt.Untracked()) > 0 {
		t.Fatal(tt.Untracked())
	}
}

func TestLibraryConnectActions(t *testing.T) {
	cfg := sample()
	h := "mac-mini.local"
	c := cfg.Computers[h]
	c.SavedAccount = c.Username
	cfg.Computers[h] = c
	d := newDesk("", cfg)
	d.store = testVault{}
	tt := ui.NewTester(d.view, 740, 612)
	defer tt.Close()
	tt.Frame()
	if tt.HasText("直连 MacBook Pro") {
		t.Fatal("quick connect without saved account")
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("直连 Mac mini")
	if d.current.Peek() != h || !d.remember.Peek() || d.page.Peek() != "connect" {
		t.Fatal("saved account not selected")
	}
	click("返回")
	click("列表视图")
	click("连接 MacBook Pro")
	if d.remember.Peek() || d.current.Peek() == h || !tt.Focused("账户名称") {
		t.Fatal("credentials carried over")
	}
	click("返回")
	click("切换导航栏")
	snap(t, tt, "small-list")
	click("直连 Mac mini")
	if d.current.Peek() != h || !d.remember.Peek() {
		t.Fatal("incorrect direct action")
	}
}
