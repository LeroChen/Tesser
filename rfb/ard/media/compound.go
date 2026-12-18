package media

import "slices"

// Each SSRC is independently decodable. Keep a stable ascending order
// for the lifetime of a layout, instead of sorting every decoded picture.
type compound struct {
	n          int
	donl       bool
	negotiated bool
	dep        *Depacketizer
	bands      map[uint32]*lane
	order      []uint32
	stamp      uint32
	count      int
}
type lane struct {
	parser Depacketizer
	ready  *Unit
}

func newCompound(n int) *compound { c := &compound{}; c.SetBandCount(n); return c }
func (c *compound) SetBandCount(n int) {
	n = min(16, max(n, 1))
	if c.n == n {
		return
	}
	*c = compound{n: n, donl: c.donl}
	if n > 1 {
		c.bands = make(map[uint32]*lane, n)
	}
}
func (c *compound) clearFrame() {
	for _, l := range c.bands {
		l.ready = nil
	}
	c.count = 0
}
func (c *compound) resync() {
	c.clearFrame()
	if c.dep != nil {
		c.dep.Resync()
	}
	for _, l := range c.bands {
		l.parser.Resync()
	}
}
func (c *compound) resumesAtRefresh() bool {
	if c.dep != nil {
		return c.dep.ResumesAtRefresh()
	}
	recovering := false
	for _, l := range c.bands {
		if l.parser.Synced() {
			continue
		}
		if !l.parser.ResumesAtRefresh() {
			return false
		}
		recovering = true
	}
	return recovering
}
func (c *compound) source(id uint32) *lane {
	if v := c.bands[id]; v != nil {
		return v
	}
	if len(c.order) == c.n {
		clear(c.bands)
		c.order = c.order[:0]
		c.count = 0
	}
	at, _ := slices.BinarySearch(c.order, id)
	c.order = slices.Insert(c.order, at, id)
	l := &lane{parser: Depacketizer{DONL: true}}
	c.bands[id] = l
	return l
}
func (c *compound) push(h RTPHeader, p []byte) (*Unit, bool) {
	if c.n == 1 {
		if c.dep == nil {
			c.dep = &Depacketizer{DONL: c.donl}
		}
		// A replacement SSRC following a one-screen resize is a new
		// reference chain, not evidence of an unannounced second tile.
		if prev := c.dep.SSRC(); c.negotiated || prev == 0 || prev == h.SSRC {
			return c.dep.Push(h, p)
		}
		c.SetBandCount(2)
	}
	l := c.source(h.SSRC)
	u, loss := l.parser.Push(h, p)
	if u == nil {
		if loss && l.parser.Synced() {
			c.clearFrame()
			return &Unit{Codec: HEVC, SSRC: c.order[0]}, true
		}
		return nil, false
	}
	missed := c.count != 0 && c.stamp != u.Timestamp
	if missed {
		c.clearFrame()
	}
	c.stamp = u.Timestamp
	if l.ready == nil {
		c.count++
	}
	l.ready = u
	if c.count != c.n {
		return nil, missed
	}
	frame := &Unit{Codec: u.Codec, Timestamp: c.stamp, SSRC: c.order[0], Key: true, BandSizes: make([]int, c.n)}
	total := 0
	for i, id := range c.order {
		part := c.bands[id].ready
		frame.BandSizes[i] = len(part.NALs)
		total += len(part.NALs)
		frame.Key = frame.Key && part.Key
		if part.DON > 0 && (frame.DON == 0 || part.DON < frame.DON) {
			frame.DON = part.DON
		}
	}
	frame.NALs = make([][]byte, 0, total)
	for _, id := range c.order {
		frame.NALs = append(frame.NALs, c.bands[id].ready.NALs...)
	}
	frame.BandNALs = frame.NALs
	c.clearFrame()
	return frame, false
}
