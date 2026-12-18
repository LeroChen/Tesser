package rfb

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"image"
	"io"
)

type ardCursor struct {
	pixels  *image.RGBA
	hotspot image.Point
	used    uint64
}

// The server can select an earlier shape by ID without sending pixels.
// Keep frequently selected cursors across long sessions with custom icons.
func (c *Client) rememberCursor(id uint32, pixels *image.RGBA, hot image.Point) {
	if c.cursorCache == nil {
		c.cursorCache = make(map[uint32]ardCursor)
	}
	if _, replacing := c.cursorCache[id]; !replacing && len(c.cursorCache) >= 64 {
		var victim uint32
		oldest := ^uint64(0)
		for key, shape := range c.cursorCache {
			if shape.used < oldest {
				oldest, victim = shape.used, key
			}
		}
		delete(c.cursorCache, victim)
	}
	c.cursorCache[id] = ardCursor{pixels: pixels, hotspot: hot}
}

func (c *Client) selectCursor(id uint32) {
	cursor, ok := c.cursorCache[id]
	if !ok {
		// Do not strand the last hand or resize cursor over unrelated UI.
		c.h.Cursor(nil, image.Point{})
		return
	}
	c.cursorTick++
	cursor.used = c.cursorTick
	c.cursorCache[id] = cursor
	if target, ok := c.h.(interface {
		ARDCursor(*image.RGBA, image.Point)
	}); ok {
		target.ARDCursor(cursor.pixels, cursor.hotspot)
	} else {
		c.h.Cursor(cursor.pixels, cursor.hotspot)
	}
}

func (c *Client) cursor(rect image.Rectangle, codec int32) error {
	if codec == 1104 {
		return c.readARDCursorAlpha(rect)
	}
	r := &c.rd
	w, h := rect.Dx(), rect.Dy()
	if w > 512 || h > 512 {
		return errInvalid
	}
	if codec == -314 && r.u32() != 0 {
		return errInvalid
	}
	pic := image.NewRGBA(image.Rect(0, 0, w, h))
	r.read(pic.Pix)
	if codec == -239 {
		step := (w + 7) / 8
		mask := r.bytes(step * h)
		if r.err != nil {
			return r.err
		}
		for y := range h {
			for x := range w {
				off := y*pic.Stride + 4*x
				if mask[y*step+x/8]&(128>>(x%8)) == 0 {
					clear(pic.Pix[off : off+4])
				} else {
					pic.Pix[off+3] = 255
				}
			}
		}
	}
	if r.err == nil {
		c.h.Cursor(pic, rect.Min)
	}
	return r.err
}
func unpackPointer(data, raw []byte) bool {
	z, e := zlib.NewReader(bytes.NewReader(data))
	if e != nil {
		z = flate.NewReader(bytes.NewReader(data))
	}
	defer z.Close()
	if _, e = io.ReadFull(z, raw); e != nil {
		return false
	}
	// Read through the stream trailer. ReadFull can return success
	// before the zlib checksum is verified.
	var extra [1]byte
	n, err := z.Read(extra[:])
	// macOS also sends Z_SYNC_FLUSH blocks without a final checksum.
	flush := err == io.ErrUnexpectedEOF && bytes.HasSuffix(data, []byte{0, 0, 0xff, 0xff})
	return n == 0 && (err == io.EOF || flush)
}

// A store replaces an ID even if the new shape can't be decoded. Don't
// leave its old cursor visible or resurrect it on an ID-only selection.
func (c *Client) discardCursor(id uint32) {
	delete(c.cursorCache, id)
	c.h.Cursor(nil, image.Point{})
}

func (c *Client) readARDCursorAlpha(rect image.Rectangle) error {
	id := c.rd.u32()
	data := c.rd.sized(16 << 20)
	if c.rd.err != nil {
		return c.rd.err
	}
	if len(data) > 0 {
		w, h := rect.Dx(), rect.Dy()
		if id < 1000 || rect.Empty() || w > 512 || h > 512 {
			c.discardCursor(id)
			return nil
		}
		area := w * h
		decoded := make([]byte, area*5)
		if !unpackPointer(data, decoded) {
			c.discardCursor(id)
			return nil
		}
		rgba := image.NewRGBA(image.Rect(0, 0, w, h))
		for i, alpha := range decoded[area*4:] {
			j := 4 * i
			for channel := range 3 {
				rgba.Pix[j+channel] = min(alpha, decoded[j+2-channel])
			}
			rgba.Pix[j+3] = alpha
		}
		c.rememberCursor(id, rgba, rect.Min)
	}
	c.selectCursor(id)
	return nil
}
