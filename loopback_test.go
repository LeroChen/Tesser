// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"math"
	"net"
	"testing"
	"time"

	"github.com/LeroChen/Tesser/internal/ardtest"
	"github.com/LeroChen/Tesser/internal/mf"
	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/viewer"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// This loopback-only fixture tests presentation and input after authentication.
// The interactive app separately restricts authentication to ARD DH.
func TestLoopbackCanvas(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	clicks := make(chan []byte, 16)
	go func() {
		if c, e := l.Accept(); e == nil {
			ardtest.Serve(c, clicks)
		}
	}()
	cfg := sample()
	d := newDesk("", cfg)
	tt := ui.NewTester(d.view, 960, 540)
	defer tt.Close()
	d.state.Set(waiting)
	tt.Frame()
	posted := make(chan func(), 64)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := viewer.Connect(ctx, l.Addr().String(), rfb.Options{Password: ardtest.Login, HighPerformance: &rfb.HighPerformance{AudioOff: true}}, mf.Auto, func(fn func()) { posted <- fn })
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	d.session = conn
	go conn.Run()
	// A plain RFB framebuffer must not open the desktop. Supply a decoded
	// video picture through the real UI handoff to exercise pointer input.
	injected := false
	for !conn.Encrypted() {
		select {
		case <-ctx.Done():
			t.Fatal("missing encryption upgrade")
		case <-time.After(time.Millisecond):
		}
	}
	for d.state.Peek() != live {
		select {
		case fn := <-posted:
			fn()
			d.presentFrame()
			tt.Frame()
			if !injected {
				if conn.Screen != nil {
					t.Fatal("unexpected RFB pixels")
				}
				if d.state.Peek() != waiting {
					t.Fatal("standard framebuffer became visible")
				}
				conn.ShowMedia(image.NewRGBA(image.Rect(0, 0, 640, 360)), "HEVC 4:4:4 640×360", mf.Info{})
				injected = true
			}
		case <-ctx.Done():
			t.Fatal("missing first frame")
		}
	}
	if tt.Image().RGBAAt(300, 270).A == 0 {
		t.Fatal("empty canvas")
	}
	// Deliver a cursor before the first mouse move, as on a fullscreen connect.
	setCursor := func(img *image.RGBA) {
		t.Helper()
		prev := conn.CursorPixels
		conn.Cursor(img, image.Pt(2, 2))
		for conn.CursorPixels == prev {
			select {
			case fn := <-posted:
				fn()
				d.presentFrame()
				tt.Frame()
			case <-ctx.Done():
				t.Fatal("missing cursor update")
			}
		}
	}
	cursor := image.NewRGBA(image.Rect(0, 0, 20, 20))
	pink := color.RGBA{255, 0, 150, 255}
	draw.Draw(cursor, cursor.Bounds(), image.NewUniform(pink), image.Point{}, draw.Src)
	setCursor(cursor)
	if d.hasCursor.Peek() {
		t.Error("native cursor hidden before any canvas position")
	}
	for _, pos := range []ui.Point{{X: 300, Y: 180}, {X: 600, Y: 360}} {
		tt.MoveTo(pos)
		tt.Frame()
		if d.x != pos.X || d.y != pos.Y {
			t.Fatalf("move without a button at %v left cursor at %v,%v", pos, d.x, d.y)
		}
		if tt.Cursor() != s.CursorNone || tt.Image().RGBAAt(int(pos.X)+2, int(pos.Y)+2) != pink {
			t.Fatal("expected one visible remote cursor at the current position")
		}
		select {
		case b := <-clicks:
			if b[0] != 0 || binary.BigEndian.Uint16(b[1:]) != uint16(pos.X*2/3) || binary.BigEndian.Uint16(b[3:]) != uint16(pos.Y*2/3) {
				t.Fatalf("unexpected idle pointer event %v", b)
			}
		case <-ctx.Done():
			t.Fatal("idle motion did not reach the server")
		}
	}
	setCursor(image.NewRGBA(image.Rect(0, 0, 16, 16)))
	if tt.Cursor() != s.CursorDefault {
		t.Fatal("transparent cursor should restore the native arrow")
	}
	setCursor(cursor)
	tt.MoveTo(ui.Point{X: 480, Y: 3})
	tt.Frame()
	if d.hasCursor.Peek() || tt.Cursor() == s.CursorNone {
		t.Fatal("cursor hidden over toolbar")
	}
	tt.MoveTo(ui.Point{X: 400, Y: 240})
	tt.Frame()
	if tt.Cursor() != s.CursorNone || tt.Image().RGBAAt(402, 242) != pink {
		t.Fatal("remote cursor did not resume after leaving the toolbar")
	}
	d.toolbar.Set(false)
	tt.Frame()
	// Test the same surface-to-video ratio as a 4K desktop on a
	// 2560x1440 DIP display at Windows 150%.
	viewport := ui.Rect{W: 640 / float32(1.5), H: 240}
	drain := func() {
		t.Helper()
		done := false
		posted <- func() { done = true }
		for !done {
			fn := <-posted
			fn()
			d.presentFrame()
		}
	}
	conn.ARDCursor(cursor, image.Pt(5, 5))
	conn.ARDDisplayScale(640, 360, 2)
	drain()
	if k := d.pointerScale(d.session.Viewport(viewport).Scale) * 1.5; math.Abs(float64(k)-2) > 1e-5 {
		t.Fatalf("Retina scale %g", k)
	}
	conn.ARDDisplayScale(640, 360, 1)
	drain()
	if k := d.pointerScale(d.session.Viewport(viewport).Scale) * 1.5; math.Abs(float64(k)-1) > 1e-5 {
		t.Fatalf("1x scale %g", k)
	}
	conn.ARDDisplayScale(640, 360, 2)
	drain()
	tt.ClickAt(ui.Point{X: 480, Y: 270})
	for _, mask := range []byte{1, 0} {
		for {
			select {
			case b := <-clicks:
				if b[0] != mask {
					continue
				}
				x, y := binary.BigEndian.Uint16(b[1:]), binary.BigEndian.Uint16(b[3:])
				if x != 320 || y != 180 {
					t.Fatalf("sent (%d,%d)", x, y)
				}
			case <-ctx.Done():
				t.Fatalf("missing button transition %d", mask)
			}
			break
		}
	}
	// A press in the letterbox must not click the nearest remote pixel.
	// A drag begun in the content still needs its matching release.
	// A stationary pointer can end up outside the video after resizing.
	if !d.position(300, 32) || !d.positioned {
		t.Fatal("expected cursor inside initial video")
	}
	tt.Resize(960, 720)
	tt.Frame()
	d.presentFrame()
	if d.positioned || d.hasCursor.Peek() {
		t.Fatal("stale cursor after viewport changed under it")
	}
	tt.MoveTo(ui.Point{X: 300, Y: 32})
	tt.Frame()
	if d.positioned || d.hasCursor.Peek() || tt.Cursor() == s.CursorNone {
		t.Fatal("remote cursor in letterbox")
	}
	d.pointer(ui.PointerEvent{Kind: ui.PointerPress, X: 300, Y: 32})
	if d.buttons != 0 || d.scroll(ui.ScrollEvent{X: 300, Y: 32, DY: 45}) {
		t.Fatal("letterbox accepted input")
	}
	d.pointer(ui.PointerEvent{Kind: ui.PointerRelease, X: 300, Y: 32})
	d.pointer(ui.PointerEvent{Kind: ui.PointerPress, X: 300, Y: 270})
	d.pointer(ui.PointerEvent{Kind: ui.PointerRelease, X: 300, Y: 32})
	for _, want := range []struct {
		button byte
		y      uint16
	}{{1, 120}, {0, 0}} {
		select {
		case b := <-clicks:
			if b[0] != want.button || binary.BigEndian.Uint16(b[1:]) != 200 || binary.BigEndian.Uint16(b[3:]) != want.y {
				t.Fatalf("letterbox or drag event %v, want %v", b, want)
			}
		case <-ctx.Done():
			t.Fatal("missing drag event")
		}
	}
	tt.Resize(960, 540)
	tt.Frame()
	// No incoming video while the Mac resizes. The fitted bitmap must
	// remain visible throughout a drag and switch on the new frame.
	d.clearPosition()
	show := func(w, h int, c color.RGBA) {
		t.Helper()
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
		conn.ShowMedia(img, "HEVC", mf.Info{})
		drain()
		tt.Frame()
	}
	oldColor, newColor := color.RGBA{0, 180, 70, 255}, color.RGBA{20, 70, 190, 255}
	show(640, 360, oldColor)
	for i := 0; i < 16; i++ {
		w, h := 960+i*12, 540+i*10
		tt.Resize(float32(w), float32(h))
		tt.Frame()
		if got := tt.Image().RGBAAt(w/2, h/2); got != oldColor {
			t.Fatalf("frame lost at %dx%d: %v", w, h, got)
		}
	}
	show(1140, 690, newColor)
	if got := tt.Image().RGBAAt(570, 345); got != newColor {
		t.Fatalf("new resolution not shown: %v", got)
	}
}
