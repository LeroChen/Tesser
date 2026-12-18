package main

import (
	"fmt"
	"image"
	"math"
	"os"
	"runtime"
	"testing"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

// MyGo runs once on the main thread. Opt in using a separate test
// process. No viewer, hooks, real profiles or clipboard are installed.
func TestMain(m *testing.M) {
	if os.Getenv("TESSER_TEST_HIDDEN_WINDOW") != "1" {
		os.Exit(m.Run())
	}
	var check error
	mygo.App.WhenReady(func() {
		check = testWindowEdges()
		mygo.App.Quit()
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
	if check != nil {
		panic(check)
	}
}

func testWindowEdges() error {
	d := newDesk("", sample())
	group := newWindowSet(d)
	options := group.libraryOptions(connectArgs(d.cfg.Servers[0]))
	if !options.Hidden || !group.hidden {
		return fmt.Errorf("device launch must be hidden from creation")
	}
	w := mygo.NewWindow(options)
	d.win = w
	d.full.Set(false)
	homeBounds := w.Bounds()
	d.state.Set(live)
	user := windows.NewLazySystemDLL("user32.dll")
	send := user.NewProc("SendMessageW")
	outer := user.NewProc("GetWindowRect")
	client := user.NewProc("GetClientRect")
	for _, p := range []image.Point{{1920, 1080}, {2560, 1600}, {3440, 1440}, {1080, 1920}} {
		d.observeFrameSize(p)
		hwnd := w.NativeHandle()
		var wr, cr windows.Rect
		outer.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
		client.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
		fw, fh := wr.Right-wr.Left-cr.Right, wr.Bottom-wr.Top-cr.Bottom
		if w.IsVisible() || cr.Right <= 0 || cr.Bottom <= 0 {
			return fmt.Errorf("unexpected window state %v", cr)
		}
		ratio := float64(p.X) / float64(p.Y)
		fits := func(x, y int32) bool { return math.Abs(float64(x)-float64(y)*ratio) <= 2*max(1, ratio) }
		if !fits(cr.Right, cr.Bottom) {
			return fmt.Errorf("frame %v doesn't match client %v", p, cr)
		}
		for edge := uintptr(1); edge <= 8; edge++ {
			for delta := int32(-133); delta < 180; delta += 3 {
				proposed := wr
				proposed.Right += delta
				proposed.Bottom -= delta / 2
				ok, _, _ := send.Call(hwnd, 0x0214, edge, uintptr(unsafe.Pointer(&proposed))) // WM_SIZING
				runtime.KeepAlive(&proposed)
				x, y := proposed.Right-proposed.Left-fw, proposed.Bottom-proposed.Top-fh
				if ok != 1 || !fits(x, y) {
					return fmt.Errorf("edge %d: %v -> %dx%d", edge, p, x, y)
				}
			}
		}
		fmt.Printf("frame %v -> client %d x %d, 8 edges OK\n", p, cr.Right, cr.Bottom)
	}
	d.state.Set(home)
	w.SetAspectRatio(0)
	w.SetMinimumSize(740, 612)
	w.SetBounds(homeBounds)
	d.framePixels = image.Point{}
	if after := w.Bounds(); after != homeBounds {
		return fmt.Errorf("restore: %v -> %v", homeBounds, after)
	}
	fmt.Println("hidden window restored", homeBounds)
	return testSessionWindows(d)
}

func testSessionWindows(d *desk) error {
	g := d.windows
	g.bindLibrary()
	d.store = testVault{}
	d.full.Set(false)
	a, b := d.cfg.Servers[0], d.cfg.Servers[1]
	login, _, fresh := g.prepareShortcut(a)
	if !fresh || login.state.Peek() != signIn {
		return fmt.Errorf("no isolated shortcut login")
	}
	login.openRemoteWindow(true)
	login.state.Set(waiting)
	login.requirePassword = true
	login.failed(connectionFailure(errSavedPassword))
	if login.win.IsDestroyed() || login.state.Peek() != signIn || !login.requirePassword || d.win.IsVisible() || !g.hidden || d.page.Peek() != "library" {
		return fmt.Errorf("shortcut failure revealed library")
	}
	fmt.Println("shortcut cold start and credential failure kept library hidden")
	g.hidden = false
	login.disconnect()
	first, _ := g.reserve(connectionRequest{host: a, user: "test"})
	first.openRemoteWindow(true)
	second, _ := g.reserve(connectionRequest{host: b, user: "test"})
	second.openRemoteWindow(true)
	if first.win.IsVisible() || second.win.IsVisible() || first.hwnd == second.hwnd || first.hwnd == 0 || second.hwnd == 0 || len(mygo.Windows()) != 3 {
		return fmt.Errorf("not three independent windows")
	}
	if found, fresh := g.reserve(connectionRequest{host: a}); fresh || found != first {
		return fmt.Errorf("duplicate shortcut")
	}
	first.state.Set(live)
	second.state.Set(live)
	first.observeFrameSize(image.Pt(1920, 1080))
	second.observeFrameSize(image.Pt(1600, 1200))
	if first.framePixels == second.framePixels || d.state.Peek() != home {
		return fmt.Errorf("shared geometry")
	}
	before := second.win.ContentBounds()
	first.disconnect()
	if len(g.sessions) != 1 || !first.win.IsDestroyed() || second.win.IsDestroyed() || second.win.ContentBounds() != before || d.win.IsDestroyed() {
		return fmt.Errorf("first close affected sibling")
	}
	second.win.Close()
	if len(g.sessions) != 0 || len(mygo.Windows()) != 1 || d.win.IsDestroyed() {
		return fmt.Errorf("library did not survive")
	}
	fmt.Println("two independent hidden session windows, duplicate routing, resize and close OK")
	last, _ := g.reserve(connectionRequest{host: b, user: "test"})
	last.openRemoteWindow(true)
	d.win.Close()
	if !g.hidden || d.win.IsDestroyed() || last.win.IsDestroyed() || len(mygo.Windows()) != 2 {
		return fmt.Errorf("closing library prematurely closed remote")
	}
	last.disconnect()
	if !d.win.IsDestroyed() || len(g.sessions) != 0 || len(mygo.Windows()) != 0 {
		return fmt.Errorf("hidden library outlived last session")
	}
	fmt.Println("hidden library preserved until last remote closes")
	return nil
}
