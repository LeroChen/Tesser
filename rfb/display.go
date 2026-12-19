package rfb

import (
	"errors"
	"github.com/LeroChen/Tesser/rfb/apple"
	"image"
	"math"
	"time"
)

var ErrNoDisplayConfiguration = errors.New("Mac does not support virtual displays")

func OriginalDisplaySize(p image.Point) image.Point {
	if p.X < 1 || p.Y < 1 {
		return image.Pt(1920, 1080)
	}
	ratio := max(1, float64(p.X)/3840, float64(p.Y)/2160)
	limit := func(n int) int { return max(2, int(float64(n)/ratio+.5)&^1) }
	return image.Pt(limit(p.X), limit(p.Y))
}

type mode struct {
	pixels image.Point
	scale  int
}

func screen(p image.Point, d int) mode {
	d = min(2, max(1, d))
	return mode{image.Pt(max(d, min(3840, p.X))/d*d, max(d, min(2160, p.Y))/d*d), d}
}
func (m mode) packet() []byte {
	// One virtual monitor, 132 dpi logical scale. All offsets below are
	// relative to the beginning of the 184-byte display descriptor.
	msg := make([]byte, 196)
	copy(msg, []byte{29, 0, 0, 192, 0, 1, 0, 1})
	desc := msg[12:]
	be.PutUint16(desc, 184)
	copy(desc[2:122], "Screen Sharing Virtual Display")
	logical := m.pixels.Div(m.scale)
	mm := func(n int) uint32 { return math.Float32bits(float32(n) / 132 * 25.4) }
	for i, n := range []uint32{1, 4, mm(logical.X), mm(logical.Y), 3840, 2160} {
		be.PutUint32(desc[122+i*4:], n)
	}
	be.PutUint32(desc[150:], 7)
	be.PutUint16(desc[154:], 1)
	for i, n := range []int{m.pixels.X, m.pixels.Y, logical.X, logical.Y} {
		be.PutUint32(desc[156+i*4:], uint32(n))
	}
	be.PutUint64(desc[172:], math.Float64bits(60))
	return msg
}

type displayState struct {
	current, next mode
	timer         *time.Timer
	epoch         uint64
	layout        bool
}

func (c *Client) DisplayConfigurationAvailable() bool { return c.accepts(29) }

// Release the rejected mode so an identical retry can reach the wire.
// If a newer size was queued, continue directly with that request.
func (c *Client) rejectDisplay(status int) error {
	c.mu.Lock()
	s := &c.display
	if s.current.scale == 0 {
		c.mu.Unlock()
		return nil
	}
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if s.next == s.current {
		s.next = mode{}
	}
	s.current = mode{}
	if s.next.scale != 0 {
		err := c.dispatchLocked()
		c.mu.Unlock()
		return err
	}
	c.mu.Unlock()
	if handler, ok := c.h.(interface{ DesktopSizeFailed(int) }); ok {
		handler.DesktopSizeFailed(status)
	}
	return nil
}

func (c *Client) SetDisplayConfiguration(w, h, d int) error {
	if !c.DisplayConfigurationAvailable() {
		return ErrNoDisplayConfiguration
	}
	if w <= 0 || h <= 0 || d < 1 || d > 2 {
		return errInvalid
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.display.next = screen(image.Pt(w*d, h*d), d)
	return c.dispatchLocked()
}

// Keep just the latest resize while the previous monitor is being created.
func (c *Client) dispatchLocked() error {
	s := &c.display
	if s.timer != nil || s.next.scale == 0 || s.current == s.next {
		return nil
	}
	s.current = s.next
	s.epoch++
	id := s.epoch
	c.pro.live = false
	s.timer = time.AfterFunc(650*time.Millisecond, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.closed.Load() || s.epoch != id || s.timer == nil {
			return
		}
		s.timer = nil
		if e := c.dispatchLocked(); e != nil {
			c.conn.Close()
			return
		}
		if e := c.negotiateLocked(); e != nil {
			c.conn.Close()
		}
	})
	return c.writeLocked(append(autoRegion(image.Pt(1, 1)), s.current.packet()...))
}
func (c *Client) layout(w, h, scale int) error {
	if w <= 0 || h <= 0 {
		return nil
	}
	c.mu.Lock()
	s := &c.display
	s.layout = true
	c.width, c.height = w, h
	if s.timer != nil && s.current.pixels == image.Pt(w, h) {
		s.timer.Stop()
		s.timer = nil
	}
	e := c.dispatchLocked()
	c.mu.Unlock()
	if hnd, ok := c.h.(interface{ ARDDisplayScale(int, int, int) }); ok && scale != 0 {
		hnd.ARDDisplayScale(w, h, scale)
	}
	c.h.Resize(w, h)
	return e
}
func encodings(video bool) []byte {
	ids := []int32{16, 1100, 1101, 1102, 1103, 1104, 1105, 1110, 0, -314, -239, -223, -308, -307, -224, -254}
	if video {
		ids = append([]int32{1010}, ids...)
	}
	b := make([]byte, 4+4*len(ids))
	b[0] = 2
	be.PutUint16(b[2:], uint16(len(ids)))
	for i, v := range ids {
		be.PutUint32(b[4+4*i:], uint32(v))
	}
	return b
}
func autoRegion(p image.Point) []byte {
	return point([]byte{9, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0}, p.X, p.Y)
}
func request(p image.Point, incremental byte) []byte {
	return point([]byte{3, incremental, 0, 0, 0, 0}, p.X, p.Y)
}
func (c *Client) startDesktop() error {
	hello := make([]byte, 66, 420)
	copy(hello, []byte{33, 0, 0, 62, 0, 1})
	for i, v := range []byte{2, 6, 1, 0, 15} {
		hello[9+4*i] = v
	}
	copy(hello[34:], []byte{176, 0, 12, 3, 144, 0, 0, 0, 0, 0, 64})
	hello = append(hello, 10, 0, 0, 1, 13, 1, 0, 0, 0, 0, 0, 0)
	hello = append(hello, apple.AutoPasteboardMessage(true)...)
	hello = append(hello, 18, 0, 0, 1, 0, 1, 0, 1, 0, 0, 0, 1)
	initial := image.Pt(c.width, c.height)
	if c.DisplayConfigurationAvailable() {
		cfg := c.opt.HighPerformance
		want := cfg.Size
		if want.X <= 0 || want.Y <= 0 {
			want = OriginalDisplaySize(initial)
		}
		c.display.current = screen(want, cfg.Density)
		hello = append(hello, c.display.current.packet()...)
	}
	hello = append(hello, 0, 0, 0, 0, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 0, 8, 16, 0, 0, 0)
	hello = append(hello, encodings(false)...)
	return c.write(append(hello, request(initial, 0)...))
}
