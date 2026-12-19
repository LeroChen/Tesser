package main

import (
	"image"
	"math"
	"testing"

	"github.com/LeroChen/Tesser/viewer"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestFrameFit(t *testing.T) {
	for _, p := range []image.Point{{1920, 1080}, {2560, 1600}, {1080, 1920}, {3440, 1440}, {1512, 982}} {
		for _, work := range []mygo.Rectangle{{X: -1920, Y: 0, Width: 1920, Height: 1040}, {X: 32, Y: -960, Width: 1280, Height: 928}} {
			for width := 364; width < 2580; width += 13 {
				cur := mygo.Rectangle{X: work.X - 10, Y: work.Y + 433, Width: width, Height: 612}
				r := fittedWindow(cur, work, p)
				if r.X < work.X || r.Y < work.Y || r.X+r.Width > work.X+work.Width || r.Y+r.Height > work.Y+work.Height {
					t.Fatalf("outside display: %v on %v", r, work)
				}
				if again := fittedWindow(r, work, p); again != r {
					t.Fatalf("drift: %v -> %v, %v", r, again, p)
				}
				box := viewer.Fit(float32(r.Width), float32(r.Height), p.X, p.Y)
				if box.X != 0 || box.Y != 0 {
					t.Fatal("bars", p, r, box)
				}
				for _, scale := range []float32{1, 1.25, 1.5, 2} {
					target := displayPixels(r.Width, r.Height, scale)
					if target.X > 3840 || target.Y > 2160 || target.X%2 != 0 || target.Y%2 != 0 {
						t.Fatal(target)
					}
					if r.Height >= 200 && r.Width >= 320 && math.Abs(float64(target.Y)-float64(target.X)*float64(r.Height)/float64(r.Width)) > 5 {
						t.Fatal("stretched", target, r)
					}
				}
			}
		}
	}
}

func TestFloatingWindow(t *testing.T) {
	d := newDesk("", sample())
	d.state.Set(live)
	d.full.Set(false)
	tt := ui.NewTester(d.view, 920, 518)
	defer tt.Close()
	tt.Frame()
	if _, ok := tt.Find("最小化"); ok {
		t.Fatal("permanent controls")
	}
	d.toolbar.Set(true)
	for _, w := range []int{920, 600, 348} {
		tt.Resize(float32(w), float32(w*9/16))
		snap(t, tt, "window-"+map[int]string{920: "wide", 600: "mid", 348: "small"}[w])
		for _, name := range []string{"全屏", "显示", "拖动窗口", "最小化", "最大化", "断开", "收起"} {
			r, ok := tt.Find(name)
			if !ok || r.X < 0 || r.X+r.W > float32(w) {
				t.Fatalf("%d: %s %v %v", w, name, r, ok)
			}
			if name == "拖动窗口" && !tt.DragRegionAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}) {
				t.Fatal("grip missing")
			}
		}
	}
	d.maximized.Set(true)
	tt.Frame()
	if _, ok := tt.Find("还原"); !ok {
		t.Fatal("no restore")
	}
}

func TestSmallSessionLayout(t *testing.T) {
	d := newDesk("", sample())
	d.state.Set(waiting)
	d.full.Set(false)
	d.notice.Set("正在准备高性能桌面  ·  3840 × 2160")
	tt := ui.NewTester(d.view, 364, 180)
	defer tt.Close()
	snap(t, tt, "review-waiting")
	for _, label := range []string{"连接进度", "取消连接"} {
		r, ok := tt.Find(label)
		if !ok || r.Y < 0 || r.Y+r.H > 180 {
			t.Fatal("waiting control clipped", label, r)
		}
	}
	d.state.Set(live)
	d.toolbar.Set(true)
	d.transferNote.Set("从 Mac 接收  ·  61%  ·  1803.2 MB")
	d.transferRate.Set("  ·  115.2 MB/s")
	d.transferProgress.Set(.61)
	tt.Frame()
	hint(d.sessionUI, "上一条提示")
	problem(d.sessionUI, "未收到可复制的内容，请保持选中并重试。")
	snap(t, tt, "review-small")
	top, a := tt.Find("断开")
	note, b := tt.Find("未收到可复制的内容，请保持选中并重试。")
	bottom, c := tt.Find("取消传输")
	if !a || !b || !c || top.Y+top.H >= note.Y || note.Y+note.H >= bottom.Y || bottom.Y+bottom.H > 180 || tt.HasText("上一条提示") {
		t.Fatal("overlapping controls", top, note, bottom, tt.Texts())
	}
}

func TestDropFilesOnly(t *testing.T) {
	d := newDesk("", sample())
	d.state.Set(live)
	tt := ui.NewTester(d.view, 720, 405)
	defer tt.Close()
	tt.Frame()
	center := ui.Point{X: 360, Y: 200}
	data, err := transfer.FileData(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if tt.DragData(center, transfer.TextData("file:///C:/sample"), transfer.Copy) || tt.DragData(center, data, transfer.Move) {
		t.Fatal("unsafe drop accepted")
	}
	if !tt.DragData(center, data, transfer.Copy) {
		t.Fatal("file list ignored")
	}
	tt.Frame()
	if !tt.HasText("松开即可复制到 Mac「下载」") {
		t.Fatal(tt.Texts())
	}
	if op := tt.DropData(center, data, transfer.Move|transfer.Copy); op != transfer.Copy || d.job != nil {
		t.Fatal("bad operation or transfer without session", op)
	}
	tt.Frame()
	if tt.HasText("松开即可复制到 Mac「下载」") {
		t.Fatal("drop target still active")
	}
}
