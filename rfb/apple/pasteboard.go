// Package apple encodes and decodes the Mac screen sharing pasteboard.
package apple

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
	"net/url"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	PackedScrapMessageType = 31
	PackedScrapHeaderSize  = 16
	MaxHTML                = 4 << 20
	MaximumClipboardSize   = 100 << 20
	textFlavor             = "public.utf8-plain-text"
)

var be = binary.BigEndian
var ErrTooLarge = errors.New("pasteboard limit exceeded")
var errArchive = errors.New("invalid pasteboard item")

type Selection struct {
	Text       string
	HTML       string
	PNG        []byte
	Paths      []string
	FileHint   bool
	FinderIcon bool
}

func RequestMessage(id uint32) []byte { return be.AppendUint32([]byte{11, 0, 0, 0}, id) }
func AutoPasteboardMessage(on bool) []byte {
	mode := uint32(2)
	if on {
		mode = 1
	}
	return be.AppendUint64(nil, 21<<56|uint64(mode)<<32)
}

func EncodePackedText(value string) ([]byte, error) {
	if len(value) > MaximumClipboardSize-64 {
		return nil, ErrTooLarge
	}
	return Pack(textFlavor, []byte(value))
}

type flavor struct {
	kind string
	data []byte
}

func Pack(kind string, data []byte) ([]byte, error) {
	return encodeItem(flavor{kind, data})
}

// PackHTML carries both representations of one item. Rich editors can
// choose HTML while Terminal and other plain fields get ordinary text.
func PackHTML(plain, markup string) ([]byte, error) {
	if len(markup) > MaxHTML {
		return nil, ErrTooLarge
	}
	if markup == "" || !utf8.ValidString(markup) || strings.IndexByte(markup, 0) >= 0 {
		return nil, errArchive
	}
	html := flavor{"public.html", []byte(markup)}
	if plain == "" {
		return encodeItem(html)
	}
	return encodeItem(html, flavor{textFlavor, []byte(plain)})
}

