package media

const reorderWait = 64

type orderedPacket struct {
	h       RTPHeader
	payload []byte
}
type reorder struct {
	Late, Missing uint64
	initialized   bool
	source        uint32
	head          uint16
	queued        map[uint16]orderedPacket
	pastTick      bool
	skipped       []uint16
}

func (r *reorder) push(h RTPHeader, body []byte) []orderedPacket {
	if !r.initialized || r.source != h.SSRC {
		r.initialized = true
		r.head = h.Sequence
		r.source = h.SSRC
		clear(r.queued)
		r.pastTick = false
		r.skipped = nil
	}
	dist := int16(h.Sequence - r.head)
	if dist < 0 {
		return nil
	}
	packet := orderedPacket{h, body}
	if dist == 0 {
		if len(r.queued) > 0 {
			r.Late++
		}
		r.head++
		return r.take([]orderedPacket{packet})
	}
	if r.queued == nil {
		r.queued = make(map[uint16]orderedPacket)
	}
	if _, duplicate := r.queued[h.Sequence]; !duplicate {
		r.queued[h.Sequence] = packet
	}
	if len(r.queued) > reorderWait {
		return r.skip()
	}
	return nil
}
func (r *reorder) take(batch []orderedPacket) []orderedPacket {
	r.pastTick = false
	for len(r.queued) > 0 {
		v, ok := r.queued[r.head]
		if !ok {
			break
		}
		batch = append(batch, v)
		delete(r.queued, r.head)
		r.head++
	}
	return batch
}
func (r *reorder) skip() []orderedPacket {
	if len(r.queued) == 0 {
		return nil
	}
	gap := uint16(32768)
	for seq := range r.queued {
		gap = min(gap, seq-r.head)
	}
	r.Missing += uint64(gap)
	for i := range min(gap, uint16(256)) {
		r.skipped = append(r.skipped, r.head+i)
	}
	r.head += gap
	return r.take(nil)
}
func (r *reorder) Expire() []orderedPacket {
	if len(r.queued) == 0 {
		return nil
	}
	if r.pastTick {
		return r.skip()
	}
	r.pastTick = true
	return nil
}
func (r *reorder) Gaps() []uint16 { result := r.skipped; r.skipped = nil; return result }
func (r *reorder) Waiting() int   { return len(r.queued) }
