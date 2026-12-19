// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func pressControl(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("%s: %v %v", label, err, tt.Texts())
	}
	tt.Frame()
}

func TestSettingsPanel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	d := newDesk(path, sample())
	tt := ui.NewTester(d.view, 1056, 692)
	defer tt.Close()
	tt.Frame()
	pressControl(t, tt, "设置")
	snap(t, tt, "settings")
	pressControl(t, tt, "分辨率")
	snap(t, tt, "resolutions")
	pressControl(t, tt, windowMode)
	if !tt.HasText("调整窗口后，Mac 分辨率随之改变") {
		t.Fatal("missing hint", tt.Texts())
	}
	pressControl(t, tt, "快速")
	pressControl(t, tt, "显示性能信息")
	pressControl(t, tt, "连接后全屏")
	clip := d.autoSync.Peek()
	pressControl(t, tt, "自动同步文本和图片")
	tt.Resize(740, 612)
	tt.SetDark(true)
	pressControl(t, tt, "切换导航栏")
	snap(t, tt, "settings-dark")
	if err := tt.Focus("快速"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if d.wheelSpeed.Peek() != "标准" {
		t.Fatal("speed keyboard")
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if r, ok := tt.Find("自动同步文本和图片"); !ok || r.Y+r.H > 612 || r.X+r.W > 740 {
		t.Fatal(r)
	}
	saved := newDesk(path, savedConfig(t, path))
	if !saved.showStats.Peek() || saved.full.Peek() || saved.wheelSpeed.Peek() != "快速" || saved.autoSync.Peek() == clip || saved.resolution.Peek() != windowMode {
		t.Fatal(saved.showStats.Peek(), saved.full.Peek(), saved.wheelSpeed.Peek(), saved.autoSync.Peek(), saved.resolution.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	if d.page.Peek() != "library" || len(tt.Untracked()) != 0 {
		t.Fatal(d.page.Peek(), tt.Untracked())
	}
}

type unavailableVault struct{ testVault }

func (unavailableVault) Delete(string) error { return errors.New("offline") }

func TestDeviceDialogs(t *testing.T) {
	d := newDesk("", sample())
	h := d.current.Peek()
	v := testVault{}
	d.store = v
	d.record(h, "alex", true, "test")
	tt := ui.NewTester(d.view, 1056, 692)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("更多操作 Mac mini"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("移除设备…"); err != nil {
		t.Fatal(err)
	}
	snap(t, tt, "remove")
	if !tt.Focused("取消") {
		t.Error("cancel not focused")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	if d.prompt.open.Peek() || len(v) != 1 || len(d.cfg.Servers) != 2 {
		t.Fatal("enter must cancel")
	}
	d.edit(h)
	d.draftName.Set("书房")
	tt.SetDark(true)
	tt.Frame()
	tt.Resize(740, 612)
	snap(t, tt, "editor")
	pressControl(t, tt, "忘记密码")
	snap(t, tt, "forget")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if d.prompt.open.Peek() || len(v) != 1 || d.page.Peek() != "edit" || d.draftName.Peek() != "书房" {
		t.Fatal("escape must preserve draft")
	}
	pressControl(t, tt, "忘记密码")
	tt.ClickAt(ui.Point{X: 27, Y: 167})
	tt.Advance(time.Second)
	if d.prompt.open.Peek() || d.page.Peek() != "edit" || len(v) != 1 {
		t.Fatal("backdrop must cancel without click-through")
	}
	pressControl(t, tt, "忘记密码")
	d.store = unavailableVault{v}
	pressControl(t, tt, "确认忘记")
	snap(t, tt, "vault-error")
	if !d.prompt.open.Peek() || len(v) != 1 || !d.savedFor(h, "alex") {
		t.Fatal("failed delete")
	}
	d.store = v
	pressControl(t, tt, "确认忘记")
	tt.Advance(time.Second)
	if d.prompt.open.Peek() || len(v) != 0 || tt.HasText("忘记密码") || d.draftName.Peek() != "书房" {
		t.Fatal("forgot", tt.Texts())
	}
	pressControl(t, tt, "移除设备")
	pressControl(t, tt, "确认移除")
	tt.Advance(time.Second)
	if d.page.Peek() != "library" || len(d.cfg.Servers) != 1 || len(tt.Untracked()) != 0 {
		t.Fatal(d.page.Peek(), tt.Untracked())
	}
}

func TestFeedback(t *testing.T) {
	d := newDesk("", sample())
	var ctx *ui.Context
	tt := ui.NewTester(func() { ctx = ui.Current(); d.view() }, 900, 630)
	defer tt.Close()
	tt.Frame()
	if err := tt.RightClick("Mac mini"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("更换封面", "晚霞"); err != nil {
		t.Fatal(err)
	}
	tt.MoveTo(ui.Point{X: 90, Y: 88})
	snap(t, tt, "toast")
	if err := tt.Focus("撤销"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(10 * time.Second)
	pressControl(t, tt, "撤销")
	if d.cfg.Computers["mac-mini.local"].Cover != 0 {
		t.Fatal("undo failed")
	}
	tt.Advance(time.Second)
	const msg = "无法创建快捷方式，请检查开始菜单写入权限。"
	problem(ctx, msg)
	problem(ctx, msg)
	tt.SetDark(true)
	snap(t, tt, "toast-dark")
	pressControl(t, tt, "关闭提示")
	tt.Advance(time.Second)
	if tt.HasText(msg) {
		t.Fatal("duplicate")
	}
	success(ctx, "完成")
	tt.Advance(5 * time.Second)
	if tt.HasText("完成") || len(tt.Untracked()) != 0 {
		t.Fatal(tt.Texts(), tt.Untracked())
	}
}
func TestHelpTopics(t *testing.T) {
	d := newDesk("", sample())
	tt := ui.NewTester(d.view, 740, 612)
	defer tt.Close()
	tt.Frame()
	pressControl(t, tt, "切换导航栏")
	pressControl(t, tt, "使用帮助")
	pressControl(t, tt, "连接与显示")
	if !tt.HasText("一键直连") {
		t.Fatal(tt.Texts())
	}
	pressControl(t, tt, "复制粘贴")
	snap(t, tt, "help-copy")
	d.clipboardShortcut.Set(loadClipboardShortcut("Ctrl+Shift"))
	tt.Frame()
	if !tt.HasText("在 Mac 选中内容，按 Ctrl + Shift + C。看到成功提示后，在 Windows 按 Ctrl + V。复制文件时请保持 Finder 选中项不变。") {
		t.Fatal("help out of sync", tt.Texts())
	}
	d.clipboardShortcut.Set(loadClipboardShortcut("Menu"))
	tt.Frame()
	if !tt.HasText("在 Mac 选中内容，选择「剪贴板 → 复制到 Windows」。看到成功提示后，在 Windows 按 Ctrl + V。复制文件时请保持 Finder 选中项不变。") {
		t.Fatal("menu-only help", tt.Texts())
	}
	if !tt.HasText("自动同步文本和图片") || !tt.HasText("在 Mac 窗口用 Win + C 复制、Win + V 粘贴。在 Windows 用 Ctrl + C 和 Ctrl + V。") || len(tt.Untracked()) > 0 {
		t.Fatal(tt.Texts(), tt.Untracked())
	}
}
