// Package bplist provides bounded, non-recursive access to Apple's
// binary plist object table. Callers determine which types are valid.
package bplist

import "errors"

var malformed = errors.New("invalid binary property list")

func Uint(b []byte) uint64 {
	var v uint64
	for _, part := range b {
		v = v*256 + uint64(part)
	}
	return v
}

type Table struct {
	raw, offsets []byte
	stride, ref  int
}

func (d Table) Lookup(index uint64) (byte, []byte, error) {
	if d.stride <= 0 || index >= uint64(len(d.offsets)/d.stride) {
		return 0, nil, malformed
	}
	i := int(index) * d.stride
	at := Uint(d.offsets[i : i+d.stride])
	if at < 8 || at >= uint64(len(d.raw)) {
		return 0, nil, malformed
	}
	code := d.raw[at]
	b := d.raw[at+1:]
	kind := code >> 4
	n := int(code & 15)
	if kind == 1 {
		if n > 3 {
			return 0, nil, malformed
		}
		n = 1 << n
	} else if n == 15 {
		if len(b) == 0 || b[0] < 16 || b[0] > 19 {
			return 0, nil, malformed
		}
		width := 1 << (b[0] - 16)
		if width >= len(b) {
			return 0, nil, malformed
		}
		size := Uint(b[1 : 1+width])
		if size > uint64(len(b)) {
			return 0, nil, malformed
		}
		n = int(size)
		b = b[1+width:]
	}
	if kind == 6 {
		n *= 2
	}
	if kind == 10 {
		n *= d.ref
	}
	if kind == 13 {
		n *= 2 * d.ref
	}
	if len(b) < n {
		return 0, nil, malformed
	}
	return kind, b[:n], nil
}
func Open(raw []byte) (Table, uint64, error) {
	if len(raw) < 41 || string(raw[:8]) != "bplist00" {
		return Table{}, 0, malformed
	}
	tail := raw[len(raw)-32:]
	ow, rw := int(tail[6]), int(tail[7])
	count, root, start := Uint(tail[8:16]), Uint(tail[16:24]), Uint(tail[24:])
	if ow < 1 || ow > 8 || rw < 1 || rw > 8 || count == 0 || root >= count || start < 8 || count > 4097 || start > uint64(len(raw)-32) || start+count*uint64(ow) > uint64(len(raw)-32) {
		return Table{}, 0, malformed
	}
	d := Table{raw[:start], raw[start : start+count*uint64(ow)], ow, rw}
	return d, root, nil
}
func (d Table) RefSize() int { return d.ref }
