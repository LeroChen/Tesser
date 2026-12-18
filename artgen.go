//go:build ignore

// Render the Tesser folded ribbon mark from a 100 x 100 vector drawing.
package main

import (
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
)

type stop struct {
	t   float64
	rgb uint32
}

func shade(stops []stop, t float64) color.RGBA {
	a, b := stops[0], stops[1]
	for i := 2; i < len(stops) && t > b.t; i++ {
		a, b = b, stops[i]
	}
	f := min(1, max(0, (t-a.t)/(b.t-a.t)))
	ch := func(k uint) uint8 { return uint8(math.Round(float64(a.rgb>>k&255)*(1-f) + float64(b.rgb>>k&255)*f)) }
	return color.RGBA{ch(16), ch(8), ch(0), 255}
}
func mark(n int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	layer := func(path [][]float32, gradient func(x, y float64) color.RGBA) {
		z := vector.NewRasterizer(n, n)
		scale := float32(n) / 100
		for i, p := range path {
			if i == 0 {
				z.MoveTo(p[0]*scale, p[1]*scale)
			} else if len(p) == 2 {
				z.LineTo(p[0]*scale, p[1]*scale)
			} else {
				z.CubeTo(p[0]*scale, p[1]*scale, p[2]*scale, p[3]*scale, p[4]*scale, p[5]*scale)
			}
		}
		z.ClosePath()
		paint := image.NewRGBA(out.Bounds())
		for j := 0; j < n; j++ {
			for i := 0; i < n; i++ {
				paint.SetRGBA(i, j, gradient((float64(i)+.5)*100/float64(n), (float64(j)+.5)*100/float64(n)))
			}
		}
		z.Draw(out, out.Bounds(), paint, image.Point{})
	}
	// The folded tail is deliberately broad enough for a 16 px taskbar icon.
	layer([][]float32{{43, 27}, {74, 27}, {60, 79}, {57, 90, 51, 94, 40, 94}, {28, 94}, {24, 94, 22, 91, 23, 87}, {37, 37}}, func(x, y float64) color.RGBA {
		return shade([]stop{{32, 0x111179}, {44, 0x1729bb}, {61, 0x3848ff}, {78, 0x6546fa}, {94, 0x9f64ff}}, y-.30*(x-47))
	})
	layer([][]float32{{23, 87}, {25, 79, 36, 69, 49, 64}, {62, 59, 64, 56, 67, 53}, {60, 79}, {57, 90, 51, 94, 40, 94}, {28, 94}, {24, 94, 22, 91, 23, 87}}, func(x, y float64) color.RGBA {
		return shade([]stop{{38, 0x167bfe}, {66, 0x2945fc}, {80, 0x512bf3}, {95, 0x8537ed}}, y+.4*(x-44))
	})
	// The top turns back on itself, casting a small shadow on the stem.
	layer([][]float32{{7, 37}, {3, 37, 1, 34, 2, 30}, {5, 19}, {7, 11, 13, 6, 23, 6}, {92, 6}, {97, 6, 99, 9, 98, 13}, {95, 24}, {93, 32, 87, 37, 78, 37}, {63, 37}, {51, 37, 42, 40, 34, 49}, {37.3, 37}}, func(x, y float64) color.RGBA {
		return shade([]stop{{0, 0x253af8}, {30, 0x085ef7}, {61, 0x068bff}, {85, 0x09cdea}, {103, 0x4cebd9}}, x-.62*(y-20))
	})
	layer([][]float32{{7, 37}, {3, 37, 1, 34, 2, 30}, {5, 19}, {7, 11, 13, 6, 23, 6}, {64, 6}, {56, 19, 43, 26, 27, 30}, {18, 32, 12, 34, 7, 37}}, func(x, y float64) color.RGBA {
		return shade([]stop{{0, 0x23d6fd}, {19, 0x1c9bff}, {38, 0x105bfa}}, y+x*.18)
	})
	return out
}
func save(file string, im image.Image) {
	f, err := os.Create(file)
	if err != nil {
		panic(err)
	}
	if err = png.Encode(f, im); err != nil {
		panic(err)
	}
	if err = f.Close(); err != nil {
		panic(err)
	}
}
func main() {
	icon := mark(512)
	save("tesser.png", icon)
	if len(os.Args) != 2 {
		return
	}
	preview := image.NewRGBA(image.Rect(0, 0, 444, 320))
	for i, bg := range []color.RGBA{{246, 247, 250, 255}, {31, 32, 36, 255}} {
		y := i*160 + 80
		draw.Draw(preview, image.Rect(0, y-80, 444, y+80), image.NewUniform(bg), image.Point{}, draw.Src)
		x := 30
		for _, n := range []int{128, 64, 48, 32, 24, 16} {
			xdraw.CatmullRom.Scale(preview, image.Rect(x, y-n/2, x+n, y+n/2), icon, icon.Bounds(), draw.Over, nil)
			x += n + 18
		}
	}
	save(os.Args[1], preview)
}
