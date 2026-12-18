package rfb

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	"os"
	"testing"
)

// TestARDCursorFromMac feeds the 1104 stores desktop (macOS 27.2) sent
// for its arrow and I-beam, then a select of the arrow, which comes with
// a zero rectangle.
func TestARDCursorFromMac(t *testing.T) {
	h := &testHandler{ev: make(chan event, 4)}
	c := &Client{h: h, cursorCache: map[uint32]ardCursor{}}
	feed := func(id uint32, z []byte, r image.Rectangle) event {
		t.Helper()
		var b bytes.Buffer
		binary.Write(&b, binary.BigEndian, []uint32{id, uint32(len(z))})
		b.Write(z)
		c.rd.r = &b
		if err := c.readARDCursorAlpha(r); err != nil {
			t.Fatal(err)
		}
		if b.Len() != 0 {
			t.Fatalf("%d bytes left", b.Len())
		}
		return h.next(t, "cursor")
	}
	for _, tc := range []struct {
		file  string
		id    uint32
		r     image.Rectangle
		white int // soft white edge pixels: premultiplied, c == a < 255
	}{
		{"ard_cursor_arrow_28x40.zlib", 1000, image.Rect(5, 5, 33, 45), 2},
		{"ard_cursor_ibeam_23x22.zlib", 1001, image.Rect(12, 11, 35, 33), 36},
	} {
		z, err := os.ReadFile("testdata/" + tc.file)
		if err != nil {
			t.Fatal(err)
		}
		e := feed(tc.id, z, tc.r)
		if e.img == nil || e.rect.Min != tc.r.Min || e.img.Rect.Size() != tc.r.Size() {
			t.Fatalf("%s: hotspot %v size %v", tc.file, e.rect.Min, e.img.Rect.Size())
		}
		partial, white := 0, 0
		for i := 0; i < len(e.img.Pix); i += 4 {
			p := e.img.Pix[i : i+4]
			if max(p[0], p[1], p[2]) > p[3] {
				t.Fatalf("%s: pixel %d %v is not premultiplied", tc.file, i/4, p)
			}
			if p[3] > 0 && p[3] < 255 {
				partial++ // the fallback cursor has none
				if p[0] == p[3] {
					white++
				}
			}
		}
		if partial == 0 || white != tc.white {
			t.Errorf("%s: %d soft pixels, %d soft white; want some and %d (not darkened twice)", tc.file, partial, white, tc.white)
		}
	}
	e := feed(1000, nil, image.Rectangle{})
	if e.rect.Min != image.Pt(5, 5) || e.img.Rect.Dx() != 28 {
		t.Errorf("select of 1000: hotspot %v size %v, want the arrow", e.rect.Min, e.img.Rect.Size())
	}
}
func TestCursorCacheRetainsHotShapes(t *testing.T) {
	h := &testHandler{ev: make(chan event, 1)}
	c := &Client{h: h}
	hot := image.Pt(5, 5)
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	use := func(id uint32) event { c.selectCursor(id); return <-h.ev }
	c.rememberCursor(1000, img, hot)
	for id := uint32(1001); id < 1150; id++ {
		if e := use(1000); e.img != img || e.rect.Min != hot {
			t.Fatal("lost active pointer", id)
		}
		c.rememberCursor(id, img, image.Point{})
		use(id)
	}
	c.rememberCursor(1149, img, hot)
	if len(c.cursorCache) != 64 || use(1149).rect.Min != hot || use(1001).img != nil {
		t.Fatal("cache replacement or eviction")
	}
}

func TestBrokenCursorStoreClearsReusedID(t *testing.T) {
	h := &testHandler{ev: make(chan event, 2)}
	c := &Client{h: h}
	const id = 1007
	for _, rect := range []image.Rectangle{image.Rect(1, 1, 17, 17), image.Rect(0, 0, 513, 16), {}} {
		c.rememberCursor(id, image.NewRGBA(image.Rect(0, 0, 16, 16)), image.Pt(1, 1))
		var b bytes.Buffer
		binary.Write(&b, binary.BigEndian, []uint32{id, 3})
		b.WriteString("bad")
		c.rd.r = &b
		if err := c.readARDCursorAlpha(rect); err != nil {
			t.Fatal(err)
		}
		if e := h.next(t, "cursor"); e.img != nil {
			t.Fatal("old cursor visible")
		}
		c.selectCursor(id)
		if e := h.next(t, "cursor"); e.img != nil {
			t.Fatal("reused stale ID")
		}
	}
}

func TestCursorStreamIntegrity(t *testing.T) {
	data, err := os.ReadFile("testdata/ard_cursor_arrow_28x40.zlib")
	if err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, 28*40*5)
	if unpackPointer(data, raw[:len(raw)-1]) || unpackPointer(data[:len(data)-1], raw) {
		t.Fatal("accepted wrong length or missing trailer")
	}
	var compressed bytes.Buffer
	z := zlib.NewWriter(&compressed)
	if _, err := z.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	full := compressed.Bytes()
	if !unpackPointer(full, raw) {
		t.Fatal("rejected a complete stream")
	}
	full[len(full)-1] ^= 1
	if unpackPointer(full, raw) {
		t.Fatal("accepted invalid cursor checksum")
	}
}
