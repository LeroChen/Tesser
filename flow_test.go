// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSavedAccountPage(t *testing.T) {
	cfg := sample()
	h := cfg.Servers[0]
	c := cfg.Computers[h]
	c.SavedAccount = c.Username
	cfg.Computers[h] = c
	d := newDesk("", cfg)
	d.store = testVault{}
	d.pick(h)
	tt := ui.NewTester(d.view, 1056, 692)
	defer tt.Close()
	snap(t, tt, "saved")
	if !tt.Focused("连接 Mac") || !tt.HasText("已保存密码") || tt.HasText("登录密码") {
		t.Fatal(tt.Texts())
	}
	pressControl(t, tt, "更改登录信息")
	if !tt.Focused("登录密码") {
		t.Fatal("password not focused")
	}
	tt.Type("fake")
	tt.Key(ui.Shift, ui.KeyTab)
	if !tt.Focused("账户名称") {
		t.Fatal("keyboard navigation")
	}
	tt.Type("2")
	if d.password.Peek() != "" || d.remember.Peek() {
		t.Fatal("account change retained old credentials")
	}
	pressControl(t, tt, "返回")
	tt.SetDark(true)
	tt.Resize(740, 612)
	pressControl(t, tt, "切换导航栏")
	d.pick(h)
	d.state.Set(waiting)
	tt.Frame()
	d.requirePassword = true
	d.state.Set(home)
	d.notice.Set(connectionFailure(errSavedPassword))
	tt.MoveTo(ui.Point{X: 150, Y: 342})
	snap(t, tt, "retry")
	if d.useStoredPassword(h, c.Username) || tt.HasText("已保存密码") || !tt.Focused("登录密码") {
		t.Fatal("unexpected retry", tt.Texts())
	}
	tt.Type("test")
	if d.notice.Peek() != "" {
		t.Fatal("password edit did not clear warning")
	}
	tt.Key(0, ui.KeyEscape)
	if d.password.Peek() != "" || len(tt.Untracked()) > 0 {
		t.Fatal("cleanup", tt.Untracked())
	}
}

func TestStartHint(t *testing.T) {
	d := newDesk("", sample())
	var ctx *ui.Context
	tt := ui.NewTester(func() { ctx = ui.Current(); d.view() }, 740, 612)
	defer tt.Close()
	tt.Frame()
	opened := 0
	reveal := func() { opened++ }
	startMenuNotice(ctx, "example", true, reveal)
	snap(t, tt, "pin")
	if !tt.HasText("已添加到「开始」的应用列表") {
		t.Fatal(tt.Texts())
	}
	pressControl(t, tt, "定位")
	tt.Advance(time.Second)
	startMenuNotice(ctx, "example", false, reveal)
	tt.Frame()
	if !tt.HasText("应用列表已有同名项目，未覆盖") {
		t.Fatal(tt.Texts())
	}
	pressControl(t, tt, "关闭提示")
	if opened != 1 {
		t.Fatal("unexpected reveal")
	}
}

func TestLibraryRecovery(t *testing.T) {
	cfg := sample()
	h := cfg.Servers[0]
	c := cfg.Computers[h]
	c.Favorite = false
	cfg.Computers[h] = c
	d := newDesk("", cfg)
	tt := ui.NewTester(d.view, 840, 620)
	defer tt.Close()
	tt.Frame()
	pressControl(t, tt, "我的收藏")
	snap(t, tt, "favorites")
	pressControl(t, tt, "查看全部设备")
	if d.library.Peek() != "全部设备" {
		t.Fatal(d.library.Peek())
	}
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Type("unknown")
	snap(t, tt, "search")
	pressControl(t, tt, "清除搜索")
	if !tt.Focused("搜索设备") || d.query.Peek() != "" {
		t.Fatal("search focus")
	}
}

func TestLongDeviceIdentity(t *testing.T) {
	cfg := sample()
	h := cfg.Servers[0]
	c := cfg.Computers[h]
	c.Alias = strings.Repeat("我的 Mac mini ", 15)
	c.Username = strings.Repeat("example", 10)
	c.SavedAccount = c.Username
	cfg.Computers[h] = c
	d := newDesk("", cfg)
	d.pick(h)
	d.navMode.Set(1)
	tt := ui.NewTester(d.view, 740, 612)
	defer tt.Close()
	snap(t, tt, "long-name")
	for _, name := range []string{"连接 Mac", "更改登录信息", "编辑设备", "添加快捷方式"} {
		if r, ok := tt.Find(name); !ok || r.X+r.W > 740 || r.Y+r.H > 612 || r.W < 70 {
			t.Fatal(name, r)
		}
	}
}
func TestSingleDeviceActions(t *testing.T) {
	cfg := sample()
	cfg.Servers = cfg.Servers[:1]
	d := newDesk("", cfg)
	tt := ui.NewTester(d.view, 740, 612)
	defer tt.Close()
	snap(t, tt, "first")
	for _, label := range []string{"连接 Mac mini", "编辑设备", "添加快捷方式"} {
		if r, ok := tt.Find(label); !ok || r.X+r.W > 740 || r.W < 68 {
			t.Fatal(label, r)
		}
	}
	pressControl(t, tt, "编辑设备")
	if d.page.Peek() != "edit" {
		t.Fatal("missing edit")
	}
	pressControl(t, tt, "取消")
	pressControl(t, tt, "连接 Mac mini")
	if d.page.Peek() != "connect" {
		t.Fatal("missing connect")
	}
}
