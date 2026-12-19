package rfb

import (
	"fmt"
	"github.com/LeroChen/Tesser/rfb/ard"
	"image"
	"io"
)

type reader struct {
	r       io.Reader
	err     error
	scratch [4]byte
}

func (r *reader) read(dst []byte) {
	if r.err != nil || len(dst) == 0 {
		return
	}
	_, r.err = io.ReadFull(r.r, dst)
}
func (r *reader) number(n int) uint32 {
	clear(r.scratch[:])
	r.read(r.scratch[4-n:])
	return be.Uint32(r.scratch[:])
}
func (r *reader) u8() byte    { return byte(r.number(1)) }
func (r *reader) u16() uint16 { return uint16(r.number(2)) }
func (r *reader) u32() uint32 { return r.number(4) }
func (r *reader) bytes(n int) []byte {
	if r.err != nil {
		return nil
	}
	buf := make([]byte, n)
	r.read(buf)
	if r.err != nil {
		return nil
	}
	return buf
}
func (r *reader) sized(limit uint32) []byte {
	n := r.u32()
	if n > limit {
		r.err = errInvalid
		return nil
	}
	return r.bytes(int(n))
}
func (r *reader) short() []byte { return r.bytes(int(r.u16())) }
func (r *reader) skip(n int64) {
	if r.err != nil {
		return
	}
	if n < 0 || n > 256<<20 {
		r.err = errInvalid
		return
	}
	if n <= int64(len(r.scratch)) {
		r.read(r.scratch[:n])
		return
	}
	_, r.err = io.CopyN(io.Discard, r.r, n)
}
func (c *Client) readMsg() error {
	r := &c.rd
	id := r.u8()
	if r.err != nil {
		return r.err
	}
	switch id {
	case 0:
		return c.update()
	case 1:
		r.skip(3)
		r.skip(6 * int64(r.u16()))
	case 2, 4, 7, 150:
	case 3:
		r.skip(3)
		n := int32(r.u32())
		if n < 0 {
			r.skip(-int64(n))
			break
		}
		if int(n) > c.maxCutText() {
			r.skip(int64(n))
			break
		}
		data := r.bytes(int(n))
		if r.err == nil && c.Encrypted() {
			c.h.Clipboard(string(data))
		}
	case 20:
		r.skip(1)
		info := r.short()
		if len(info) >= 4 && be.Uint16(info[2:]) == 2 && c.Encrypted() {
			c.h.ClipboardAnnounced(true)
		}
	case 31:
		return c.readARDPasteboard()
	case 32:
		r.skip(4)
		r.skip(int64(r.u32()))
	case 34:
		r.skip(1)
		record := r.sized(5 << 20)
		if r.err == nil && c.Encrypted() {
			c.files.deliver(record)
		}
	case 35, 81:
		r.skip(int64(r.u16()))
	case 248:
		r.skip(3)
		flags := r.u32()
		size := r.u8()
		body := r.bytes(int(size))
		if flags>>31 == 1 && size <= 64 && r.err == nil {
			return c.write(append([]byte{248, 0, 0, 0, 0, 0, 0, byte(flags & 3), size}, body...))
		}
	default:
		return fmt.Errorf("unexpected control message %d", id)
	}
	return r.err
}
func (c *Client) update() error {
	r := &c.rd
	r.skip(1)
	count := r.u16()
	if r.err != nil {
		return r.err
	}
	c.mu.Lock()
	dim := image.Pt(c.width, c.height)
	if c.pro.requested {
		dim = image.Pt(1, 1)
	}
	p := autoRegion(dim)
	if !c.pro.live {
		p = append(p, request(dim, 1)...)
	}
	err := c.writeLocked(p)
	c.mu.Unlock()
	if err != nil {
		return err
	}
	for range count {
		header := r.bytes(12)
		if r.err != nil {
			return r.err
		}
		at := image.Pt(int(be.Uint16(header)), int(be.Uint16(header[2:])))
		size := image.Pt(int(be.Uint16(header[4:])), int(be.Uint16(header[6:])))
		code := int32(be.Uint32(header[8:]))
		if code == -224 {
			break
		}
		if err := c.rect(image.Rectangle{Min: at, Max: at.Add(size)}, code); err != nil {
			return err
		}
	}
	if err := c.upgrade(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.negotiateLocked()
}
func (c *Client) rect(rect image.Rectangle, code int32) error {
	r := &c.rd
	switch code {
	case 0, 16:
		if !rect.In(image.Rectangle{Max: c.DesktopSize()}) {
			return errInvalid
		}
		n := int64(rect.Dx()*rect.Dy()) * 4
		if code == 16 {
			n = int64(r.u32())
			if n > 128<<20 {
				return errInvalid
			}
		}
		r.skip(n)
	case -239, -314, 1104:
		return c.cursor(rect, code)
	case 1100, -258, -316:
	case -307:
		data := r.sized(1 << 20)
		if r.err == nil {
			c.h.Name(string(data))
		}
	case -308, -223:
		if code == -308 {
			n := r.u8()
			r.skip(3 + int64(n)*16)
			// ExtendedDesktopSize uses x=1 for our request and y for
			// its status. On failure the rectangle is not a new layout.
			if r.err == nil && rect.Min.X == 1 && rect.Min.Y != 0 {
				return c.rejectDisplay(rect.Min.Y)
			}
		}
		if r.err == nil {
			return c.layout(rect.Dx(), rect.Dy(), 0)
		}
	case 1101:
		w, h := r.u16(), r.u16()
		r.skip(4 + int64(r.u16())*28)
		if r.err == nil {
			return c.layout(int(w), int(h), 0)
		}
	case 1102:
		r.skip(int64(r.u16()))
		n := r.u32()
		if n > 16<<20 {
			return errInvalid
		}
		r.skip(4 + int64(n))
	case 1103:
		if r.u32() != 1 || c.session != nil {
			return errInvalid
		}
		var material [2][16]byte
		for i := range material {
			r.read(material[i][:])
			material[i] = ard.DecryptBlock(c.key, material[i])
		}
		c.session = &material
	case 1105:
		desc := r.short()
		if len(desc) >= 10 {
			w, h := int(be.Uint16(desc[6:])), int(be.Uint16(desc[8:]))
			scale := 0
			if be.Uint16(desc) == 5 {
				for _, n := range []int{1, 2} {
					if int(be.Uint16(desc[2:]))*n == w && int(be.Uint16(desc[4:]))*n == h {
						scale = n
					}
				}
			}
			return c.layout(w, h, scale)
		}
	case 1010, 1110:
		msg := r.short()
		if code == 1010 && r.err == nil {
			return c.mediaReply(append(be.AppendUint16(nil, uint16(len(msg))), msg...))
		}
	default:
		return fmt.Errorf("unnegotiated encoding %d", code)
	}
	return r.err
}
