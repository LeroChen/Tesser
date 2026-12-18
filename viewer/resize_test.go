package viewer

import (
	"image"
	"testing"
)

func TestDesktopSize(t *testing.T) {
	for _, c := range []struct {
		w, h, scale float32
		want        image.Point
		density     int
	}{
		{1280, 720, 1, image.Pt(1280, 720), 1},
		{1536, 864, 1.25, image.Pt(1920, 1080), 1},
		{1001, 667, 1.25, image.Pt(1250, 834), 1}, // 1251.25 x 833.75: rounded, then even
		{1280, 720, 1.5, image.Pt(1920, 1080), 2},
		{1001, 667, 1.5, image.Pt(1502, 1000), 2}, // 1501.5 x 1000.5
		{1440, 900, 1.5, image.Pt(2160, 1350), 2}, // a Mac: 1080x675 points at 2x
		{1280, 720, 2, image.Pt(2560, 1440), 2},
		{683.5, 384.5, 2, image.Pt(1366, 768), 2}, // 1367 x 769
		{1367, 769, 1, image.Pt(1366, 768), 1},
		{420, 480, 1.75, image.Pt(734, 840), 2}, // 735 x 840
		{100, 50, 1, MinDesktop, 1},
		{20000, 30000, 1, MaxDesktop, 1},
		{1280, 720, 0, image.Pt(1280, 720), 1}, // no scale yet
	} {
		if got := DesktopSize(c.w, c.h, c.scale); got != c.want {
			t.Errorf("DesktopSize(%v, %v, %v) = %v, want %v", c.w, c.h, c.scale, got, c.want)
		}
		if got := Density(c.scale); got != c.density {
			t.Errorf("Density(%v) = %d, want %d", c.scale, got, c.density)
		}
	}
}
