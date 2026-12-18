package media

import "encoding/binary"

type RTPHeader struct {
	PayloadType            byte
	Marker                 bool
	Sequence               uint16
	Timestamp, SSRC        uint32
	Refresh                bool
	FrameSeq, FramePackets uint16
	HasFrameExt            bool
	LTRTimestamp           uint32
	HasLTR                 bool
	Payload                [2]int
}

func parseRTP(p []byte, auth int) (h RTPHeader, err error) {
	end := len(p) - auth
	if auth < 0 || end < 12 || p[0]&192 != 128 {
		return h, ErrNotRTP
	}
	if p[1]&248 == 200 {
		return h, ErrRTCP
	}
	offset := 12 + int(p[0]&15)*4
	if offset > end {
		return h, ErrNotRTP
	}
	h.PayloadType = p[1] & 127
	h.Marker = p[1] >= 128
	h.Sequence = network.Uint16(p[2:])
	h.Timestamp = network.Uint32(p[4:])
	h.SSRC = network.Uint32(p[8:])
	if p[0]&16 != 0 {
		if offset+4 > end {
			return h, ErrNotRTP
		}
		header := p[offset : offset+4]
		offset += 4
		stop := offset + 4*int(network.Uint16(header[2:]))
		if stop > end {
			return h, ErrNotRTP
		}
		if err := h.extension(network.Uint16(header), p[offset:stop]); err != nil {
			return h, err
		}
		offset = stop
	}
	h.Payload = [2]int{offset, end}
	return h, nil
}
func (h *RTPHeader) extension(profile uint16, body []byte) error {
	h.Refresh = profile&0xffef == 0x9321
	version := profile >> 14
	if h.Refresh || version == 0 {
		return nil
	}
	if profile&2 != 0 {
		if len(body) < 4 {
			return ErrNotRTP
		}
		h.HasLTR = true
		h.LTRTimestamp = binary.LittleEndian.Uint32(body)
		body = body[4:]
	}
	if profile&1 != 0 && version == 2 {
		if len(body) < 4 {
			return ErrNotRTP
		}
		h.FramePackets = network.Uint16(body)
		h.FrameSeq = network.Uint16(body[2:])
		h.HasFrameExt = true
	}
	return nil
}
