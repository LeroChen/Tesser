package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Pre-migration shortcuts must keep resolving across address edits.
func connectArgs(host string) []string { return []string{"--connect", legacyDeviceID(host)} }

func TestDirectLaunch(t *testing.T) {
	cfg := sample()
	h := cfg.Servers[0]
	entry := cfg.Computers[h]
	entry.SavedAccount = entry.Username
	cfg.Computers[h] = entry
	d := newDesk("", cfg)
	args := connectArgs(h)
	if d.resolveLaunch(args) != h || strings.Contains(strings.Join(args, " "), h) || len(d.taskList()) != 1 || !slices.Equal(d.taskList()[0].Args, args) {
		t.Fatal("invalid link")
	}
	for _, bad := range [][]string{nil, {"--connect", h}, {"--connect", args[1], "--extra"}, connectArgs("unknown.local")} {
		if d.resolveLaunch(bad) != "" {
			t.Fatal("accepted bad link")
		}
	}
	d.state.Set(live)
	d.addr.Set(h)
	d.launch(connectArgs(cfg.Servers[1]))
	if d.state.Peek() != live || d.addr.Peek() != h {
		t.Fatal("disrupted existing session")
	}
	d.state.Set(home)
	d.launch(connectArgs(cfg.Servers[1]))
	if d.page.Peek() != "connect" || d.remember.Peek() || d.state.Peek() != home {
		t.Fatal("missing account must not connect")
	}
	d.cfg.RemoveServer(h)
	d.launch(args)
	if d.notice.Peek() == "" || d.page.Peek() != "library" {
		t.Fatal("removed device")
	}
	for _, name := range []string{"../test", "..", "硬盘:\\Test", "\u202eexe.cmd", "A/B"} {
		label := shortcutName(name)
		if !filepath.IsLocal(label) || filepath.Base(label) != label || filepath.Ext(label) != ".lnk" || strings.Contains(label, "直连") {
			t.Fatal(label)
		}
	}
}
func TestFeaturedDevice(t *testing.T) {
	cfg := sample()
	cfg.Servers = cfg.Servers[:1]
	h := cfg.Servers[0]
	c := cfg.Computers[h]
	c.SavedAccount = c.Username
	c.Name = "Studio-mini"
	cfg.Computers[h] = c
	d := newDesk("", cfg)
	tt := ui.NewTester(d.view, 1056, 692)
	defer tt.Close()
	snap(t, tt, "device")
	for _, name := range []string{"直连 Studio-mini", "连接详情", "添加快捷方式", "更多操作 Studio-mini"} {
		if _, ok := tt.Find(name); !ok {
			t.Fatal(name)
		}
	}
	if err := tt.Click("更多操作 Studio-mini"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tt.Menu(), "添加到桌面") || !slices.Contains(tt.Menu(), "添加到开始菜单") {
		t.Fatal(tt.Menu())
	}
	tt.ChooseMenuItem("打开连接页")
	tt.Frame()
	if d.page.Peek() != "connect" {
		t.Fatal("settings")
	}
	d.showLibrary("全部设备")
	tt.SetDark(true)
	tt.Resize(884, 620)
	snap(t, tt, "device-dark")
}
func TestToolbarAcrylic(t *testing.T) {
	d := newDesk("", sample())
	d.state.Set(live)
	d.full.Set(false)
	d.toolbar.Set(true)
	tt := ui.NewTester(func() {
		applyTheme(ui.Current())
		ui.Box().Style(s.Grow(1), s.Width(s.Percent(100))).Children(func() {
			ui.Image(covers[1]).Fit(ui.Cover).Style(s.Width(s.Percent(100)), s.Height(s.Percent(100)))
			d.overlays()
		})
	}, 824, 220)
	defer tt.Close()
	snap(t, tt, "acrylic")
	if err := tt.Click("固定控制栏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	d.trackEdge(120, 180, 824)
	if !d.toolbar.Peek() || !d.pinned.Peek() {
		t.Fatal("pin did not stick")
	}
	tt.SetDark(true)
	tt.Advance(time.Second)
	snap(t, tt, "acrylic-dark")
	if err := tt.Click("取消固定"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	snap(t, tt, "solid")
	d.trackEdge(120, 180, 824)
	if d.toolbar.Peek() || d.pinned.Peek() {
		t.Fatal("unpin")
	}
}
func TestDeviceShortcutMenus(t *testing.T) {
	cfg := sample()
	for _, host := range cfg.Servers {
		c := cfg.Computers[host]
		c.Name = "Mac mini"
		cfg.Computers[host] = c
	}
	d := newDesk("", cfg)
	if d.linkName(cfg.Servers[0]) == d.linkName(cfg.Servers[1]) {
		t.Fatal("same-name Macs share a link")
	}
	for _, host := range cfg.Servers {
		if d.resolveLaunch(connectArgs(host)) != host {
			t.Fatal("wrong launch target")
		}
	}
	d.pick(cfg.Servers[1])
	tt := ui.NewTester(d.view, 740, 612)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("添加快捷方式"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tt.Menu(), []string{"添加到开始菜单", "添加到桌面"}) {
		t.Fatal(tt.Menu())
	}
	tt.ChooseMenuItem("添加到开始菜单")
	tt.Frame()
	if d.state.Peek() != home || d.page.Peek() != "connect" {
		t.Fatal("shortcut launched a session")
	}
}
func TestShortcutKeepsLibraryHidden(t *testing.T) {
	cfg := sample()
	a, b := cfg.Servers[0], cfg.Servers[1]
	c := cfg.Computers[a]
	c.SavedAccount = c.Username
	cfg.Computers[a] = c
	root := newDesk("", cfg)
	g := newWindowSet(root)
	for _, args := range [][]string{nil, connectArgs("removed.local"), {"--connect", a}, {"--unknown"}} {
		if g.libraryOptions(args).Hidden || g.hidden {
			t.Fatal("no visible fallback", args)
		}
	}
	if !g.libraryOptions(connectArgs(a)).Hidden || !g.hidden {
		t.Fatal("library will flash")
	}
	first, req, fresh := g.prepareShortcut(a)
	if !fresh || !first.fromShortcut || !req.remember || req.host != a || req.user != c.Username || req.password != "" || first.state.Peek() != waiting {
		t.Fatal("direct launch should use saved credential")
	}
	root.edit(a)
	second, _, fresh := g.prepareShortcut(b)
	if !fresh || !g.hidden || second.state.Peek() != signIn || root.page.Peek() != "edit" || root.current.Peek() != a {
		t.Fatal("shortcut took over library")
	}
	root.launch(connectArgs(a))
	if !g.hidden || len(g.sessions) != 2 || g.sessions[endpoint(a)] != first {
		t.Fatal("duplicate launch")
	}
	tt := ui.NewTester(second.view, 740, 520)
	defer tt.Close()
	snap(t, tt, "login")
	if !tt.Focused("账户名称") || !tt.HasText("登录密码") || tt.HasText("全部设备") {
		t.Fatal(tt.Texts())
	}
	pressControl(t, tt, "连接 Mac")
	if second.notice.Peek() == "" || second.state.Peek() != signIn {
		t.Fatal("empty credentials")
	}
	tt.Resize(560, 448)
	tt.SetDark(true)
	second.notice.Set(connectionFailure(errSavedPassword))
	snap(t, tt, "login-retry")
	if button, ok := tt.Find("连接 Mac"); !ok || button.X+button.W > 560 || button.Y+button.H > 448 {
		t.Fatalf("login action off screen: %v", button)
	}
	if len(tt.Untracked()) != 0 {
		t.Fatal(tt.Untracked())
	}
}
