// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"compress/zlib"
	"image"
	"io"
	"math"
	"os"
	"testing"
	"unsafe"
)

func TestNativeHand(t *testing.T) {
	img := linkSample()
	verifyCursor(t, img, image.Pt(10, 4), 1.25, image.Pt(33, 35), image.Pt(13, 5))
	verifyCursor(t, img, image.Pt(10, 4), 1.5, image.Pt(39, 42), image.Pt(15, 6))
	verifyCursor(t, img, image.Pt(10, 4), 2, image.Pt(52, 56), image.Pt(20, 8))
	verifyCursor(t, img, image.Pt(10, 4), 3, image.Pt(78, 84), image.Pt(30, 12))
}

func TestNativeResizeCursors(t *testing.T) {
	for i := range 4 {
		src := resizeSample(math.Pi*float64(i)/4, false)
		verifyCursor(t, src, image.Pt(13, 14), 1.5, image.Pt(42, 42), image.Pt(20, 21))
		verifyCursor(t, src, image.Pt(13, 14), 2, image.Pt(56, 56), image.Pt(26, 28))
	}
}

func TestNativeSplitDivider(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		src, hot := dividerSample(24, vertical, .25)
		verifyCursor(t, src, hot, 1.5, image.Pt(72, 72), image.Pt(35, 33))
		verifyCursor(t, src, hot, 2, image.Pt(96, 96), image.Pt(46, 44))
	}
}

func TestNativeDirectionalCursors(t *testing.T) {
	for _, side := range []int{-1, 1} {
		for _, vertical := range []bool{false, true} {
			src, hot := oneWaySample(vertical, side)
			verifyCursor(t, src, hot, 1.5, image.Pt(72, 72), image.Pt(35, 33))
		}
		for _, slope := range []int{-1, 1} {
			verifyCursor(t, cornerSample(slope, side), image.Pt(16, 16), 1.5, image.Pt(48, 48), image.Pt(24, 24))
		}
	}
}

func TestNativeCursorShape(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 28, 32))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+3] = 180, 255
	}
	verifyCursor(t, img, image.Pt(4, 6), 1.5, image.Pt(42, 48), image.Pt(6, 9))
}

func TestMacPointerSamples(t *testing.T) {
	for _, tc := range []struct {
		file      string
		size, hot image.Point
	}{
		{"ard_cursor_arrow_28x40.zlib", image.Pt(28, 40), image.Pt(5, 5)},
		{"ard_cursor_ibeam_23x22.zlib", image.Pt(23, 22), image.Pt(12, 11)},
	} {
		t.Run(tc.file, func(t *testing.T) {
			f, err := os.Open("../../rfb/testdata/" + tc.file)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			z, err := zlib.NewReader(f)
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()
			n := tc.size.X * tc.size.Y
			raw := make([]byte, 5*n)
			if _, err := io.ReadFull(z, raw); err != nil {
				t.Fatal(err)
			}
			img := image.NewRGBA(image.Rectangle{Max: tc.size})
			for i := 0; i < n; i++ {
				p := img.Pix[i*4:]
				p[0], p[1], p[2], p[3] = raw[i*4+2], raw[i*4+1], raw[i*4], raw[4*n+i]
			}
			box, mono := pointerBounds(img)
			want := "arrow"
			if tc.size.X == 23 {
				want = "text"
			}
			if got := classifyPointer(img, tc.hot, box, mono); got != want {
				t.Errorf("shape %q, want %q", got, want)
			}
			for _, density := range []int{1, 2} {
				verifyCursor(t, img, tc.hot, float32(density), tc.size.Mul(density), tc.hot.Mul(density))
			}
		})
	}
}

func verifyCursor(t *testing.T, img *image.RGBA, hot image.Point, scale float32, size, tip image.Point) {
	t.Helper()
	h := makeCursor(img, hot, scale)
	if h == 0 {
		t.Fatal("creating HCURSOR")
	}
	defer freeIcon.Call(h)
	var info struct {
		icon, x, y  uint32
		mask, color uintptr
	}
	ok, _, err := user32.NewProc("GetIconInfo").Call(h, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		t.Fatal(err)
	}
	defer deleteBitmap.Call(info.mask)
	defer deleteBitmap.Call(info.color)
	if info.icon != 0 || info.x != uint32(tip.X) || info.y != uint32(tip.Y) || info.color == 0 {
		t.Fatalf("unexpected cursor %+v", info)
	}
	var bitmap struct {
		kind, width, height, stride int32
		planes, depth               uint16
		pixels                      uintptr
	}
	ok, _, err = cursorGDI.NewProc("GetObjectW").Call(info.color, unsafe.Sizeof(bitmap), uintptr(unsafe.Pointer(&bitmap)))
	if ok == 0 || image.Pt(int(bitmap.width), int(bitmap.height)) != size {
		t.Fatalf("cursor bitmap %d x %d, want %v, err %v", bitmap.width, bitmap.height, size, err)
	}
}
