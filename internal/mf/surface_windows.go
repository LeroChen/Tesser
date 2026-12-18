package mf

import (
	"errors"
	"golang.org/x/sys/windows"
	"image"
	"unsafe"
)

var (
	pitchKey  = uuid("644b4e48-1e02-4516-b0eb-c01ca9d49ac6")
	rangeKey  = uuid("c21b8ee5-b956-4071-8daf-325edf5cab11")
	matrixKey = uuid("3e23d450-2c75-4d25-a00e-b91670d12327")
	apertures = []windows.GUID{
		uuid("d7388766-18fe-4c4b-a37b-bd3cad62e0b9"),
		uuid("66758743-7e5f-400d-980a-aa8596c85696"),
		uuid("79614dde-9187-48fb-b8c7-4d52689de649"),
	}
	badSurface = errors.New("invalid video surface geometry")
)

type videoLayout struct {
	planar                bool
	crop                  image.Rectangle
	stride, width, height int
	capacity              uint32
	colors                *yuv
}

func readLayout(attrs *object) (videoLayout, error) {
	var l videoLayout
	var dimensions uint64
	if e := attrs.invoke(8, uintptr(unsafe.Pointer(&sizeKey)), uintptr(unsafe.Pointer(&dimensions))).check("Video dimensions"); e != nil {
		return l, e
	}
	l.width, l.height = int(dimensions>>32), int(uint32(dimensions))
	if l.width < 1 || l.height < 1 || l.width > 16384 || l.height > 16384 || l.width*l.height > 64<<20 {
		return l, badSurface
	}
	switch attrs.format() {
	case nv12:
		l.planar = true
	case ayuv:
	default:
		return l, badSurface
	}
	l.crop = image.Rect(0, 0, l.width, l.height)
	for _, key := range apertures {
		var area struct {
			xFrac uint16
			x     int16
			yFrac uint16
			y     int16
			w, h  int32
		}
		var n uint32
		if int32(attrs.invoke(15, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&area)), unsafe.Sizeof(area), uintptr(unsafe.Pointer(&n)))) < 0 || n != 16 || area.w <= 0 || area.h <= 0 {
			continue
		}
		region := image.Rect(0, 0, int(area.w), int(area.h)).Add(image.Pt(int(area.x), int(area.y))).Intersect(l.crop)
		if !region.Empty() {
			l.crop = region
			break
		}
	}
	l.stride = int(int32(attrs.number(pitchKey, 0)))
	l.colors = newYUV(attrs.number(matrixKey, 1) == 1, attrs.number(rangeKey, 0) == 1)
	return l, nil
}
func (l videoLayout) read(pixels *object, f *Frame) error {
	// Lock through IMFMediaBuffer for a contiguous view, including 2D
	// buffers with native alignment different from the negotiated stride.
	var head *byte
	var length uint32
	if e := pixels.invoke(3, uintptr(unsafe.Pointer(&head)), 0, uintptr(unsafe.Pointer(&length))).check("Lock output"); e != nil {
		return e
	}
	defer pixels.invoke(4)
	return l.convert(f, head, l.stride, int(length))
}
func (l videoLayout) convert(f *Frame, head *byte, pitch, length int) error {
	row := 4 * l.width
	if l.planar {
		row = (l.width + 1) &^ 1
	}
	// Some AYUV providers advertise pixels rather than bytes per row.
	if pitch == 0 || (!l.planar && pitch == l.width) {
		pitch = row
	}
	if head == nil || pitch < row || pitch > 1<<20 || length > 512<<20 || length < pitch*l.crop.Max.Y || l.crop.Empty() {
		return badSurface
	}
	plane := 0
	if l.planar {
		rows := length * 2 / (pitch * 3)
		if rows < l.crop.Max.Y || rows > l.height+256 {
			return badSurface
		}
		plane = pitch * rows
		if length-plane < pitch*((l.crop.Max.Y+1)/2) {
			return badSurface
		}
	}
	data := unsafe.Slice(head, length)
	f.RGBA = image.NewRGBA(l.crop.Sub(l.crop.Min))
	if l.planar {
		nv12ToRGBA(f.RGBA, data[:plane], data[plane:], pitch, l.crop.Min, l.colors)
	} else {
		ayuvToRGBA(f.RGBA, data, pitch, l.crop.Min, l.colors)
	}
	return nil
}
