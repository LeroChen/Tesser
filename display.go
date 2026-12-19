package main

import (
	"fmt"
	"image"
	"time"

	"github.com/LeroChen/Tesser/internal/win32"
	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type displayState struct {
	framePixels             image.Point
	full, showStats         *ui.Signal[bool]
	resolution, mode        *ui.Signal[string]
	dynamic                 bool
	requested               image.Point
	density                 int
	confirmedDensity        int
	confirmedMode           string
	resizeTimer, statsTimer *time.Timer
	resizeID                uint64
	resizeFastUntil         time.Time
	lastFrame, drawnFrame   uint64
	draws, fps              int
	sampleAt                time.Time
}

const (
	originalMode = "原始分辨率"
	windowMode   = "跟随窗口"
)

type displayOption struct {
	key, title string
	pixels     image.Point
}

var displayChoices = []displayOption{
	{"original", originalMode, image.Point{}},
	{"window", windowMode, image.Point{}},
	{"3840x2160", "3840 × 2160", image.Pt(3840, 2160)},
	{"2560x1440", "2560 × 1440", image.Pt(2560, 1440)},
	{"1920x1080", "1920 × 1080", image.Pt(1920, 1080)},
}

func displayChoice(name string) displayOption {
	for _, opt := range displayChoices {
		if name == opt.title || name == opt.key {
			return opt
		}
	}
	return displayChoices[0]
}

func displayTitles() []string {
	var titles []string
	for _, opt := range displayChoices {
		titles = append(titles, opt.title)
	}
	return titles
}

func (d *desk) prepareDisplay() {
	d.confirmedMode, d.confirmedDensity = "", 0
	choice := displayChoice(d.resolution.Peek())
	d.dynamic = choice.title == windowMode
	d.requested, d.density = d.screen()
	if !d.dynamic {
		d.requested = choice.pixels
	}
}

// The media frame is authoritative. Never infer a successful resize from
// the request alone: macOS may reject it while the old frame is visible.
func (d *desk) confirmDisplay(p image.Point) {
	if p == d.requested {
		d.confirmedDensity = d.density
		d.confirmedMode = d.resolution.Peek()
	} else {
		d.confirmedMode = ""
	}
}

func (d *desk) fixedFrameMode() string {
	p := d.framePixels
	if p == (image.Point{}) {
		return originalMode
	}
	if d.confirmedMode != "" && d.confirmedMode != windowMode {
		return d.confirmedMode
	}
	if d.session != nil && p == rfb.OriginalDisplaySize(d.session.OriginalSize) {
		return originalMode
	}
	for _, opt := range displayChoices {
		if opt.pixels == p {
			return opt.title
		}
	}
	return fmt.Sprintf("当前画面   %d × %d", p.X, p.Y)
}

func (d *desk) resizeRefused() {
	d.cancelResize()
	d.dynamic = false
	d.requested = image.Point{} // even a density-only change can be retried
	if d.confirmedDensity != 0 {
		d.density = d.confirmedDensity
	}
	d.resolution.Set(d.fixedFrameMode())
	d.alignWindow()
	problem(d.sessionUI, "Mac 未接受分辨率更改，已保留当前画面。可在「显示」中重试。")
}

func (d *desk) cancelResize() {
	d.resizeID++
	if d.resizeTimer != nil {
		d.resizeTimer.Stop()
		d.resizeTimer = nil
	}
}

// A fixed selection cancels both a pending timer and callbacks already
// posted to the UI. No later window event is allowed to change its size.
func (d *desk) selectDisplay(opt displayOption) {
	d.cancelResize()
	d.resolution.Set(opt.title)
	d.dynamic = opt.title == windowMode
	d.save()
	if d.session == nil || d.state.Peek() != live {
		return
	}
	if d.dynamic {
		d.fastResize()
		return
	}
	p := opt.pixels
	if opt.title == originalMode {
		p = rfb.OriginalDisplaySize(d.session.OriginalSize)
	}
	if d.changeDisplay(p, d.density) {
		d.session.SetDesktopSize(p.X, p.Y, d.density)
	} else if p == d.framePixels {
		d.confirmDisplay(p)
	}
}

func (d *desk) displayMenu(m *ui.Menu) {
	if d.windows != nil && d.win != nil && d.win.ContentBounds().Width < 620 {
		m.Item("打开设备库").OnClick(d.showDevices)
		m.Separator()
	}
	selected := d.resolution.Peek()
	if displayChoice(selected).title != selected {
		m.Item(selected).Radio(true).Disabled(true)
	}
	for _, opt := range displayChoices {
		title := opt.title
		if opt.title == originalMode && d.session != nil {
			p := rfb.OriginalDisplaySize(d.session.OriginalSize)
			title = fmt.Sprintf("%s   %d × %d", title, p.X, p.Y)
		}
		m.Item(title).Radio(opt.title == selected).OnClick(func() { d.selectDisplay(opt) })
	}
	m.Separator()
	m.Item("显示性能信息").Checked(d.showStats.Peek()).OnClick(func() {
		d.showStats.Set(!d.showStats.Peek())
		d.save()
		d.resetStats()
		d.updateStats()
	})
}

func (d *desk) resetStats() {
	if d.statsTimer != nil {
		d.statsTimer.Stop()
		d.statsTimer = nil
	}
	d.mode.Set("")
	d.draws, d.fps = 0, 0
	d.sampleAt = time.Time{}
}

// Sample actually drawn frames, including zero on a still desktop.
// Update the label once per second independently of the toolbar.
func (d *desk) updateStats() {
	if !d.showStats.Peek() || d.session == nil || d.state.Peek() != live {
		return
	}
	now := time.Now()
	label := "高性能  ·  " + d.session.Media
	if !d.sampleAt.IsZero() {
		d.fps = int(float64(d.draws)/now.Sub(d.sampleAt).Seconds() + 0.5)
		label += fmt.Sprintf("  ·  %d FPS", d.fps)
	}
	d.draws, d.sampleAt = 0, now
	d.mode.Set(label + "  ·  " + d.session.AudioStatus())
	if d.win == nil {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(time.Second, func() {
		d.win.Update(func() {
			if d.statsTimer == timer {
				d.updateStats()
			}
		})
	})
	d.statsTimer = timer
}

func (d *desk) toggleFull() {
	d.clearPosition()
	next := !d.full.Peek()
	d.full.Set(next)
	if d.win != nil {
		d.win.SetFullScreen(next)
	}
	d.save()
	d.fastResize()
}

func (d *desk) screen() (image.Point, int) {
	window := d.win
	monitor := mygo.Screen.DisplayMatching(window.Bounds())
	fullscreen := window.IsFullScreen() || d.state.Peek() == waiting && d.full.Peek()
	area := image.Pt(monitor.Bounds.Width, monitor.Bounds.Height)
	if !fullscreen {
		area.X, area.Y = window.ContentSize()
	}
	if min(area.X, area.Y) <= 0 {
		return image.Point{}, 0
	}
	scale := float32(monitor.ScaleFactor)
	return displayPixels(area.X, area.Y, scale), viewer.Density(scale)
}

func displayPixels(w, h int, scale float32) image.Point {
	if min(w, h) <= 0 {
		return image.Point{}
	}
	if scale <= 0 {
		scale = 1
	}
	// Clamp the scale before rounding either axis. Narrow and ultra-wide
	// clients must keep their shape even at the virtual display limits.
	scale = max(scale, float32(viewer.MinDesktop.X)/float32(w), float32(viewer.MinDesktop.Y)/float32(h))
	scale = min(scale, 3840/float32(w), 2160/float32(h))
	return viewer.DesktopSize(float32(w), float32(h), scale)
}

func (d *desk) fastResize() {
	d.resizeFastUntil = time.Now().Add(200 * time.Millisecond)
	d.scheduleResize()
}

func (d *desk) scheduleResize() {
	if d.state.Peek() != live || d.win == nil {
		return
	}
	delay := 24 * time.Millisecond
	if time.Now().Before(d.resizeFastUntil) {
		delay = 16 * time.Millisecond
	}
	d.queueResize(delay)
}

// Keep scaling the current frame throughout the native move/size loop,
// even if the user pauses with the border held. Only commit after release.
func (d *desk) queueResize(delay time.Duration) {
	if d.resizeTimer != nil {
		d.resizeTimer.Stop()
	}
	d.resizeID++
	id := d.resizeID
	d.resizeTimer = time.AfterFunc(delay, func() {
		d.win.Update(func() {
			if id != d.resizeID || d.session == nil || d.win.IsMinimized() {
				return
			}
			d.resizeTimer = nil
			if win32.InMoveSize() {
				d.queueResize(16 * time.Millisecond)
				return
			}
			if !d.dynamic {
				d.alignWindow()
				return
			}
			pt, den := d.screen()
			if !d.changeDisplay(pt, den) {
				return
			}
			d.session.SetDesktopSize(pt.X, pt.Y, den)
		})
	})
}

func (d *desk) changeDisplay(pt image.Point, den int) bool {
	if den == 0 || pt.X <= 0 || pt.Y <= 0 || pt == d.requested && den == d.density {
		return false
	}
	if d.confirmedDensity == 0 && d.framePixels != (image.Point{}) {
		d.confirmedDensity = d.density
	}
	d.requested, d.density = pt, den
	return true
}
