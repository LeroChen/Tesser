package mf

import (
	"image"
	"math"
	"runtime"
	"sync"
)

// Four immutable colour transforms. Each channel lookup is pre-scaled
// to 16 fractional bits, including studio-range expansion.
type yuv struct{ luma, red, blue, greenU, greenV [256]int32 }

var matrices = func() (all [4]yuv) {
	for index := range all {
		m := &all[index]
		kr, kb := .299, .114
		if index&1 != 0 {
			kr, kb = .2126, .0722
		}
		black, gain, chroma := 16., 255./219, 255./224
		if index&2 != 0 {
			black, gain, chroma = 0, 1, 1
		}
		fixed := func(x float64) int32 { return int32(math.Round(x * 65536)) }
		for v := range 256 {
			m.luma[v] = fixed((float64(v)-black)*gain) + 32768
			difference := (float64(v) - 128) * 2 * chroma
			m.red[v] = fixed(difference * (1 - kr))
			m.blue[v] = fixed(difference * (1 - kb))
			m.greenU[v] = fixed(difference * (1 - kb) * kb / (1 - kb - kr))
			m.greenV[v] = fixed(difference * (1 - kr) * kr / (1 - kb - kr))
		}
	}
	return
}()

func newYUV(hd, full bool) *yuv {
	n := 0
	if hd {
		n++
	}
	if full {
		n += 2
	}
	return &matrices[n]
}
func clip(n int32) byte { return byte(min(255, max(0, n>>16))) }
func (m *yuv) store(p []byte, y, u, v byte) {
	l := m.luma[y]
	p[3] = 255
	p[0] = clip(l + m.red[v])
	p[1] = clip(l - m.greenU[u] - m.greenV[v])
	p[2] = clip(l + m.blue[u])
}
func paint(out *image.RGBA, row func(int, []byte)) {
	rows := out.Rect.Dy()
	workers := min(8, runtime.GOMAXPROCS(0), max(1, rows/96))
	var group sync.WaitGroup
	for n := range workers {
		draw := func() {
			for y := n * rows / workers; y < (n+1)*rows/workers; y++ {
				row(y, out.Pix[y*out.Stride:][:4*out.Rect.Dx()])
			}
		}
		if n == workers-1 {
			draw()
		} else {
			group.Go(draw)
		}
	}
	group.Wait()
}
func ayuvToRGBA(out *image.RGBA, data []byte, stride int, origin image.Point, m *yuv) {
	paint(out, func(row int, rgb []byte) {
		at := (row+origin.Y)*stride + 4*origin.X
		src := data[at : at+len(rgb)]
		for i := 0; i < len(rgb); i += 4 {
			m.store(rgb[i:i+4], src[i+2], src[i+1], src[i])
		}
	})
}
func nv12ToRGBA(out *image.RGBA, y, uv []byte, stride int, origin image.Point, m *yuv) {
	paint(out, func(row int, rgb []byte) {
		line := row + origin.Y
		luma := y[line*stride+origin.X:]
		chroma := uv[(line/2)*stride:]
		for col := range len(rgb) / 4 {
			idx := (origin.X + col) &^ 1
			m.store(rgb[4*col:4*col+4], luma[col], chroma[idx], chroma[idx+1])
		}
	})
}
func (m *yuv) rgb(y, u, v byte) (byte, byte, byte) {
	var p [4]byte
	m.store(p[:], y, u, v)
	return p[0], p[1], p[2]
}
