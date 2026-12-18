package win32

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"

	"golang.org/x/image/draw"
)

// Deliberately independent low-resolution shapes, including a loop of
// negative space between the raised thumb and the pointing finger.
func sampleShape(lines []string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 26, 28))
	for y, line := range lines {
		for x, ch := range line {
			switch ch {
			case '#':
				img.SetRGBA(x+4, y+3, color.RGBA{A: 255})
			case 'o':
				img.SetRGBA(x+4, y+3, color.RGBA{255, 255, 255, 255})
			}
		}
	}
	return img
}

func linkSample() *image.RGBA {
	return sampleShape([]string{
		"     ##",
		"    #oo#",
		"    #oo#",
		"    #oo#",
		"    #oo#",
		"    #oo###",
		"    #oo#oo###",
		"    #oo#oo#oo##",
		" ## #oo#oo#oo#o#",
		"#oo##oooooooooo#",
		"#ooo#oooooooooo#",
		" #ooooooooooooo#",
		"  #ooooo#o#o#oo#",
		"   #oooo#o#o#oo#",
		"    #ooo#o#o#o#",
		"     #oooooooo#",
		"      #oooooo#",
		"      #oooooo#",
		"      ########",
	})
}

func gripSample() *image.RGBA {
	return sampleShape([]string{
		"       ##",
		"    ###oo###",
		"    #o#oo#o###",
		"    #o#oo#o#o#",
		"  ###oooooooo#",
		" #ooooooooooo#",
		"  #oooooooooo#",
		"   #ooooooooo#",
		"    #ooooooo#",
		"     #######",
	})
}

func TestHandRaster(t *testing.T) {
	tip := image.Pt(10, 4)
	img := linkSample()
	classify := func(src *image.RGBA, p image.Point) string {
		box, mono := pointerBounds(src)
		return classifyPointer(src, p, box, mono)
	}
	if classify(img, tip) != "hand" || classify(img, image.Pt(16, 16)) != "" || classify(gripSample(), tip) != "" {
		t.Fatal("hand recognition")
	}
	for _, v := range []struct {
		scale     float32
		size, tip image.Point
	}{
		{1, image.Pt(26, 28), tip}, {1.25, image.Pt(33, 35), image.Pt(13, 5)},
		{1.5, image.Pt(39, 42), image.Pt(15, 6)}, {2, image.Pt(52, 56), image.Pt(20, 8)},
		{3, image.Pt(78, 84), image.Pt(30, 12)},
	} {
		dst, hot := RasterCursor(img, tip, v.scale)
		if hot != v.tip || dst.Rect.Size() != v.size || dst.RGBAAt(hot.X, hot.Y).A < 160 {
			t.Fatalf("misaligned %.2f: %v %v", v.scale, hot, dst.Rect)
		}
		if v.scale == 1 && dst != img {
			t.Fatal("resampled native size")
		}
	}
	for _, factor := range []float32{.85, 1.25, 1.5, 2} {
		size := image.Pt(int(26*factor), int(28*factor))
		variant := image.NewRGBA(image.Rectangle{Max: size})
		draw.CatmullRom.Scale(variant, variant.Rect, img, img.Rect, draw.Src, nil)
		if classify(variant, image.Pt(int(10*factor), int(4*factor))) != "hand" {
			t.Errorf("missed %v", size)
		}
	}
	img.SetRGBA(8, 7, color.RGBA{25, 28, 46, 255})
	if classify(img, tip) != "hand" {
		t.Fatal("missed tinted system outline")
	}
	img.SetRGBA(10, 7, color.RGBA{255, 80, 10, 255})
	if classify(img, tip) != "" {
		t.Fatal("replaced custom color cursor")
	}
}

func TestPointerDetail(t *testing.T) {
	img, hot := linkSample(), image.Pt(10, 4)
	sharp, _ := RasterCursor(img, hot, 2)
	soft := image.NewRGBA(sharp.Rect)
	draw.CatmullRom.Scale(soft, soft.Rect, img, img.Rect, draw.Src, nil)
	// Count ambiguous interior grays and partly transparent edge pixels.
	blur := func(img *image.RGBA) int {
		n := 0
		for i := 0; i < len(img.Pix); i += 4 {
			r, a := img.Pix[i], img.Pix[i+3]
			if r > a {
				t.Fatal("invalid alpha")
			}
			if a > 40 && a < 215 || r > 40 && r < 215 {
				n++
			}
		}
		return n
	}
	if a, b := blur(sharp), blur(soft); a >= b {
		t.Fatalf("hand: %d ambiguous pixels vs %d", a, b)
	} else {
		t.Logf("hand edge pixels: %d -> %d", b, a)
	}
	grab, _ := RasterCursor(gripSample(), hot, 2)
	blur(grab)
	if path := os.Getenv("TESSER_POINTER_PREVIEW"); path != "" {
		panel := image.NewRGBA(image.Rect(0, 0, 512, 288))
		for i, c := range []color.RGBA{{244, 246, 250, 255}, {37, 41, 49, 255}} {
			y := i * 144
			draw.Draw(panel, image.Rect(0, y, 512, y+144), image.NewUniform(c), image.Point{}, draw.Src)
			for j, item := range []*image.RGBA{soft, sharp} {
				x := j * 256
				pos := image.Pt(x+24, y+48)
				draw.Draw(panel, item.Rect.Add(pos), item, item.Rect.Min, draw.Over)
				draw.NearestNeighbor.Scale(panel, image.Rect(x+98, y+9, x+218, y+135), item, image.Rect(4, 4, 44, 46), draw.Over, nil)
			}
		}
		draw.Draw(panel, image.Rect(255, 0, 257, 288), image.NewUniform(color.RGBA{94, 103, 120, 255}), image.Point{}, draw.Src)
		out, e := os.Create(path)
		if e != nil {
			t.Fatal(e)
		}
		defer out.Close()
		if e := png.Encode(out, panel); e != nil {
			t.Fatal(e)
		}
	}
}
