package main

import (
	"image"
	"math"

	"github.com/LeroChen/Tesser/internal/win32"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/egoist/mygo"
)

// Size the client, excluding the DWM frame. Retain width and center
// whenever possible. Work areas can have negative origins.
func fittedWindow(cur, work mygo.Rectangle, p image.Point) mygo.Rectangle {
	if min(p.X, p.Y, work.Width, work.Height, cur.Width, cur.Height) <= 0 {
		return cur
	}
	ratio := float64(p.X) / float64(p.Y)
	width := min(cur.Width, work.Width)
	height := max(1, int(math.Round(float64(width)/ratio)))
	if height > work.Height {
		height = work.Height
		width = max(1, int(math.Round(float64(height)*ratio)))
	}
	return mygo.Rectangle{
		X:     max(work.X, min(cur.X+(cur.Width-width)/2, work.X+work.Width-width)),
		Y:     max(work.Y, min(cur.Y+(cur.Height-height)/2, work.Y+work.Height-height)),
		Width: width, Height: height,
	}
}

func (d *desk) observeFrameSize(p image.Point) {
	if p == d.framePixels || min(p.X, p.Y) <= 0 {
		return
	}
	d.confirmDisplay(p)
	d.framePixels = p
	w := d.win
	if w == nil {
		return
	}
	w.SetMinimumSize(364, 180)
	w.SetAspectRatio(float64(p.X) / float64(p.Y))
	d.alignWindow()
}

func (d *desk) alignWindow() {
	w, p := d.win, d.framePixels
	if w == nil || p.X == 0 || d.state.Peek() != live || w.IsFullScreen() || w.IsMaximized() || w.IsMinimized() || win32.InMoveSize() {
		return
	}
	cur := w.ContentBounds()
	box := viewer.Fit(float32(cur.Width), float32(cur.Height), p.X, p.Y)
	if box.X == 0 && box.Y == 0 {
		return
	}
	work := mygo.Screen.DisplayMatching(w.Bounds()).WorkArea
	target := fittedWindow(cur, work, p)
	if target != cur {
		w.SetContentBounds(target)
	}
}

func (d *desk) restoreRemoteWindow() {
	if d.state.Peek() != live {
		return
	}
	// A dynamic display should return to the restored window's shape,
	// not the shape of the last maximized frame.
	if !d.dynamic {
		d.alignWindow()
	}
	d.fastResize()
}
