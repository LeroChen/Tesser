package rfb

import (
	"context"
	"errors"
	"github.com/LeroChen/Tesser/rfb/ard"
	"io"
	"math"
	"net"
	"time"
)

var ErrNoAppleWheel = errors.New("Mac did not advertise scrolling")

// There is one serialized writer. The media sockets do not acquire this
// lock. Every file packet yields to keyboard, mouse and control traffic.
func (c *Client) writeLocked(b []byte) error {
	if c.closed.Load() {
		return net.ErrClosed
	}
	n, e := c.out.Write(b)
	if e == nil && n != len(b) {
		e = io.ErrShortWrite
	}
	return e
}
func (c *Client) writeWait(ctx context.Context, b []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.conn != nil {
		timeout := time.Now().Add(12 * time.Second)
		if deadline, ok := ctx.Deadline(); ok && deadline.Before(timeout) {
			timeout = deadline
		}
		c.conn.SetWriteDeadline(timeout)
		defer c.conn.SetWriteDeadline(time.Time{})
	}
	e := c.writeLocked(b)
	if e != nil && c.conn != nil {
		c.conn.Close()
	}
	return e
}
func (c *Client) write(b []byte) error { return c.writeWait(context.Background(), b) }

func (c *Client) KeyEventCode(_ uint32, sym uint32, down bool) error {
	if sym == 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		c.conn.SetWriteDeadline(time.Now().Add(12 * time.Second))
		defer c.conn.SetWriteDeadline(time.Time{})
	}
	if !c.secure.Load() {
		v := ard.KeyEventBlock(c.key, sym, down, uint32(time.Now().UnixMicro())|1)
		return c.writeLocked(append([]byte{16, 0}, v[:]...))
	}
	msg := [8]byte{4}
	if down {
		msg[1] = 1
	}
	be.PutUint32(msg[4:], sym)
	return c.writeLocked(msg[:])
}
func appendPointer(dst []byte, mask uint16, x, y int) []byte {
	// Swap middle and secondary button bits for the Apple server.
	bits := byte(mask&121) | byte(mask&2)<<1 | byte(mask&4)>>1
	return point(append(dst, 5, bits), x, y)
}
func (c *Client) PointerEvent(mask uint16, x, y int) error {
	p := c.DesktopSize()
	return c.write(appendPointer(nil, mask, min(x, p.X-1), min(y, p.Y-1)))
}

// Keep all edges in a single encrypted write so a file transfer cannot
// introduce pauses between a press and its release.
func (c *Client) WheelBurst(buttons uint16, x, y, ticks int) error {
	n := max(-6, min(6, ticks))
	if n == 0 {
		return nil
	}
	size := c.DesktopSize()
	x, y = min(x, size.X-1), min(y, size.Y-1)
	edge := uint16(16)
	if n < 0 {
		n = -n
		edge = 8
	}
	payload := make([]byte, 0, 12*n)
	for range n {
		payload = appendPointer(payload, buttons|edge, x, y)
		payload = appendPointer(payload, buttons, x, y)
	}
	return c.write(payload)
}
func point(b []byte, x, y int) []byte {
	for _, v := range []int{x, y} {
		b = be.AppendUint16(b, uint16(min(65535, max(0, v))))
	}
	return b
}
func (c *Client) AppleWheelAvailable() bool { return c.accepts(23) }
func clampInt16(value float64) int16        { return int16(min(32767, max(-32768, math.Round(value)))) }
func appleWheelMsg(lines float64, ticks, options uint32, x, y int) []byte {
	b := make([]byte, 54, 58)
	b[0], b[3], b[5], b[7] = 23, 54, 1, 11
	be.PutUint16(b[8:], uint16(clampInt16(lines)))
	be.PutUint32(b[14:], uint32(int32(lines*65536)))
	be.PutUint32(b[26:], uint32(int32(math.Round(lines*10))))
	be.PutUint32(b[46:], ticks)
	be.PutUint32(b[50:], options)
	return point(b, x, y)
}
func (c *Client) AppleWheel(delta float64, x, y int) error {
	if !c.AppleWheelAvailable() {
		return ErrNoAppleWheel
	}
	return c.write(appleWheelMsg(delta, 1, 0, x, y))
}
func (c *Client) AppleScrollPhase(lines float64, phase uint32, x, y int) error {
	if !c.AppleWheelAvailable() {
		return ErrNoAppleWheel
	}
	b := [32]byte{23, 0, 0, 32, 0, 1, 0, 8}
	be.PutUint32(b[12:], math.Float32bits(float32(math.Round(lines*10))))
	be.PutUint32(b[24:], phase)
	return c.write(append(appleWheelMsg(lines, 0, 2, x, y), point(b[:], x, y)...))
}
