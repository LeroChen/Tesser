package main

import (
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"testing"
)

func TestLibraryInteractions(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Tesser", "config.json")
	d := newDesk(path, sample())
	tt := ui.NewTester(d.view, 810, 614)
	defer tt.Close()
	click := func(title string) {
		t.Helper()
		if err := tt.Click(title); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyF)
	if !tt.Focused("搜索设备") {
		t.Fatal("search focus")
	}
	tt.Type("book-PRO")
	if tt.HasText("取消收藏 Mac mini") || !tt.HasText("收藏 MacBook Pro") {
		t.Fatal("host filter")
	}
	tt.Key(0, ui.KeyEnter)
	if d.current.Peek() != "macbook-pro.local" || !tt.Focused("账户名称") {
		t.Fatal("open from search")
	}
	tt.Type("demo")
	tt.Key(0, ui.KeyEnter)
	if !tt.Focused("登录密码") {
		t.Fatal("password focus")
	}
	tt.Type("dummy")
	tt.Key(0, ui.KeyEscape)
	if d.password.Peek() != "" || d.page.Peek() != "library" || d.query.Peek() == "" {
		t.Fatal("return or password reset")
	}
	tt.Key(0, ui.KeyEscape)
	click("收藏 MacBook Pro")
	if d.page.Peek() != "library" || !d.cfg.Computers["macbook-pro.local"].Favorite {
		t.Fatal("favorite click also opened card")
	}
	click("我的收藏")
	click("取消收藏 Mac mini")
	click("取消收藏 MacBook Pro")
	if !tt.HasText("还没有收藏") {
		t.Fatal("empty favorites")
	}
	click("全部设备")
	click("列表视图")
	tt.Key(ui.Ctrl, ui.KeyN)
	if !tt.Focused("Mac 地址") {
		t.Fatal("new device shortcut")
	}
	tt.Type("studio.local")
	click("晚霞")
	click("保存设备")
	if d.page.Peek() != "connect" {
		t.Fatal("save")
	}
	click("编辑设备")
	click("移除设备")
	tt.Key(0, ui.KeyEscape)
	if d.page.Peek() != "edit" {
		t.Fatal("remove cancel")
	}
	click("取消")
	tt.Key(ui.Alt, ui.KeyLeft)
	if d.page.Peek() != "library" {
		t.Fatal("back")
	}
	restored := newDesk(path, savedConfig(t, path))
	if restored.cfg.Computers["studio.local"].Cover != 3 || !restored.listMode.Peek() || restored.cfg.Computers["mac-mini.local"].Favorite {
		t.Fatal("view preferences did not persist")
	}
	click("网格视图")
	tt.MoveTo(ui.Point{X: 36, Y: 25})
	tt.Resize(1216, 716)
	snap(t, tt, "wide")
	tt.Resize(810, 614)
	snap(t, tt, "narrow")
	if len(tt.Untracked()) != 0 {
		t.Error(tt.Untracked())
	}
}
func TestTileAndKeyboard(t *testing.T) {
	cfg := sample()
	cfg.Servers = []string{"work.local"}
	d := newDesk("", cfg)
	tt := ui.NewTester(d.view, 810, 614)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("work"); err != nil {
		t.Fatal(err)
	}
	if d.page.Peek() != "connect" {
		t.Fatal("no response to card")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Type("unknown")
	if !tt.HasText("没有匹配的设备") {
		t.Fatal("empty results")
	}
	tt.Key(0, ui.KeyEscape)
	if d.query.Peek() != "" {
		t.Fatal("clear search")
	}
	if err := tt.Focus("work"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	if d.page.Peek() != "connect" {
		t.Fatal("keyboard card activation")
	}
}
