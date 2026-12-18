package main

import (
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/LeroChen/Tesser/internal/settings"
	"github.com/egoist/mygo/ui"
)

func sample() settings.Config {
	cfg := settings.Defaults()
	cfg.FullScreen = true
	cfg.Servers = []string{"mac-mini.local", "macbook-pro.local"}
	cfg.Computers = map[string]settings.Computer{"mac-mini.local": {Name: "Mac mini", Username: "alex", Favorite: true, Last: time.Now().Add(-time.Minute)}, "macbook-pro.local": {Name: "MacBook Pro", Last: time.Now().Add(-time.Hour)}}
	return cfg
}
func snap(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	tt.Frame()
	tt.Advance(time.Second)
	if path := os.Getenv("TESSER_SHOT"); path != "" {
		f, err := os.Create(path + name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// Render the same synthetic library in both themes without a connection,
// saved credentials or access to a user's local settings.
func TestLibraryThemes(t *testing.T) {
	cfg := sample()
	cfg.Servers = append(cfg.Servers, "mac-studio.local")
	cfg.Computers["mac-studio.local"] = settings.Computer{Name: "Mac Studio", Last: time.Now().Add(-2 * time.Hour)}
	root := newDesk("", cfg)
	root.store = testVault{}
	group := newWindowSet(root)
	remote, _ := group.reserve(connectionRequest{host: cfg.Servers[0]})
	remote.state.Set(live)
	tt := ui.NewTester(root.view, 1184, 612)
	defer tt.Close()
	for i, theme := range []string{"devices", "devices-dark"} {
		tt.SetDark(i == 1)
		snap(t, tt, theme)
		for _, title := range []string{"Mac mini", "MacBook Pro", "Mac Studio", "已连接", "设置"} {
			if !tt.HasText(title) {
				t.Fatalf("%s missing %s", theme, title)
			}
		}
	}
}

func TestTesser(t *testing.T) {
	d := newDesk("", sample())
	tt := ui.NewTester(d.view, 1024, 732)
	defer tt.Close()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%v %q", err, tt.Texts())
		}
		tt.Frame()
	}
	snap(t, tt, "home")
	click("列表视图")
	snap(t, tt, "list")
	click("网格视图")
	click("Mac mini")
	snap(t, tt, "connect")
	click("连接 Mac")
	if d.state.Peek() != home || d.notice.Peek() == "" {
		t.Fatal("missing credentials accepted")
	}
	if !tt.HasText("高性能模式") || tt.HasText("共享 Mac 屏幕") || !tt.HasText("连接时 Mac 本机可能息屏") {
		t.Fatal(tt.Texts())
	}
	click("返回")
	click("MacBook Pro")
	snap(t, tt, "laptop")
	click("返回")
	click("添加 Mac")
	snap(t, tt, "add")
	click("取消")
	click("使用帮助")
	snap(t, tt, "help")
	click("返回")
	d.notice.Set("正在准备虚拟屏幕  ·  3840 × 2160")
	d.state.Set(waiting)
	snap(t, tt, "waiting")
	if !tt.HasText("取消连接") {
		t.Fatal(tt.Texts())
	}
	d.state.Set(live)
	tt.Frame()
	if !d.canvas.Valid() || d.canvas.Bounds().H < 720 || d.canvas.Bounds().W < 980 {
		t.Fatalf("canvas %v", d.canvas.Bounds())
	}
	d.toolbar.Set(true)
	snap(t, tt, "toolbar")
	if tt.HasText("刷新画面") || tt.HasText("指针 跟随 Mac") || !tt.HasText("F11") {
		t.Fatal(tt.Texts())
	}
	click("收起")
	tt.Advance(time.Second)
	tt.Frame()
	d.state.Set(home)
	tt.Frame()
	if len(tt.Untracked()) != 0 {
		t.Error(tt.Untracked())
	}
}
