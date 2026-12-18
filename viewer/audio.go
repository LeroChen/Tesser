package viewer

import (
	"encoding/binary"
	"io"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/audio"
)

// Store interleaved samples in a fixed-size ring. Only complete frames
// enter or leave it. Overflow discards the oldest audio without a memmove.
type pcmPlayer struct {
	rate, channels, maxLag int
	ready                  *sync.Cond
	buf                    []float32
	head, queued           int
	closed                 bool
	muted                  *atomic.Bool
	output                 *audio.Player
}

func newPCMBuffer(rate, channels int, mute *atomic.Bool) *pcmPlayer {
	capacity := max(1, rate/4)
	return &pcmPlayer{rate: rate, channels: channels, maxLag: capacity, muted: mute, buf: make([]float32, capacity*channels), ready: sync.NewCond(&sync.Mutex{})}
}
func newPCMPlayer(rate, channels int, mute *atomic.Bool) *pcmPlayer {
	stream := newPCMBuffer(rate, channels, mute)
	stream.output = audio.NewPlayer(stream)
	stream.output.Play()
	return stream
}
func (p *pcmPlayer) SampleRate() int       { return p.rate }
func (p *pcmPlayer) Channels() int         { return p.channels }
func (*pcmPlayer) Len() int64              { return -1 }
func (*pcmPlayer) SetPosition(int64) error { return nil }

func (p *pcmPlayer) write(b []byte) {
	samples := len(b) / (2 * p.channels) * p.channels
	if samples == 0 {
		return
	}
	capacity := len(p.buf)
	if samples > capacity {
		b = b[(samples-capacity)*2:]
		samples = capacity
	}
	p.ready.L.Lock()
	defer p.ready.L.Unlock()
	if p.closed {
		return
	}
	tail := (p.head + p.queued) % capacity
	for i := range samples {
		p.buf[tail] = float32(int16(binary.LittleEndian.Uint16(b[2*i:]))) / 32768
		tail++
		if tail == capacity {
			tail = 0
		}
	}
	p.queued += samples
	if p.queued > capacity {
		p.queued = capacity
		p.head = tail
	}
	p.ready.Signal()
}
func (p *pcmPlayer) Read(dst []float32) (int, error) {
	if len(dst) < p.channels {
		return 0, nil
	}
	p.ready.L.Lock()
	defer p.ready.L.Unlock()
	for !p.closed && p.queued == 0 {
		p.ready.Wait()
	}
	if p.closed {
		return 0, io.EOF
	}
	n := min(p.queued, len(dst)/p.channels*p.channels)
	if p.muted != nil && p.muted.Load() {
		clear(dst[:n])
	} else {
		a := copy(dst[:n], p.buf[p.head:])
		copy(dst[a:n], p.buf[:n-a])
	}
	p.queued -= n
	p.head = (p.head + n) % len(p.buf)
	return n, nil
}
func (p *pcmPlayer) close() {
	p.ready.L.Lock()
	if p.closed {
		p.ready.L.Unlock()
		return
	}
	p.closed = true
	p.ready.Broadcast()
	p.ready.L.Unlock()
	if p.output != nil {
		p.output.Close()
	}
}
