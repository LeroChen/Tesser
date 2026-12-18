package media

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
)

var malformed = errors.New("invalid media description")

type pb []byte

func (p *pb) uint(tag, v uint64) { *p = binary.AppendUvarint(binary.AppendUvarint(*p, 8*tag), v) }
func (p *pb) bytes(tag uint64, v []byte) {
	*p = binary.AppendUvarint(*p, tag*8+2)
	*p = append(binary.AppendUvarint(*p, uint64(len(v))), v...)
}
func (p *pb) list(first uint64, values ...uint64) {
	for i, v := range values {
		p.uint(first+uint64(i), v)
	}
}

type field struct {
	Num, Value uint64
	Wire       byte
	Bytes      []byte
}

func decodePB(src []byte) ([]field, error) {
	input := bytes.NewReader(src)
	var out []field
	for input.Len() > 0 {
		tag, err := binary.ReadUvarint(input)
		if err != nil || tag < 8 || tag>>3 >= 1<<29 || len(out) >= 8192 {
			return nil, malformed
		}
		f := field{Num: tag / 8, Wire: byte(tag % 8)}
		var size uint64
		switch f.Wire {
		case 0:
			f.Value, err = binary.ReadUvarint(input)
		case 1:
			size = 8
		case 2:
			size, err = binary.ReadUvarint(input)
		case 5:
			size = 4
		default:
			return nil, malformed
		}
		if err != nil || size > uint64(input.Len()) {
			return nil, malformed
		}
		pos := len(src) - input.Len()
		if f.Wire == 2 {
			f.Bytes = src[pos : pos+int(size)]
		}
		if size > 0 {
			input.Seek(int64(size), io.SeekCurrent)
		}
		out = append(out, f)
	}
	return out, nil
}
func scalar(fields []field, id uint64) uint32 {
	for _, v := range fields {
		if v.Num == id && v.Wire == 0 {
			return uint32(v.Value)
		}
	}
	return 0
}
func nested(fields []field, id uint64) ([]field, error) {
	for _, v := range fields {
		if v.Num == id && v.Wire == 2 {
			return decodePB(v.Bytes)
		}
	}
	return nil, malformed
}
func deflate(p []byte) []byte {
	var compressed bytes.Buffer
	z := zlib.NewWriter(&compressed)
	_, _ = z.Write(p)
	_ = z.Close()
	return compressed.Bytes()
}
func inflate(p []byte) ([]byte, error) {
	d, e := zlib.NewReader(bytes.NewReader(p))
	if e != nil {
		return nil, e
	}
	defer d.Close()
	const max = 4 << 20
	raw, e := io.ReadAll(&io.LimitedReader{R: d, N: max + 1})
	if len(raw) > max {
		return nil, malformed
	}
	return raw, e
}
