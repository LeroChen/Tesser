package mf

import "bytes"

func baseProfile(c Codec) string { return [...]string{ProfileH264, ProfileHEVCMain, ProfileAV1}[c] }

// Inspect the SPS only through chroma_format_idc and bit_depth_luma.
// Parsing is capped independently of picture size.
func scan(format Codec, data []byte) (profile string, picture bool) {
	if format == AV1 {
		return "", len(data) > 0
	}
	for {
		_, next, ok := bytes.Cut(data, []byte{0, 0, 1})
		if !ok || len(next) == 0 {
			return
		}
		data = next[1:]
		if format == H264 {
			switch next[0] & 31 {
			case 1, 5:
				return profile, true
			case 7:
				if profile == "" {
					profile = avcProfile(next)
				}
			}
		} else {
			kind := (next[0] >> 1) & 63
			if kind < 32 {
				return profile, true
			}
			if kind == 33 && profile == "" {
				profile = hevcProfile(next)
			}
		}
	}
}

type prefix struct {
	b      []byte
	offset int
}

func readPrefix(data []byte) prefix {
	data = data[:min(len(data), 512)]
	return prefix{b: bytes.ReplaceAll(data, []byte{0, 0, 3}, []byte{0, 0})}
}
func (s *prefix) take(n int) uint32 {
	stop := s.offset + n
	var v uint32
	for s.offset < stop {
		if s.offset >= len(s.b)*8 {
			s.offset = stop
			return 0
		}
		v = v*2 + uint32(s.b[s.offset/8]>>(7-s.offset%8)&1)
		s.offset++
	}
	return v
}
func (s *prefix) exp() uint32 {
	for zeros := 0; zeros < 31; zeros++ {
		if s.take(1) == 1 {
			return uint32(1<<zeros) - 1 + s.take(zeros)
		}
	}
	return ^uint32(0)
}
func avcProfile(p []byte) string {
	if len(p) < 5 {
		return ProfileH264
	}
	switch p[1] {
	case 44, 83, 86, 100, 110, 118, 122, 128, 134, 135, 138, 139, 244:
		s := readPrefix(p)
		s.offset = 32
		s.exp()
		if s.exp() != 1 || s.exp() != 0 {
			return ProfileH264Ext
		}
	}
	return ProfileH264
}
func hevcProfile(p []byte) string {
	if len(p) < 4 {
		return "HEVC"
	}
	if id := p[3] & 31; id == 9 || id == 10 {
		return ProfileHEVCSCC
	}
	layers := int(p[2] >> 1 & 7)
	s := readPrefix(p)
	s.offset = 120
	if layers > 0 {
		mask := s.take(16)
		for range layers {
			if mask&0x8000 != 0 {
				s.offset += 88
			}
			if mask&0x4000 != 0 {
				s.offset += 8
			}
			mask <<= 2
		}
	}
	s.exp()
	color := s.exp()
	if color == 3 {
		s.offset++
	}
	s.exp()
	s.exp()
	if s.take(1) > 0 {
		for range 4 {
			s.exp()
		}
	}
	depth := s.exp()
	if color == 1 && depth == 0 {
		return ProfileHEVCMain
	}
	if color == 1 && depth == 2 {
		return ProfileHEVCMain10
	}
	if color == 3 && depth == 0 {
		return ProfileHEVCMain444
	}
	if color == 3 && depth == 2 {
		return ProfileHEVCMain10444
	}
	return "HEVC"
}
