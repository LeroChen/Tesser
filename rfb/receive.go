package rfb

import (
	"bytes"
	"compress/flate"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/LeroChen/Tesser/internal/fileclip"
)

// ReceiveTree writes exclusively inside a fresh private staging directory.
// Paths are exposed to Explorer only after every selected root has finished.
func (c *Client) ReceiveTree(ctx context.Context, src, dest string, budget *fileclip.ReceiveBudget, report fileclip.Progress) ([]string, error) {
	if budget == nil {
		return nil, fileclip.ErrLimit
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	r := receiver{root: root, budget: budget}
	defer r.abort()
	err = c.transfer(ctx, requestFiles, src, func(x *exchange) error {
		for {
			b, err := x.next()
			if err != nil {
				return err
			}
			done, err := r.consume(b)
			if err != nil {
				return err
			}
			if report != nil {
				report(r.bytes, r.total)
			}
			if done {
				return nil
			}
		}
	})
	if err != nil {
		return nil, err
	}
	return r.items, nil
}

type receiver struct {
	budget                 *fileclip.ReceiveBudget
	root                   *os.Root
	items, stack           []string
	count, folders         int
	declared               bool
	wantFiles, wantFolders uint64
	bytes, left, total     int64
	file                   *os.File
	modified               time.Time
	current                string
	history                []byte
}

func (r *receiver) abort() {
	if r.file != nil {
		r.file.Close()
		r.file = nil
	}
}
func (r *receiver) finishFile() error {
	if r.file == nil {
		return nil
	}
	if err := r.file.Close(); err != nil {
		return err
	}
	r.file = nil
	if r.left != 0 {
		return io.ErrUnexpectedEOF
	}
	if !r.modified.IsZero() {
		_ = r.root.Chtimes(r.current, r.modified, r.modified)
	}
	return nil
}

func (r *receiver) begin(p []byte) error {
	if err := r.finishFile(); err != nil {
		return err
	}
	if len(p) < 104 {
		return errFileFrame
	}
	if (p[0] != 1 && p[0] != 2) || be.Uint16(p[102:]) != 0 {
		return fileclip.ErrLink
	}
	level, n := int(be.Uint16(p[92:])), int(be.Uint16(p[100:]))
	if level > len(r.stack) || level > fileclip.MaxDepth || n > len(p)-104 {
		return errFileFrame
	}
	name := string(p[104 : 104+n])
	if !fileclip.SafeName(name) {
		return fileclip.ErrName
	}
	if err := r.budget.Take(level == 0); err != nil {
		return err
	}
	r.count++
	r.stack = r.stack[:level]
	local := name
	if level == 0 {
		r.items = append(r.items, filepath.Join(r.root.Name(), name))
	} else {
		local = filepath.Join(r.stack[level-1], name)
	}
	if p[0] == 2 {
		r.folders++
		if err := r.root.Mkdir(local, 0700); err != nil {
			return err
		}
		r.stack = append(r.stack, local)
		return nil
	}
	// Each new file starts an independent compression stream.
	r.history = r.history[:0]
	r.current = local
	r.modified = time.Time{}
	if seconds := be.Uint64(p[58:]) >> 16; seconds > 0 {
		r.modified = time.Unix(int64(seconds)-epochDelta, 0)
	}
	r.left = int64(be.Uint64(p[42:]))
	if r.left < 0 {
		return errFileFrame
	}
	f, err := r.root.OpenFile(local, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	r.file = f
	return nil
}

func (r *receiver) consume(frame []byte) (bool, error) {
	if len(frame) < 8 || be.Uint16(frame) != 1 {
		return false, errFileFrame
	}
	p := frame[8:]
	switch be.Uint16(frame[2:]) {
	case totalsRecord:
		if len(p) < 52 || r.declared || r.count != 0 {
			return false, errFileFrame
		}
		r.declared = true
		r.total = int64(be.Uint64(p[8:]))
		r.wantFiles, r.wantFolders = be.Uint64(p[24:]), be.Uint64(p[40:])
		if !r.budget.Fits(r.wantFiles, r.wantFolders) {
			return false, fileclip.ErrLimit
		}
		return false, nil
	case entryRecord:
		return false, r.begin(p)
	case rawRecord:
		if len(p) < 4 || int(be.Uint32(p)) != len(p)-4 {
			return false, errFileFrame
		}
		return false, r.data(p[4:])
	case deflateRecord:
		if len(p) < 10 || be.Uint16(p) != 1 || int(be.Uint32(p[6:])) != len(p)-10 {
			return false, errFileFrame
		}
		return false, r.inflate(p[10:], int(be.Uint32(p[2:])))
	case finishRecord:
		if len(p) < 4 || be.Uint32(p) != 0 || len(r.items) == 0 {
			return false, errFileFrame
		}
		if err := r.finishFile(); err != nil {
			return false, err
		}
		// Some senders leave both counters at zero. When supplied, they
		// also catch a missing final entry even if all earlier files closed.
		if r.wantFiles+r.wantFolders > 0 && (r.wantFiles != uint64(r.count-r.folders) || r.wantFolders != uint64(r.folders)) {
			return false, io.ErrUnexpectedEOF
		}
		return true, nil
	default:
		if err := result(frame); err != nil {
			return false, err
		}
		return false, nil
	}
}

func (r *receiver) data(p []byte) error {
	if r.file == nil || int64(len(p)) > r.left {
		return errFileFrame
	}
	if _, err := r.file.Write(p); err != nil {
		return err
	}
	r.left -= int64(len(p))
	r.bytes += int64(len(p))
	return nil
}

// The ARD sender sync-flushes one zlib stream between records, sometimes
// interleaving plain chunks. Only compressed bytes participate in its 32K
// history. A final empty block lets us verify each chunk independently.
func (r *receiver) inflate(b []byte, n int) error {
	if n <= 0 || n > 4<<20 || int64(n) > r.left || len(b) < 4 {
		return errFileFrame
	}
	if len(r.history) == 0 {
		if b[0] != 0x78 || be.Uint16(b)%31 != 0 || b[1]&0x20 != 0 {
			return errFileFrame
		}
		b = b[2:]
	}
	if !bytes.HasSuffix(b, []byte{0, 0, 255, 255}) {
		return errFileFrame
	}
	tail := bytes.NewReader([]byte{1, 0, 0, 255, 255})
	reader := flate.NewReaderDict(io.MultiReader(bytes.NewReader(b), tail), r.history)
	defer reader.Close()
	raw := make([]byte, n+1)
	got, err := io.ReadFull(reader, raw)
	if got != n || !errors.Is(err, io.ErrUnexpectedEOF) {
		return errFileFrame
	}
	if err := r.data(raw[:n]); err != nil {
		return err
	}
	const window = 32 << 10
	keep := min(len(r.history), max(0, window-n))
	copy(r.history[:keep], r.history[len(r.history)-keep:])
	r.history = append(r.history[:keep], raw[max(0, n-window):n]...)
	return nil
}
