package media

import "time"

type sequence struct {
	order    reorder
	requests nackState
	seen     bool
	last     uint16
}
type playback struct {
	*Stream
	flow             *rateControl
	report           *RateFeedback
	lanes            map[uint32]*sequence
	bands            *compound
	target           uint32
	repair, soft     bool
	asked, firstLoss time.Time
	tries            int
	intra            byte
}

func (v *playback) notify(b []byte, n *uint64) { v.send(&v.picture, b, n) }
func (v *playback) accept(h RTPHeader, p []byte) {
	now := time.Now()
	l := v.lanes[h.SSRC]
	if l == nil {
		if len(v.lanes) >= 16 {
			clear(v.lanes)
		}
		l = &sequence{}
		v.lanes[h.SSRC] = l
	}
	v.target = h.SSRC
	v.report.Received(h.SSRC, h.Timestamp, now)
	v.trackFrame(h)
	if !l.seen || int16(h.Sequence-l.last) > 0 {
		if l.seen && h.Sequence != l.last+1 && h.Sequence-l.last <= 256 {
			l.requests.add(now, seqRange(l.last+1, h.Sequence))
		}
		l.last, l.seen = h.Sequence, true
	}
	l.requests.arrived(h.Sequence)
	before := l.order.Late
	v.consume(l.order.push(h, p))
	if l.order.Late != before {
		v.mu.Lock()
		v.stats.Late++
		v.mu.Unlock()
	}
}
func (v *playback) consume(packets []orderedPacket) {
	for _, pkt := range packets {
		if n := v.tiles.Load(); n > 0 {
			v.bands.SetBandCount(int(n))
			v.bands.negotiated = true
		}
		u, bad := v.bands.push(pkt.h, pkt.payload)
		if bad {
			v.report.Lost()
			v.frameMisses(1)
			if v.firstLoss.IsZero() {
				v.firstLoss = time.Now()
			}
			v.mu.Lock()
			v.stats.Lost++
			v.mu.Unlock()
			v.repair, v.soft = true, v.bands.resumesAtRefresh()
			continue
		}
		if u == nil {
			continue
		}
		v.tries = 0
		v.repair = false
		v.mu.Lock()
		m := &v.stats
		m.Units++
		if u.Key {
			m.Keys++
			m.SinceKey = 0
			for _, part := range u.NALs {
				m.KeyBytes += uint64(len(part))
			}
			if !v.firstLoss.IsZero() {
				m.Recoveries++
				m.RecoveryMs = time.Since(v.firstLoss).Milliseconds()
				v.firstLoss = time.Time{}
			}
		} else {
			m.SinceKey++
			if v.config.GOP > 0 && m.SinceKey >= v.config.GOP {
				m.SinceKey = 0
				v.RequestKeyframe()
			}
		}
		v.mu.Unlock()
		if v.config.OnUnit != nil {
			v.config.OnUnit(u)
		}
		v.notify(PictureAck(v.picture.id, u.Timestamp), &v.stats.Acks)
	}
}
func (v *playback) poll(at time.Time) {
	var count uint64
	for id, l := range v.lanes {
		v.consume(l.order.Expire())
		v.report.NoteReorder(l.order.Waiting())
		l.requests.add(at, l.order.Gaps())
		if lost := l.requests.send(at); len(lost) > 0 {
			v.notify(NACK(v.picture.id, id, lost), &v.stats.NACK)
		}
		count += l.order.Missing
	}
	v.flow.setDecodeCap(int(v.cap.Load()))
	v.mu.Lock()
	v.stats.Missing = count
	rate := v.flow.step(at, v.stats.Video.Bytes, count, v.report.Delay())
	v.stats.TargetKbps = rate
	v.mu.Unlock()
	v.report.SetBandwidth(rate)
	if msg := v.report.Report(v.picture.id, at); msg != nil {
		v.notify(msg, &v.stats.RCTL)
	}
}
func (v *playback) recover(now time.Time) {
	if v.target == 0 || now.Sub(v.asked) < 500*time.Millisecond {
		return
	}
	v.asked = now
	v.tries++
	id := v.picture.id
	if d := v.takeDamage(); d != nil && d.total <= 255 && d.lost <= 255 {
		v.notify(FrameLoss(id, v.target, FrameLossInfo{d.ts, d.seq, byte(d.total), byte(d.lost)}), &v.stats.FrameLossSent)
	}
	if v.tries%4 == 0 {
		v.notify(FIR(id, v.target, v.intra), &v.stats.FIRSent)
		v.intra++
	}
	size := v.layout.Load()
	if v.soft && size != 0 {
		v.notify(Refresh(id, v.target, uint16(size>>16), uint16(size)), &v.stats.Refresh)
	} else {
		v.notify(PLI(id, v.target), &v.stats.PLI)
	}
}

type frameDamage struct {
	ts               uint32
	seq, total, lost uint16
}

func (s *Stream) trackFrame(h RTPHeader) {
	if !h.HasFrameExt {
		return
	}
	if s.current.total > 0 && s.current.seq == h.FrameSeq && s.current.ts == h.Timestamp {
		return
	}
	if s.current.lost != 0 && s.previous.lost == 0 {
		s.previous = s.current
	}
	s.current = frameDamage{h.Timestamp, h.FrameSeq, h.FramePackets, 0}
}
func (s *Stream) frameMisses(n int) { s.current.lost += uint16(n) }
func (s *Stream) takeDamage() *frameDamage {
	if s.previous.lost == 0 {
		return nil
	}
	old := s.previous
	s.previous = frameDamage{}
	return &old
}

type retry struct {
	deadline, due time.Time
	remaining     int
}
type nackState struct{ waiting map[uint16]retry }

func (n *nackState) add(at time.Time, ids []uint16) {
	if len(ids) == 0 {
		return
	}
	if n.waiting == nil {
		n.waiting = make(map[uint16]retry)
	}
	for _, id := range ids {
		if len(n.waiting) >= 256 {
			break
		}
		if _, ok := n.waiting[id]; !ok {
			n.waiting[id] = retry{at.Add(2 * time.Second), at.Add(25 * time.Millisecond), 3}
		}
	}
}
func (n *nackState) send(at time.Time) (out []uint16) {
	for id, v := range n.waiting {
		if at.After(v.deadline) || v.remaining == 0 {
			delete(n.waiting, id)
			continue
		}
		if at.Before(v.due) {
			continue
		}
		out = append(out, id)
		v.remaining--
		v.due = at.Add(200 * time.Millisecond)
		n.waiting[id] = v
	}
	return
}
func (n *nackState) arrived(id uint16) { delete(n.waiting, id) }
func seqRange(start, end uint16) []uint16 {
	if start == end {
		return nil
	}
	ids := make([]uint16, end-start)
	for i := range ids {
		ids[i] = start + uint16(i)
	}
	return ids
}
