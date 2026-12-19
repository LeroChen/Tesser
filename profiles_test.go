package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/LeroChen/Tesser/internal/settings"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"time"
)

type testVault map[string][]byte

func (v testVault) Get(k string) ([]byte, error) {
	if b, ok := v[k]; ok {
		return b, nil
	}
	return nil, mygo.ErrSecretNotFound
}
func (v testVault) Set(k string, b []byte) error { v[k] = b; return nil }
func (v testVault) Delete(k string) error        { delete(v, k); return nil }

func savedConfig(t *testing.T, path string) settings.Config {
	t.Helper()
	cfg, err := settings.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestProfiles(t *testing.T) {
	file := filepath.Join(t.TempDir(), "Tesser", "config.json")
	cfg := sample()
	cfg.Servers = append(cfg.Servers, "rdp://other", cfg.Servers[0])
	if err := cfg.Save(file); err != nil {
		t.Fatal(err)
	}
	d := newDesk(file, savedConfig(t, file))
	if d.remember.Peek() || len(d.cfg.Servers) != 2 {
		t.Fatal("invalid device list")
	}
	v := testVault{}
	d.store = v
	h := d.current.Peek()
	const pass = "fictional-password-for-automated-test"
	d.record(h, "alex", true, pass)
	d.save()
	b, e := os.ReadFile(file)
	if e != nil || bytes.Contains(b, []byte(pass)) {
		t.Fatal("plaintext persisted or missing config")
	}
	d = newDesk(file, savedConfig(t, file))
	d.store = v
	if !d.remember.Peek() || !d.savedFor(h, "alex") || d.savedFor(h, "different") {
		t.Fatal("unexpected account selection")
	}
	d.edit(h)
	d.draftHost.Set("another.local")
	d.commitDevice()
	if len(v) != 0 || d.user.Peek() != "" || d.remember.Peek() {
		t.Fatal("credentials followed edited address")
	}
	if err := d.removeDevice(d.current.Peek()); err != nil {
		t.Fatal(err)
	}
	if d.current.Peek() != "macbook-pro.local" {
		t.Fatal("did not select remaining device")
	}
	if err := d.removeDevice(d.current.Peek()); err != nil {
		t.Fatal(err)
	}
	if d.page.Peek() != "library" {
		t.Fatal("missing empty state")
	}
	d.draftHost.Set("ard://mac.local")
	d.draftName.Set("Studio")
	d.commitDevice()
	if d.name("ard://mac.local") != "Studio" || d.page.Peek() != "connect" {
		t.Fatal("device was not saved")
	}
}

func TestAddressIdentityAndCredentialBoundary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	d := newDesk(path, sample())
	v := testVault{}
	d.store = v
	h := d.current.Peek()
	shortcut := connectArgs(h)
	d.record(h, "alex", true, "test-only")
	d.edit(h)
	d.draftHost.Set("MAC-MINI.local:5900")
	d.commitDevice()
	if len(v) != 1 || !d.savedFor(h, "alex") || d.resolveLaunch(shortcut) != h {
		t.Fatal("equivalent edit broke login or shortcut")
	}
	d.edit(h)
	d.draftHost.Set("new.local")
	d.commitDevice()
	if len(v) != 0 || d.remember.Peek() || d.user.Peek() != "" {
		t.Fatal("credentials followed a new endpoint")
	}
	d.edit("")
	d.draftHost.Set(h)
	d.commitDevice()
	restored := newDesk(path, savedConfig(t, path))
	if restored.resolveLaunch(shortcut) != "new.local" || restored.cfg.Computers[h].ID == shortcut[1] {
		t.Fatal("reusing an old address hijacked a shortcut")
	}
}

func TestPerDeviceDisplayPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	d := newDesk(path, sample())
	a, b := d.cfg.Servers[0], d.cfg.Servers[1]
	d.pick(a)
	tt := ui.NewTester(d.view, 1056, 692)
	defer tt.Close()
	tt.Frame()
	pressControl(t, tt, "连接后全屏")
	if d.cfg.Computers[a].Display.Mode != "" {
		t.Fatal("changing fullscreen pinned the resolution")
	}
	pressControl(t, tt, "分辨率")
	pressControl(t, tt, windowMode)
	pressControl(t, tt, "返回")
	root := newDesk(path, savedConfig(t, path))
	g := newWindowSet(root)
	one, _ := g.reserve(connectionRequest{host: a})
	two, _ := g.reserve(connectionRequest{host: b})
	if one.full.Peek() || one.resolution.Peek() != windowMode || !two.full.Peek() || two.resolution.Peek() != originalMode {
		t.Fatal("device display settings leaked or were not retained")
	}
	one.full.Set(true)
	one.resolution.Set(originalMode)
	one.save()
	if mode, full := root.displayFor(a); mode != windowMode || full {
		t.Fatal("session changed saved device options")
	}
	d.pick(a)
	tt.Frame()
	pressControl(t, tt, "恢复默认设置")
	d.resolution.Set("2560 × 1440")
	if mode, full := d.displayFor(a); mode != d.resolution.Peek() || !full {
		t.Fatal("reset failed to resume inheritance")
	}
}

func TestRetiredPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	raw := []byte(`{"ManualCursorSize":true,"CursorPercent":175,"HighPerformance":false,"MCPEnabled":true,"FullScreen":false,"DisplayMode":"window","Servers":["mini"],"Computers":{"mini":{"Name":"Mac mini","Username":"alex","SavedAccount":"alex"}}}`)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	d := newDesk(path, savedConfig(t, path))
	if d.full.Peek() || d.resolution.Peek() != windowMode || !d.savedFor("mini", "alex") {
		t.Fatal("device or current preferences lost")
	}
	d.save()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"ManualCursorSize", "CursorPercent", "MCPEnabled", "HighPerformance"} {
		if bytes.Contains(data, []byte(key)) {
			t.Fatalf("obsolete setting %s", key)
		}
	}
}

func TestCompact(t *testing.T) {
	d := newDesk("", sample())
	d.pick("mac-mini.local")
	tt := ui.NewTester(d.view, 810, 614)
	defer tt.Close()
	d.notice.Set("请输入 Mac 的账户名称和登录密码。")
	snap(t, tt, "compact")
	for _, name := range []string{"连接 Mac", "编辑设备", "连接后全屏", "使用帮助"} {
		r, ok := tt.Find(name)
		if !ok || r.Y < 0 || r.Y+r.H > 614 || r.X+r.W > 810 {
			t.Fatalf("clipped %s %v", name, r)
		}
	}
	d.state.Set(live)
	tt.Frame()
	tt.MoveTo(ui.Point{X: 405, Y: 3})
	tt.Frame()
	if !d.toolbar.Peek() {
		t.Fatal("center tab inaccessible")
	}
	tt.Advance(time.Second)
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	if d.toolbar.Peek() {
		t.Fatal("toolbar still shown")
	}
}
