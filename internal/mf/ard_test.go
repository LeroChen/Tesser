package mf

import (
	"errors"
	"math"
	"os"
	"testing"
)

// The fixture is a lossless 8x8 synthetic color grid. Each cell has
// distinct luma and chroma so stride errors and swapped planes are visible.
// Derive RGB from BT.709 full-range YCbCr independently of the decoder.
func gridRGB(col, row int) [3]uint8 {
	y := float64(62 + 15*col + 4*row)
	cb, cr := float64(-42+12*row), float64(-28+8*col)
	channel := func(v float64) byte { return byte(max(0, min(255, math.Round(v)))) }
	return [3]byte{channel(y + 1.5748*cr), channel(y - .187324*cb - .468124*cr), channel(y + 1.8556*cb)}
}

// The HEVC MFT can report AYUV stride in pixels. Treating it as a byte
// count once repeated the image four times across the remote desktop.
func TestDecodeGrid444(t *testing.T) {
	data, err := os.ReadFile("testdata/grid444.h265")
	if err != nil {
		t.Fatal(err)
	}
	d, err := NewDecoder(HEVC, Software)
	if errors.Is(err, ErrNoDecoder) {
		t.Skip("no HEVC decoder here")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	frames, err := d.Decode(data, 0)
	if err == nil && len(frames) == 0 {
		frames, err = d.Flush()
	}
	info := d.Info()
	if err != nil || len(frames) == 0 {
		t.Skipf("%q does not decode 4:4:4 here (output %s, offered %v): %d frames, %v", info.Name, info.Output, info.Outputs, len(frames), err)
	}
	f := frames[0]
	if f.Rect.Dx() != 1920 || f.Rect.Dy() != 1080 {
		t.Fatalf("frame %v, want 1920x1080", f.Rect)
	}
	for j := range 8 {
		for i := range 8 {
			want := gridRGB(i, j)
			x, y := 120+240*i, 67+135*j
			p := f.RGBAAt(x, y)
			got := [3]uint8{p.R, p.G, p.B}
			for c := range got {
				if int(got[c])-int(want[c]) > 3 || int(want[c])-int(got[c]) > 3 {
					t.Errorf("output %s: pixel %d,%d is %v, want %v", info.Output, x, y, got, want)
					break
				}
			}
		}
	}
}
