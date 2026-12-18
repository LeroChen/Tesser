// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestWindowLayout(t *testing.T) {
	d := newDesk("", sample())
	tt := ui.NewTester(d.view, 1056, 692)
	defer tt.Close()
	tt.SetTitleBar(ui.TitleBar{Height: captionHeight, Right: 138})
	if !tt.DragRegionAt(ui.Point{X: 168, Y: 24}) || tt.DragRegionAt(ui.Point{X: 528, Y: 24}) {
		t.Fatal("title bar dragging overlaps search or misses free space")
	}
	tt.SetDark(true)
	snap(t, tt, "dark")
	tt.Resize(740, 612)
	if tt.HasText("最近连接") {
		t.Fatal("narrow navigation not collapsed")
	}
	if err := tt.Click("切换导航栏"); err != nil {
		t.Fatal(err)
	}
	snap(t, tt, "expanded")
	if !tt.HasText("最近连接") {
		t.Fatal("manual expansion failed")
	}
	d.pick("mac-mini.local")
	d.notice.Set("请输入 Mac 的账户名称和登录密码。")
	snap(t, tt, "small")
	if r, ok := tt.Find("连接 Mac"); !ok || r.Y+r.H > 612 || r.X+r.W > 740 {
		t.Fatalf("connect action outside window: %+v", r)
	}
	tt.Resize(1056, 692)
	d.clearError()
	snap(t, tt, "dark-connect")
	d.state.Set(live)
	tt.Frame()
	if r := d.canvas.Bounds(); r.H != 692 || r.Y != 0 || r.W != 1056 {
		t.Fatalf("windowed canvas: %v", r)
	}
	tt.SetTitleBar(ui.TitleBar{})
	if r := d.canvas.Bounds(); r.H != 692 || r.Y != 0 || r.W != 1056 {
		t.Fatalf("full screen canvas: %v", r)
	}
	if len(tt.Untracked()) > 0 {
		t.Fatal(tt.Untracked())
	}
}

func TestDeviceMenu(t *testing.T) {
	d := newDesk("", sample())
	tt := ui.NewTester(d.view, 810, 614)
	defer tt.Close()
	tt.Frame()
	if err := tt.RightClick("MacBook Pro"); err != nil {
		t.Fatal(err)
	}
	tt.ChooseMenuItem("收藏")
	tt.Frame()
	if !d.cfg.Computers["macbook-pro.local"].Favorite || d.page.Peek() != "library" {
		t.Fatal("context menu favorite", tt.Menu())
	}
	d.listMode.Set(true)
	tt.Frame()
	if err := tt.Click("更多操作 MacBook Pro"); err != nil {
		t.Fatal(err)
	}
	tt.ChooseMenuItem("编辑设备")
	tt.Frame()
	if d.page.Peek() != "edit" || d.current.Peek() != "macbook-pro.local" || d.draftHost.Peek() != d.current.Peek() {
		t.Fatal("wrong device", tt.Menu())
	}
	d.showLibrary("全部设备")
	tt.Frame()
	if err := tt.RightClick("Mac mini"); err != nil {
		t.Fatal(err)
	}
	tt.ChooseMenuItem("移除设备…")
	tt.Frame()
	if d.page.Peek() != "library" || !d.prompt.open.Peek() || len(d.cfg.Servers) != 2 || d.prompt.host != "mac-mini.local" {
		t.Fatal("confirmation missing")
	}
}
