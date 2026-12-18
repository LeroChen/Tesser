//go:build ignore

// Generate device artwork for Windows shortcuts. Run with go generate .
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"

	xdraw "golang.org/x/image/draw"
)

type stop struct {
	at  float64
	rgb uint32
}
type gradient []stop

func (g gradient) at(x float64) color.RGBA {
	i := 1
	for i < len(g)-1 && x > g[i].at {
		i++
	}
	a, b := g[i-1], g[i]
	t := max(0, min(1, (x-a.at)/(b.at-a.at)))
	ch := func(k int) uint8 { return uint8(.5 + float64(a.rgb>>k&255)*(1-t) + float64(b.rgb>>k&255)*t) }
	return color.RGBA{ch(16), ch(8), ch(0), 255}
}

var aluminum = gradient{{0, 0x475367}, {.027, 0xa3b0c1}, {.085, 0xecf3ff}, {.16, 0xcdd7e4}, {.32, 0xb5c1d2}, {.68, 0x9ba8ba}, {.87, 0x8492a7}, {.94, 0xaab7ca}, {1, 0x435066}}
var lid = gradient{{0, 0xffffff}, {.25, 0xf4f8ff}, {.58, 0xd6dfea}, {1, 0xa3b2c9}}
var sky = gradient{{0, 0x2047cf}, {.29, 0x057dff}, {.48, 0x34e3ff}, {.49, 0x9dfbff}, {.54, 0x2698ff}, {.68, 0x0839d4}, {.69, 0x879dff}, {.78, 0x5e3bfc}, {1, 0x241390}}

func rgb(hex uint32) color.RGBA {
	return color.RGBA{uint8(hex >> 16), uint8(hex >> 8), uint8(hex), 255}
}
func inside(x, y, l, t, r, b, rad float64) bool {
	dx, dy := max(l+rad-x, x-r+rad, 0), max(t+rad-y, y-b+rad, 0)
	return dx*dx+dy*dy <= rad*rad
}
func shadow(x, y, w float64) color.RGBA {
	u, v := (x-50)/w, y/3.3
	return color.RGBA{0, 0, 0, uint8(84 * math.Exp(-u*u*u*u-v*v))}
}

// The mini is drawn in shallow perspective. Map the top face to a square
// so the device corners and the ribbon carry the same foreshortening.
func mini(x, y float64, mark image.Image) color.RGBA {
	u := (x-50)/(.83+.17*(y-10)/54) + 50
	v := (y-10)*90/54 + 5
	if inside(u, v, 5, 5, 95, 95, 16) {
		if !inside(u, v, 5.8, 5.8, 94.2, 94.2, 15.2) {
			return rgb(0x8795aa)
		}
		if !inside(u, v, 6.7, 6.9, 93.3, 93.3, 14.5) {
			return rgb(0xf9feff)
		}
		metal := lid.at((u + v) / 200)
		if u >= 27 && u < 73 && v >= 27 && v < 73 {
			m := mark.At(int((u-27)*float64(mark.Bounds().Dx())/46), int((v-27)*float64(mark.Bounds().Dy())/46))
			r, g, b, a := m.RGBA()
			blend := func(ch uint32, c byte) byte { return byte((ch + uint32(c)*(65535-a)/255) >> 8) }
			return color.RGBA{blend(r, metal.R), blend(g, metal.G), blend(b, metal.B), 255}
		}
		return metal
	}
	// Right and left edges curve into the front face.
	if inside(x, y, 6.05, 43, 93.95, 87, 13) {
		if inside(x, y, 20, 72, 28, 75.3, 1.65) || inside(x, y, 32, 72, 40, 75.3, 1.65) || inside(x, y, 70, 71.25, 74.75, 76, 2.375) {
			return rgb(0x1d2534)
		}
		if inside(x, y, 79, 72, 82, 75, 1.5) {
			return rgb(0xffffff)
		}
		if y > 85.5 {
			return rgb(0x596678)
		}
		return aluminum.at((x - 6) / 88)
	}
	if inside(x, y, 19, 81, 81, 90, 4) {
		return rgb(0x2b3342)
	}
	return shadow(x, y-89, 37)
}

