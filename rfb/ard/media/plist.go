package media

import "github.com/LeroChen/Tesser/internal/bplist"

// Apple binary property lists used in media negotiation are a flat
// dictionary. Parse by reference, bounding all objects to the object area.
type plistValue struct {
	Kind byte
	Int  uint64
	Data []byte
	Str  string
}
type plistEntry struct {
	Key string
	Val plistValue
}

func decodePlist(raw []byte) ([]plistEntry, error) {
	d, root, err := bplist.Open(raw)
	if err != nil {
		return nil, malformed
	}
	rw := d.RefSize()
	kind, refs, e := d.Lookup(root)
	if e != nil || kind != 13 {
		return nil, malformed
	}
	half := len(refs) / 2
	if half/rw > 256 {
		return nil, malformed
	}
	values := make([]plistEntry, 0, half/rw)
	for i := 0; i < half; i += rw {
		k, key, err := d.Lookup(bplist.Uint(refs[i : i+rw]))
		if err != nil || k != 5 {
			return nil, malformed
		}
		v, data, err := d.Lookup(bplist.Uint(refs[i+half : i+half+rw]))
		if err != nil {
			return nil, err
		}
		item := plistEntry{Key: string(key)}
		item.Val.Kind = v
		switch v {
		case 1:
			item.Val.Int = bplist.Uint(data)
		case 4:
			item.Val.Data = data
		case 5:
			item.Val.Str = string(data)
		}
		values = append(values, item)
	}
	return values, nil
}

type plistEncoder struct {
	buf     []byte
	offsets []uint16
}

func (p *plistEncoder) put(marker byte, b []byte) {
	p.offsets = append(p.offsets, uint16(len(p.buf)))
	n := len(b)
	switch {
	case marker == 16:
		p.buf = append(p.buf, 16)
	case n < 15:
		p.buf = append(p.buf, marker+byte(n))
	case n <= 255:
		p.buf = append(p.buf, marker+15, 16, byte(n))
	default:
		p.buf = network.AppendUint16(append(p.buf, marker+15, 17), uint16(n))
	}
	p.buf = append(p.buf, b...)
}
func (p *plistEncoder) finish() []byte {
	n := len(p.offsets)
	// Values and keys are emitted first, followed by the root object.
	links := make([]byte, n)
	for i := range links {
		links[i] = byte(i)
	}
	p.offsets = append(p.offsets, uint16(len(p.buf)))
	p.buf = append(p.buf, 0xd0+byte(n/2))
	p.buf = append(p.buf, links...)
	var trailer [32]byte
	trailer[6] = 2
	trailer[7] = 1
	for i, v := range []int{n + 1, n, len(p.buf)} {
		network.PutUint64(trailer[(i+1)*8:], uint64(v))
	}
	for _, v := range p.offsets {
		p.buf = network.AppendUint16(p.buf, v)
	}
	return append(p.buf, trailer[:]...)
}