func encodeItem(flavors ...flavor) ([]byte, error) {
	size := 4
	level := zlib.BestSpeed
	for _, f := range flavors {
		size += 16 + len(f.kind) + len(f.data)
		if len(f.kind) > 1024 || size > MaximumClipboardSize {
			return nil, ErrTooLarge
		}
		if f.kind == "public.png" {
			level = zlib.NoCompression
		}
	}
	var packet bytes.Buffer
	packet.Write(make([]byte, PackedScrapHeaderSize))
	enc, err := zlib.NewWriterLevel(&packet, level)
	if err != nil {
		return nil, err
	}
	var prefix [4]byte
	be.PutUint32(prefix[:], uint32(len(flavors)))
	if _, err = enc.Write(prefix[:]); err != nil {
		return nil, err
	}
	for _, f := range flavors {
		header := make([]byte, 16+len(f.kind))
		be.PutUint32(header, uint32(len(f.kind)))
		copy(header[4:], f.kind)
		be.PutUint32(header[len(header)-4:], uint32(len(f.data)))
		if _, err = enc.Write(header); err != nil {
			return nil, err
		}
		if _, err = enc.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err = enc.Flush(); err != nil {
		return nil, err
	}
	b := packet.Bytes()
	if len(b)-PackedScrapHeaderSize > MaximumClipboardSize {
		return nil, ErrTooLarge
	}
	b[0] = PackedScrapMessageType
	be.PutUint32(b[8:], uint32(size))
	be.PutUint32(b[12:], uint32(len(b)-PackedScrapHeaderSize))
	return b, nil
}

func DecodePackedText(b []byte, size int) (string, error) {
	if len(b) == 0 || len(b) > MaximumClipboardSize || size <= 0 {
		return "", errArchive
	}
	s, err := ReadSelection(bytes.NewReader(b), size, MaximumClipboardSize, 0)
	return s.Text, err
}

func ScrapText(b []byte) (string, error) {
	s, err := unpack(bytes.NewReader(b), len(b), MaximumClipboardSize, 0)
	return s.Text, err
}

func ReadSelection(in io.Reader, size, textLimit, imageLimit int) (Selection, error) {
	if size < 0 || size > MaximumClipboardSize {
		return Selection{}, ErrTooLarge
	}
	if size == 0 {
		return Selection{}, nil
	}
	z, err := zlib.NewReader(in)
	if err != nil {
		return Selection{}, err
	}
	defer z.Close()
	result, err := unpack(z, size, textLimit, imageLimit)
	if err != nil {
		return Selection{}, err
	}
	var extra [1]byte
	n, err := z.Read(extra[:])
	if n != 0 || (err != io.EOF && err != io.ErrUnexpectedEOF) {
		return Selection{}, errArchive
	}
	return result, nil
}

type decoder struct {
	io.LimitedReader
	err error
}

func (d *decoder) number() int {
	if d.err != nil {
		return 0
	}
	var buf [4]byte
	_, d.err = io.ReadFull(&d.LimitedReader, buf[:])
	return int(be.Uint32(buf[:]))
}
func (d *decoder) take(size int) []byte {
	if d.err != nil {
		return nil
	}
	if size < 0 || int64(size) > d.N {
		d.err = errArchive
		return nil
	}
	b := make([]byte, size)
	_, d.err = io.ReadFull(&d.LimitedReader, b)
	return b
}
func (d *decoder) label() string {
	n := d.number()
	if n > 1024 {
		d.err = errArchive
		return ""
	}
	return string(d.take(n))
}
func (d *decoder) skip(n int) {
	if d.err != nil {
		return
	}
	_, d.err = io.CopyN(io.Discard, &d.LimitedReader, int64(n))
}

func unpack(src io.Reader, size, textLimit, imageLimit int) (Selection, error) {
	var result Selection
	d := decoder{LimitedReader: io.LimitedReader{R: src, N: int64(size)}}
	var names strings.Builder
	seen := make(map[string]bool)
	addFile := func(p string) error {
		if !seen[p] {
			if len(seen) >= 4096 {
				return ErrTooLarge
			}
			seen[p] = true
			result.Paths = append(result.Paths, p)
		}
		return nil
	}
	for item := 0; d.N > 0 && d.err == nil; item++ {
		count := d.number()
		if count > 4096 || item >= 4096 {
			return Selection{}, ErrTooLarge
		}
		var file string
		var title string
		var icon bool
		for i := 0; i < count && d.err == nil; i++ {
			kind := d.label()
			d.number()
			tags := d.number()
			if tags > 4096 {
				return Selection{}, ErrTooLarge
			}
			for j := 0; j < 2*tags && d.err == nil; j++ {
				tag := d.label()
				known := isText(kind) || kind == "public.html" || kind == "public.png" || isURL(kind) || fileMarker(kind)
				if !known && (fileMarker(tag) || isText(tag) || isURL(tag)) {
					kind = tag
				}
			}
			n := d.number()
			result.FileHint = result.FileHint || fileMarker(kind)
			switch {
			case fileListType(kind) && n <= maxFileList:
				for _, name := range fileList(d.take(n)) {
					if e := addFile(name); e != nil {
						return Selection{}, e
					}
				}
			case isURL(kind) && n > 0 && n <= 16384:
				if p, ok := fileReference(kind, d.take(n)); ok && (file == "" || kind == "public.file-url") {
					file = p
				}
			case kind == "public.html" && n <= MaxHTML && result.HTML == "":
				data := bytes.TrimSuffix(d.take(n), []byte{0})
				if utf8.Valid(data) && bytes.IndexByte(data, 0) < 0 {
					result.HTML = string(data)
				}
			case kind == "com.apple.icns" && n > 0:
				icon = true
				d.skip(n)
			case isText(kind) && n <= textLimit && title == "" && n <= textLimit-names.Len():
				value := decodeString(kind, d.take(n))
				if len(value) <= textLimit {
					title = value
				}
			case kind == "public.png" && n <= imageLimit && len(result.PNG) == 0:
				result.PNG = d.take(n)
			default:
				d.skip(n)
			}
		}
		if result.Text == "" {
			result.Text = title
		}
		if icon && title != "" {
			if names.Len() != 0 {
				names.WriteByte('\n')
			}
			names.WriteString(title)
		}
		if file != "" {
			if e := addFile(file); e != nil {
				return Selection{}, e
			}
		}
	}
	if d.err != nil {
		return Selection{}, d.err
	}
	if names.Len() > 0 && names.Len() <= textLimit {
		result.FinderIcon = true
		result.Text = names.String()
	}
	if len(result.Paths) > 0 {
		result.Text, result.HTML = "", ""
		result.PNG = nil
	}
	return result, nil
}

func isURL(s string) bool {
	return s == "com.apple.pasteboard.promised-file-url" || s == "public.file-url" || s == "public.url" || s == "NSURLPboardType"
}

func localURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || u.User != nil || (u.Host != "" && u.Host != "localhost") || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	return cleanSource(u.Path)
}

func isText(s string) bool {
	switch s {
	case textFlavor, "public.utf16-plain-text", "public.utf16-external-plain-text", "public.plain-text", "public.text", "text/plain", "NSStringPboardType":
		return true
	}
	return false
}

func decodeString(kind string, b []byte) string {
	if !strings.HasPrefix(kind, "public.utf16-") {
		if !utf8.Valid(b) {
			return ""
		}
		return string(b)
	}
	if len(b) < 2 || len(b)%2 != 0 {
		return ""
	}
	var order binary.ByteOrder = be
	switch be.Uint16(b) {
	case 0xfffe:
		order = binary.LittleEndian
		b = b[2:]
	case 0xfeff:
		b = b[2:]
	}
	words := make([]uint16, len(b)/2)
	for i := range words {
		words[i] = order.Uint16(b[2*i:])
	}
	return string(utf16.Decode(words))
}
