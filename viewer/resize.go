package viewer

import "image"

var (
	MinDesktop = image.Pt(320, 200)
	MaxDesktop = image.Pt(16384, 16384)
)

// Match the monitor in physical pixels, with even axes for HEVC.
func DesktopSize(width, height, scale float32) image.Point {
	if scale <= 0 {
		scale = 1
	}
	axis := func(v float32, minPx, maxPx int) int {
		rounded := int(v*scale + 0.5)
		return max(minPx, min(maxPx, rounded&^1))
	}
	return image.Pt(axis(width, MinDesktop.X, MaxDesktop.X), axis(height, MinDesktop.Y, MaxDesktop.Y))
}
func Density(scale float32) int {
	if scale < 1.5 {
		return 1
	}
	return 2
}