func display(x, y float64, book bool) color.RGBA {
	l, t, r, b := 4., 8., 96., 76.
	if book {
		l, t, r, b = 9, 14, 91, 81
		if inside(x, y, 1, 78, 99, 85, 3.5) {
			if inside(x, y, 40, 76, 60, 80.4, 2) {
				return rgb(0x68768c)
			}
			if y >= 83.3 {
				return rgb(0x56647c)
			}
			if y < 79 {
				return rgb(0xf1f8ff)
			}
			return aluminum.at(x / 100)
		}
	}
	if inside(x, y, l, t, r, b, 6) {
		if !inside(x, y, l+.9, t+.9, r-.9, b-.9, 5.2) {
			return rgb(0x79899e)
		}
		if book && inside(x, y, 43, 15, 57, 20.4, 2) {
			return rgb(0x0a1020)
		}
		bottom := b - 10
		if book {
			bottom = b - 3
		} else if y > bottom+2 {
			return lid.at(.65*x/100 + .28)
		}
		if inside(x, y, l+3, t+3, r-3, bottom, 3) {
			u, v := (x-l)/(r-l), (y-t)/(bottom-t)
			return sky.at(.57*v + .38*u + .10*math.Sin(u*6+2*v))
		}
		return rgb(0x10182a)
	}
	if book {
		return shadow(x, y-85, 40)
	}
	if inside(x, y, 31, 89, 69, 94, 2.5) {
		return aluminum.at((x - 31) / 38)
	}
	if y > 73 && y < 90 && math.Abs(x-50) < 10+(y-76)*.19 {
		return gradient{{76, 0x52627c}, {80, 0x8191a8}, {90, 0xe3efff}}.at(y)
	}
	return shadow(x, y-94, 21)
}

func render(kind string, mark image.Image) *image.RGBA {
	const n = 1024
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for j := range n {
		for i := range n {
			x, y := (float64(i)+.5)*100/n, (float64(j)+.5)*100/n
			var c color.RGBA
			if kind == "mini" {
				c = mini(x, y, mark)
			} else {
				c = display(x, y, kind == "book")
			}
			out.SetRGBA(i, j, c)
		}
	}
	return out
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	f, err := os.Open("tesser.png")
	check(err)
	mark, err := png.Decode(f)
	check(err)
	check(f.Close())
	check(os.MkdirAll("devices", 0755))
	preview := image.NewRGBA(image.Rect(0, 0, 780, 540))
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}
	for row, kind := range []string{"mini", "book", "desktop"} {
		src := render(kind, mark)
		data := make([]byte, 6+16*len(sizes))
		data[2] = 1
		data[4] = byte(len(sizes))
		for i, n := range sizes {
			im := image.NewRGBA(image.Rect(0, 0, n, n))
			xdraw.CatmullRom.Scale(im, im.Bounds(), src, src.Bounds(), draw.Src, nil)
			var buf bytes.Buffer
			check(png.Encode(&buf, im))
			p := data[6+i*16:]
			p[0], p[1], p[4], p[6] = byte(n), byte(n), 1, 32
			binary.LittleEndian.PutUint32(p[8:], uint32(buf.Len()))
			binary.LittleEndian.PutUint32(p[12:], uint32(len(data)))
			data = append(data, buf.Bytes()...)
		}
		check(os.WriteFile(filepath.Join("devices", kind+".ico"), data, 0644))
		for col, bg := range []uint32{0xf2f5fa, 0x25272e} {
			x, y := 390*col, 180*row
			draw.Draw(preview, image.Rect(x, y, x+390, y+180), image.NewUniform(rgb(bg)), image.Point{}, draw.Src)
			x += 16
			for _, n := range []int{144, 64, 48, 32, 24, 16} {
				r := image.Rect(x, y+90-n/2, x+n, y+90+n/2)
				xdraw.CatmullRom.Scale(preview, r, src, src.Bounds(), draw.Over, nil)
				x += n + 8
			}
		}
	}
	if len(os.Args) == 2 {
		p, err := os.Create(os.Args[1])
		check(err)
		check(png.Encode(p, preview))
		check(p.Close())
	}
}
