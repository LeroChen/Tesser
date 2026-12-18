package media

import "time"

// RFC 3550 compound packet lengths are word counts, excluding the first word.
func report(kind, format byte, source uint32, fields ...uint32) []byte {
	b := make([]byte, 8+4*len(fields))
	b[0], b[1] = 128|format, kind
	network.PutUint16(b[2:], uint16(len(fields)+1))
	network.PutUint32(b[4:], source)
	for i, value := range fields {
		network.PutUint32(b[8+i*4:], value)
	}
	return b
}
func ReceiverReport(id uint32) []byte   { return report(201, 0, id) }
func PictureAck(id, tick uint32) []byte { return report(204, 0, id, 5, tick) }
func Refresh(id, target uint32, width, height uint16) []byte {
	return report(206, 2, id, target, uint32(width)<<16|uint32(height))
}
func PLI(id, target uint32) []byte { return report(206, 1, id, target) }
func FIR(id, target uint32, index uint8) []byte {
	return report(206, 4, id, 0, target, uint32(index)<<24)
}

type FrameLossInfo struct {
	FrameRTPTimestamp      uint32
	FrameSeq               uint16
	PacketCount, LostCount uint8
}

func FrameLoss(id, target uint32, damage FrameLossInfo) []byte {
	stats := uint32(damage.FrameSeq)<<16 | uint32(damage.PacketCount)<<8 | uint32(damage.LostCount)
	return report(206, 15, id, target, 6, damage.FrameRTPTimestamp, stats)
}
func NACK(id, target uint32, lost []uint16) []byte {
	words := make([]uint32, len(lost)+1)
	words[0] = target
	missing := make(map[uint16]struct{}, len(lost))
	for _, v := range lost {
		missing[v] = struct{}{}
	}
	for i, seq := range lost {
		word := uint32(seq) << 16
		for j := uint16(1); j <= 16; j++ {
			if _, yes := missing[seq+j]; yes {
				word |= 1 << (j - 1)
			}
		}
		words[1+i] = word
	}
	b := report(205, 1, id, words...)
	// The Apple feedback extension counts NACK entries here.
	network.PutUint16(b[2:], uint16(len(lost)))
	return b
}
func ParseSenderReport(data []byte) (source, sec, frac, timestamp uint32, ok bool) {
	for len(data) >= 4 && data[0]>>6 == 2 {
		end := 4 * (1 + int(network.Uint16(data[2:])))
		if len(data) < end {
			break
		}
		if data[1] == 200 && end >= 28 {
			for i, p := range []*uint32{&source, &sec, &frac, &timestamp} {
				*p = network.Uint32(data[4+4*i:])
			}
			ok = true
			return
		}
		data = data[end:]
	}
	return
}

type ReportBlock struct {
	SSRC                                             uint32
	FractionLost                                     byte
	CumulativeLost, ExtHighestSeq, Jitter, LSR, DLSR uint32
}

func ReceiverReportWithBlocks(id uint32, items []ReportBlock) []byte {
	items = items[:min(31, len(items))]
	words := make([]uint32, 0, len(items)*6)
	for _, item := range items {
		words = append(words, item.SSRC, uint32(item.FractionLost)<<24|item.CumulativeLost&0xffffff, item.ExtHighestSeq, item.Jitter, item.LSR, item.DLSR)
	}
	return report(201, byte(len(items)), id, words...)
}

const defaultBandwidth = 60000

type sampleTime struct {
	code uint32
	when time.Time
}
type RateFeedback struct {
	epoch                time.Time
	source, good, bad    uint32
	reports              map[uint32]sampleTime
	latest, origin       sampleTime
	fast, base           float64
	elapsed              uint64
	previous             uint32
	target, buffer, peak int
}

func NewRateFeedback(at time.Time) *RateFeedback {
	return &RateFeedback{epoch: at, target: defaultBandwidth, reports: make(map[uint32]sampleTime)}
}
func (f *RateFeedback) LastSR(id, stamp uint32, at time.Time) {
	if f.reports == nil {
		f.reports = make(map[uint32]sampleTime)
	}
	f.reports[id] = sampleTime{stamp, at}
}
func (f *RateFeedback) ReportBlock(id uint32, at time.Time) ReportBlock {
	b := ReportBlock{SSRC: id, CumulativeLost: min(f.bad, 0x7fffff)}
	if f.bad > 0 {
		b.FractionLost = uint8(min(255, 256*uint64(f.bad)/(uint64(f.bad)+uint64(f.good))))
	}
	if sr, ok := f.reports[id]; ok {
		b.LSR = sr.code
		b.DLSR = uint32(min(4294967295, max(0, at.Sub(sr.when).Seconds()*65536)))
	}
	return b
}
func (f *RateFeedback) Lost()                 { f.bad++ }
func (f *RateFeedback) SetBandwidth(kbps int) { f.target = min(65535, max(kbps, 1)) }
func (f *RateFeedback) SetQueueTarget(ms int) { f.buffer = min(255, max(0, ms/20)) }
func (f *RateFeedback) QueueTargetMs() int    { return 20 * f.buffer }
func (f *RateFeedback) NoteReorder(depth int) { f.peak = max(depth, f.peak) }
func (f *RateFeedback) ReorderPeak() int      { return f.peak }
func (f *RateFeedback) ResetReorderPeak()     { f.peak = 0 }
func (f *RateFeedback) Delay() float64        { return max(0, f.fast-f.base) }
func (f *RateFeedback) Received(id, ts uint32, now time.Time) {
	f.latest = sampleTime{ts, now}
	if f.source != id || f.good == 0 {
		f.source, f.good, f.bad = id, 0, 0
		f.restart()
	}
	f.good++
	step := int32(ts - f.previous)
	if step <= 0 {
		return
	}
	f.previous = ts
	f.elapsed += uint64(step)
	delay := now.Sub(f.origin.when).Seconds() - float64(f.elapsed)/videoClockRate
	if delay > f.fast+30 || delay < f.base-30 {
		f.restart()
		return
	}
	f.fast += (delay - f.fast) * .1
	f.base = min(f.fast, f.base+(delay-f.base)*.0001)
}
func (f *RateFeedback) restart() {
	f.origin = f.latest
	f.previous = f.latest.code
	f.elapsed = 0
	f.fast, f.base = 0, 0
}
func (f *RateFeedback) Report(id uint32, now time.Time) []byte {
	if f.good == 0 {
		return nil
	}
	b := report(204, 0, id, 0x5243544c, 0x85000004|uint32(f.buffer)<<16, f.latest.code<<8&0xffff0000, 0, 0, 0)
	bw := f.target
	if bw == 0 {
		bw = defaultBandwidth
	}
	counters := [5]uint16{uint16(min(65535, max(0, now.Sub(f.latest.when).Milliseconds()))), uint16(int64(now.Sub(f.epoch).Seconds() * 1024)), uint16(min(65535, f.Delay()*8192)), uint16(f.good % 4096), uint16(bw)}
	for i, n := range counters {
		network.PutUint16(b[22+i*2:], n)
	}
	return b
}
