package ard

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"crypto/subtle"
	"errors"
	"io"
)

// Continuous CBC state belongs to a single direction. Reserve four bytes
// before the plaintext for the sequence number so the digest needs no copy.
const maxRecord = 65536 - aes.BlockSize
const overhead = 2 + sha1.Size

type records struct {
	mode    cipher.BlockMode
	index   uint32
	frame   []byte
	failure error
}

func (s *records) resize(n int) []byte {
	if cap(s.frame) < n+4 {
		s.frame = make([]byte, n+4)
	} else {
		s.frame = s.frame[:n+4]
	}
	return s.frame[4:]
}
func (s *records) check() [sha1.Size]byte {
	order.PutUint32(s.frame, s.index)
	s.index++
	return sha1.Sum(s.frame[:len(s.frame)-sha1.Size])
}

type Reader struct {
	records
	in        io.Reader
	remaining []byte
}
type Writer struct {
	records
	out io.Writer
}

func NewReader(r io.Reader, key, iv [16]byte) *Reader {
	return &Reader{in: r, records: records{mode: cipher.NewCBCDecrypter(block(key), iv[:])}}
}
func NewWriter(w io.Writer, key, iv [16]byte) *Writer {
	return &Writer{out: w, records: records{mode: cipher.NewCBCEncrypter(block(key), iv[:])}}
}
func (r *Reader) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	for len(r.remaining) == 0 {
		if r.failure != nil {
			return 0, r.failure
		}
		r.failure = r.unpack()
	}
	n := copy(dst, r.remaining)
	r.remaining = r.remaining[n:]
	return n, nil
}
func (r *Reader) unpack() error {
	var size [2]byte
	if _, err := io.ReadFull(r.in, size[:]); err != nil {
		return err
	}
	n := int(order.Uint16(size[:]))
	if n < overhead || n%aes.BlockSize != 0 {
		return errors.New("ARD: invalid encrypted record size")
	}
	p := r.resize(n)
	if _, err := io.ReadFull(r.in, p); err != nil {
		return err
	}
	r.mode.CryptBlocks(p, p)
	digest := r.check()
	if subtle.ConstantTimeCompare(p[n-sha1.Size:], digest[:]) != 1 {
		return errors.New("ARD: damaged record")
	}
	end := 2 + int(order.Uint16(p))
	if end > n-sha1.Size {
		return errors.New("ARD: truncated body")
	}
	r.remaining = p[2:end]
	return nil
}
func (w *Writer) Write(src []byte) (written int, err error) {
	for len(src) > 0 {
		k := min(maxRecord-overhead, len(src))
		if err = w.writeRecord(src[:k]); err != nil {
			return
		}
		written += k
		src = src[k:]
	}
	return
}
func (w *Writer) writeRecord(src []byte) error {
	if w.failure != nil {
		return w.failure
	}
	n := (len(src) + overhead + 15) / 16 * 16
	p := w.resize(n)
	order.PutUint16(p, uint16(len(src)))
	offset := 2 + copy(p[2:], src)
	clear(p[offset : n-sha1.Size])
	tag := w.check()
	copy(p[n-sha1.Size:], tag[:])
	w.mode.CryptBlocks(p, p)
	order.PutUint16(w.frame[2:], uint16(n))
	w.failure = send(w.out, w.frame[2:])
	return w.failure
}
