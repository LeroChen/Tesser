package media

import (
	"bytes"
	"errors"
	"time"
)

const (
	AudioPayloadType    = 101
	AudioSampleRate     = 48000
	AudioChannels       = 2
	AudioUnitInterval   = 10 * time.Millisecond
	AudioFramesPerUnit  = AudioSampleRate / 100
	AudioSamplesPerUnit = AudioFramesPerUnit * AudioChannels
)

var (
	ErrAudioPayload = errors.New("unexpected AAC payload type")
	ErrNoAUHeader   = errors.New("missing AAC bytes")
	ErrBadAUHeader  = errors.New("invalid AU layout")
	ErrTruncatedAU  = errors.New("incomplete AU headers")
	ErrAUSizeSum    = errors.New("inconsistent AU lengths")
)

type AudioUnit struct {
	Sequence  uint16
	Timestamp uint32
	Data      []byte
}
type AudioDepacketizer struct {
	source uint32
	framed bool
}

func (d *AudioDepacketizer) Push(header RTPHeader, packet []byte) (*AudioUnit, error) {
	if header.PayloadType != AudioPayloadType {
		return nil, ErrAudioPayload
	}
	if len(packet) == 0 {
		return nil, ErrNoAUHeader
	}
	if d.source != header.SSRC {
		d.source = header.SSRC
		d.framed = false
	}
	if len(packet) >= 2 {
		start, e := audioOffset(packet)
		if e == nil {
			d.framed = true
			packet = packet[start:]
		} else if d.framed || start < 0 {
			return nil, e
		}
	}
	return &AudioUnit{header.Sequence, header.Timestamp, bytes.Clone(packet)}, nil
}

// A 16-bit entry is a 13-bit size and three index bits. AAC access units
// are contiguous, so validating the total replaces per-unit allocations.
func audioOffset(p []byte) (int, error) {
	bits := int(network.Uint16(p))
	if bits == 0 || bits%16 != 0 {
		return 0, ErrBadAUHeader
	}
	skip := 2 + bits/8
	if skip > len(p) {
		return 0, ErrTruncatedAU
	}
	if skip == len(p) {
		return 0, ErrAUSizeSum
	}
	remaining := len(p) - skip
	for i := 2; i < skip; i += 2 {
		n := int(network.Uint16(p[i:]) >> 3)
		if n == 0 {
			return -1, ErrAUSizeSum
		}
		remaining -= n
	}
	if remaining != 0 {
		return 0, ErrAUSizeSum
	}
	return skip, nil
}
