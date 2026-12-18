package media

import "bytes"

type Codec int

const (
	HEVC Codec = 100
	H264 Codec = 123
)

func (c Codec) String() string {
	if c == H264 {
		return "H.264"
	}
	return "HEVC"
}

type Unit struct {
	Codec           Codec
	SSRC, Timestamp uint32
	DON             uint16
	NALs, BandNALs  [][]byte
	BandSizes       []int
	Key             bool
}

func (u *Unit) AnnexB() []byte {
	n := len(u.NALs) * 4
	for _, part := range u.NALs {
		n += len(part)
	}
	out := make([]byte, 0, n)
	for _, part := range u.NALs {
		out = append(out, 0, 0, 0, 1)
		out = append(out, part...)
	}
	return out
}

type accessUnit struct {
	parts           [][]byte
	pending         []byte
	size            int
	don             uint16
	stamp           uint32
	broken, refresh bool
}
type Depacketizer struct {
	DONL            bool
	format          Codec
	stream          uint32
	expected        uint16
	active, restart bool
	frame           accessUnit
}

func (d *Depacketizer) SSRC() uint32           { return d.stream }
func (d *Depacketizer) Synced() bool           { return d.active }
func (d *Depacketizer) ResumesAtRefresh() bool { return d.restart && !d.active }
func (d *Depacketizer) Resync()                { d.active, d.restart = false, false; d.frame = accessUnit{} }
func (d *Depacketizer) Push(h RTPHeader, packet []byte) (*Unit, bool) {
	format := HEVC
	if h.PayloadType == byte(H264) {
		format = H264
	}
	if d.format != format || d.stream != h.SSRC {
		*d = Depacketizer{format: format, stream: h.SSRC, expected: h.Sequence, DONL: d.DONL}
	}
	distance := int16(h.Sequence - d.expected)
	if distance < 0 {
		return nil, false
	}
	d.expected = h.Sequence + 1
	a := &d.frame
	lost := a.stamp != h.Timestamp && (a.size > 0 || a.broken)
	if lost {
		*a = accessUnit{}
	}
	a.stamp = h.Timestamp
	a.refresh = a.refresh || h.Refresh
	if distance > 0 {
		d.restart = d.active || d.restart
		d.active = false
		a.broken = true
	}
	if !a.broken {
		a.broken = !a.append(format, d.DONL, packet)
	}
	if !h.Marker {
		return nil, lost
	}
	defer func() { *a = accessUnit{} }()
	if a.broken || a.pending != nil || len(a.parts) == 0 {
		return nil, true
	}
	u := &Unit{Codec: format, Timestamp: a.stamp, SSRC: h.SSRC, DON: a.don, NALs: a.parts}
	start := a.refresh && d.restart
	for _, n := range a.parts {
		if format == H264 {
			t := n[0] & 31
			u.Key = u.Key || t == 5
			start = start || t == 7
		} else {
			t := n[0] >> 1 & 63
			u.Key = u.Key || t >= 16 && t <= 23
			start = start || t >= 32 && t <= 34
		}
	}
	if u.Key || start {
		d.active = true
		d.restart = false
	}
	if !d.active {
		return nil, true
	}
	return u, false
}
func (a *accessUnit) add(n []byte, format Codec) {
	if format == H264 && bytes.Contains(n[:min(16, len(n))], []byte("avc1")) {
		if _, config, ok := bytes.Cut(n, []byte("avcC")); ok {
			if parts := parameters(config); len(parts) > 0 {
				a.parts = append(a.parts, parts...)
				return
			}
		}
	}
	a.parts = append(a.parts, n)
}
func (a *accessUnit) append(f Codec, donl bool, p []byte) bool {
	a.size += len(p)
	if len(p) == 0 || a.size > 32<<20 || len(a.parts) > 4096 {
		return false
	}
	header := 1
	kind, agg, frag := p[0]&31, byte(24), byte(28)
	if f == HEVC {
		if len(p) < 2 {
			return false
		}
		header = 2
		kind, agg, frag = p[0]>>1&63, 48, 49
	}
	body := p[header:]
	var flags byte
	if kind == frag {
		if len(body) == 0 {
			return false
		}
		flags, body = body[0], body[1:]
	}
	if f == HEVC && donl {
		if len(body) < 2 {
			return false
		}
		a.don = network.Uint16(body)
		body = body[2:]
	}
	switch kind {
	case agg:
		data := bytes.Clone(body)
		for len(data) > 0 {
			if len(data) < 2 || len(a.parts) >= 4096 {
				return false
			}
			end := 2 + int(network.Uint16(data))
			if end <= 2 || end > len(data) {
				return false
			}
			a.add(data[2:end:end], f)
			data = data[end:]
		}
	case frag:
		if flags&128 != 0 {
			if a.pending != nil {
				return false
			}
			a.pending = make([]byte, header, max(header+len(body), 2048))
			if f == HEVC {
				a.pending[0] = p[0]&129 | (flags&63)<<1
				a.pending[1] = p[1]
			} else {
				a.pending[0] = p[0]&224 | flags&31
			}
		}
		if a.pending == nil {
			return false
		}
		a.pending = append(a.pending, body...)
		if flags&64 != 0 {
			a.add(a.pending, f)
			a.pending = nil
		}
	default:
		n := make([]byte, header+len(body))
		copy(n, p[:header])
		copy(n[header:], body)
		a.add(n, f)
	}
	return true
}
func parameters(b []byte) [][]byte {
	if len(b) < 7 || b[0] != 1 {
		return nil
	}
	b = b[5:]
	var result [][]byte
	for _, mask := range []byte{31, 255} {
		if len(b) == 0 {
			return nil
		}
		count := b[0] & mask
		b = b[1:]
		for range count {
			if len(b) < 2 {
				return nil
			}
			limit := 2 + int(network.Uint16(b))
			if limit <= 2 || limit > len(b) {
				return nil
			}
			result = append(result, b[2:limit:limit])
			b = b[limit:]
		}
	}
	return result
}
