// Package media carries authenticated Apple video and audio datagrams.
package media

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"hash"
)

const (
	controlLabel = 3
	TagLen       = 10
	replayWindow = 1024
)

var network = binary.BigEndian
var (
	ErrNotRTP = errors.New("invalid RTP envelope")
	ErrRTCP   = errors.New("RTCP control packet")
	ErrForged = errors.New("SRTP authentication failed")
	ErrStale  = errors.New("outside SRTP receive window")
)

type MasterKey [46]byte
type sessionKeys struct {
	block cipher.Block
	salt  [14]byte
	auth  hash.Hash
}

func deriveKey(key, salt []byte, purpose byte, length int) []byte {
	prf, e := aes.NewCipher(key)
	if e != nil {
		panic(e)
	}
	var counter [aes.BlockSize]byte
	copy(counter[:], salt)
	counter[7] ^= purpose
	result := make([]byte, (length+15)&^15)
	for offset := 0; offset < length; offset += 16 {
		network.PutUint16(counter[14:], uint16(offset/16))
		prf.Encrypt(result[offset:], counter[:])
	}
	return result[:length]
}
func newSessionKeys(material *MasterKey, start byte) *sessionKeys {
	subkey := func(label byte, size int) []byte { return deriveKey(material[:32], material[32:], start+label, size) }
	c, _ := aes.NewCipher(subkey(0, 32))
	return &sessionKeys{block: c, salt: [14]byte(subkey(2, 14)), auth: hmac.New(sha1.New, subkey(1, 20))}
}
func (k *sessionKeys) xor(id uint32, number uint64, body []byte) {
	var counter [16]byte
	copy(counter[:], k.salt[:])
	network.PutUint32(counter[4:], network.Uint32(counter[4:])^id)
	network.PutUint64(counter[8:], network.Uint64(counter[8:])^(number<<16))
	cipher.NewCTR(k.block, counter[:]).XORKeyStream(body, body)
}
func (k *sessionKeys) tag(chunks ...[]byte) []byte {
	k.auth.Reset()
	for _, chunk := range chunks {
		k.auth.Write(chunk)
	}
	var tag [sha1.Size]byte
	return k.auth.Sum(tag[:0])[:TagLen]
}

// Track exact packet numbers in a fixed ring. Reordering and sequence
// wrap never require clearing a range of bits on the receive hot path.
type history struct {
	roc     uint32
	lastSeq uint16
	slots   [replayWindow]uint64
}
type SRTPReceiver struct {
	keys   *sessionKeys
	states map[uint32]*history
}

func NewSRTPReceiver(m *MasterKey) *SRTPReceiver {
	return &SRTPReceiver{newSessionKeys(m, 0), make(map[uint32]*history, 2)}
}
func (s *history) packet(seq uint16) (uint64, bool) {
	if s == nil {
		return uint64(seq), true
	}
	highest := int64(s.roc)*65536 + int64(s.lastSeq)
	distance := int64(seq) - int64(s.lastSeq)
	if distance > 32768 {
		distance -= 65536
	} else if distance < -32768 {
		distance += 65536
	}
	n := highest + distance
	return uint64(n), n >= 0 && n < 1<<48
}
func (r *SRTPReceiver) Unprotect(p []byte) (RTPHeader, error) {
	h, e := parseRTP(p, TagLen)
	if e != nil {
		return h, e
	}
	state := r.states[h.SSRC]
	id, valid := state.packet(h.Sequence)
	if !valid {
		return h, ErrStale
	}
	authEnd := h.Payload[1]
	var high [4]byte
	network.PutUint32(high[:], uint32(id>>16))
	if !hmac.Equal(r.keys.tag(p[:authEnd], high[:]), p[authEnd:]) {
		return h, ErrForged
	}
	// Never allocate per-SSRC memory before verifying a packet.
	if state == nil {
		if len(r.states) >= 64 {
			return h, ErrStale
		}
		state = &history{}
		r.states[h.SSRC] = state
	}
	last := uint64(state.roc)<<16 | uint64(state.lastSeq)
	slot := &state.slots[id%replayWindow]
	if *slot == id+1 || last >= id+replayWindow {
		return h, ErrStale
	}
	*slot = id + 1
	if id >= last {
		state.roc, state.lastSeq = uint32(id>>16), uint16(id)
	}
	start := h.Payload[0]
	r.keys.xor(h.SSRC, id, p[start:authEnd])
	if p[0]&32 != 0 && start < authEnd {
		tail := int(p[authEnd-1])
		if tail <= authEnd-start {
			h.Payload[1] -= tail
		}
	}
	return h, nil
}

type SRTCPSender struct {
	keys  *sessionKeys
	index uint32
}
type SRTCPReceiver struct {
	keys *sessionKeys
	seen map[uint32]uint32
}

func NewSRTCPSender(m *MasterKey) *SRTCPSender {
	return &SRTCPSender{keys: newSessionKeys(m, controlLabel)}
}
func NewSRTCPReceiver(m *MasterKey) *SRTCPReceiver {
	return &SRTCPReceiver{newSessionKeys(m, controlLabel), make(map[uint32]uint32)}
}
func (s *SRTCPSender) Protect(plain []byte) []byte {
	if len(plain) < 8 || s.index >= 1<<31 {
		return nil
	}
	n := len(plain)
	msg := make([]byte, n+4+TagLen)
	copy(msg, plain)
	s.keys.xor(network.Uint32(msg[4:]), uint64(s.index), msg[8:n])
	network.PutUint32(msg[n:], s.index|1<<31)
	copy(msg[n+4:], s.keys.tag(msg[:n+4]))
	s.index++
	return msg
}
func (r *SRTCPReceiver) Authenticate(p []byte) error {
	n := len(p) - TagLen
	if n < 12 || p[0]>>6 != 2 {
		return ErrNotRTP
	}
	if !hmac.Equal(p[n:], r.keys.tag(p[:n])) {
		return ErrForged
	}
	id := network.Uint32(p[4:])
	index := network.Uint32(p[n-4:]) & 0x7fffffff
	if old, ok := r.seen[id]; ok && old >= index {
		return ErrStale
	}
	r.seen[id] = index
	return nil
}
func (r *SRTCPReceiver) open(packet []byte) ([]byte, error) {
	if e := r.Authenticate(packet); e != nil {
		return nil, e
	}
	end := len(packet) - TagLen - 4
	trailer := network.Uint32(packet[end:])
	if trailer>>31 != 0 {
		r.keys.xor(network.Uint32(packet[4:]), uint64(trailer&0x7fffffff), packet[8:end])
	}
	return packet[:end], nil
}
