package rfb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/LeroChen/Tesser/internal/fileclip"
)

const (
	requestFiles   = 1
	provideFiles   = 2
	stopFiles      = 5
	totalsRecord   = 100
	entryRecord    = 101
	rawRecord      = 102
	deflateRecord  = 103
	finishRecord   = 104
	acceptedRecord = 200
	progressRecord = 300
	epochDelta     = 2082844800
)

var (
	errFileFrame = errors.New("invalid file transfer record")
	errFileBusy  = errors.New("another file transfer is active")
	errNoFiles   = errors.New("file transfer requires encrypted screen sharing")
)

type fileChannel struct {
	mu     sync.Mutex
	serial uint32
	active *exchange
	closed bool
}

type exchange struct {
	ctx      context.Context
	cancel   context.CancelFunc
	id       uint32
	incoming chan []byte
	send     func(context.Context, []byte) error
}

func (f *fileChannel) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	if f.active != nil {
		f.active.cancel()
	}
}

// Use separate transaction IDs so a late Stop or result from a cancelled
// operation cannot complete the next one. Disk work stays off the RFB reader.
func (f *fileChannel) deliver(b []byte) bool {
	f.mu.Lock()
	x := f.active
	f.mu.Unlock()
	if x == nil || len(b) < 8 || be.Uint32(b[4:]) != x.id {
		return false
	}
	if len(b) > 5<<20 {
		x.cancel()
		return true
	}
	if be.Uint16(b[2:]) == progressRecord {
		return true
	}
	select {
	case x.incoming <- b:
	case <-x.ctx.Done():
	default:
		// Bound pressure on the control channel even if storage hangs.
		timeout := time.NewTimer(2 * time.Second)
		defer timeout.Stop()
		select {
		case x.incoming <- b:
		case <-x.ctx.Done():
		case <-timeout.C:
			x.cancel()
		}
	}
	return true
}

func (c *Client) FileCopyAvailable() bool { return c.appleARD && c.Encrypted() && !c.closed.Load() }

func (c *Client) transfer(ctx context.Context, cmd uint16, remote string, run func(*exchange) error) error {
	if !c.FileCopyAvailable() {
		return errNoFiles
	}
	if !path.IsAbs(remote) || remote == "/" || path.Clean(remote) != remote || len(remote) > 4095 || strings.ContainsRune(remote, 0) {
		return fileclip.ErrName
	}
	f := &c.files
	f.mu.Lock()
	if f.closed || f.active != nil {
		f.mu.Unlock()
		return errFileBusy
	}
	f.serial++
	op, cancel := context.WithCancel(ctx)
	x := &exchange{ctx: op, cancel: cancel, id: f.serial, send: c.writeWait, incoming: make(chan []byte, 8)}
	f.active = x
	f.mu.Unlock()
	defer func() {
		cancel()
		f.mu.Lock()
		f.active = nil
		f.mu.Unlock()
	}()
	flags := uint32(0)
	if cmd == requestFiles {
		flags = 1
	}
	if err := x.write(ardFileCopyCmd(cmd, x.id, flags, remote)); err != nil {
		return err
	}
	if err := run(x); err != nil {
		cancel()
		if !c.closed.Load() {
			_ = c.write(ardFileCopyCmd(stopFiles, x.id, 0, remote))
		}
		return err
	}
	return nil
}

func (x *exchange) write(packet []byte) error {
	if err := x.ctx.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(x.ctx, 45*time.Second)
	defer cancel()
	return x.send(ctx, packet)
}
func (x *exchange) next() ([]byte, error) {
	timeout := time.NewTimer(time.Minute)
	defer timeout.Stop()
	select {
	case b := <-x.incoming:
		return b, nil
	case <-x.ctx.Done():
		return nil, x.ctx.Err()
	case <-timeout.C:
		return nil, context.DeadlineExceeded
	}
}

func record(id uint32, kind uint16, n int) []byte {
	b := make([]byte, 14+n)
	b[0] = 0x22
	be.PutUint32(b[2:6], uint32(n+8))
	be.PutUint16(b[6:8], 1)
	be.PutUint16(b[8:10], kind)
	be.PutUint32(b[10:14], id)
	return b
}

func ardFileCopyCmd(kind uint16, id, flags uint32, location string) []byte {
	b := record(id, kind, 17+len(location))
	be.PutUint32(b[14:], flags)
	be.PutUint16(b[22:], uint16(len(location)+1))
	copy(b[24:], location)
	return b
}

func metadata(id uint32, e fileclip.Entry) []byte {
	b := record(id, entryRecord, 105+len(e.Name))
	p := b[14:]
	p[0] = 1
	mode := uint16(0644)
	if e.Folder {
		p[0] = 2
		mode = 0755
	}
	be.PutUint64(p[42:], uint64(e.Size))
	if sec := e.Modified.Unix() + epochDelta; sec > 0 {
		for _, i := range []int{50, 58, 66, 74} {
			be.PutUint64(p[i:], uint64(sec)<<16)
		}
	}
	be.PutUint16(p[92:], uint16(e.Depth))
	be.PutUint16(p[94:], mode)
	be.PutUint16(p[100:], uint16(len(e.Name)))
	copy(p[104:], e.Name)
	return b
}

func summary(id uint32, t fileclip.Tree) []byte {
	b := record(id, totalsRecord, 52)
	p := b[14:]
	if t.Folders == 0 {
		be.PutUint32(p, 1)
	}
	be.PutUint64(p[8:], uint64(t.Bytes))
	be.PutUint64(p[16:], uint64(t.Bytes))
	be.PutUint64(p[24:], uint64(len(t.Entries)-t.Folders))
	be.PutUint64(p[40:], uint64(t.Folders))
	return b
}

func result(b []byte) error {
	if len(b) < 8 {
		return errFileFrame
	}
	if code := be.Uint16(b[2:]); code != acceptedRecord {
		return fmt.Errorf("Mac declined file transfer (%d)", code)
	}
	return nil
}

// SendTree sends one selection per transaction, including empty directories.
// Raw 64 KiB records avoid compressing media again on the display connection.
func (c *Client) SendTree(ctx context.Context, tree fileclip.Tree, dir string, report func(int64)) error {
	if len(tree.Entries) == 0 {
		return fileclip.ErrEmpty
	}
	return c.transfer(ctx, provideFiles, dir, func(x *exchange) error {
		ready := time.NewTimer(300 * time.Millisecond)
		defer ready.Stop()
		select {
		case <-ready.C:
		case <-x.ctx.Done():
			return x.ctx.Err()
		case b := <-x.incoming:
			if err := result(b); err != nil {
				return err
			}
			return io.ErrUnexpectedEOF
		}
		return x.upload(tree, report)
	})
}

func (x *exchange) upload(tree fileclip.Tree, report func(int64)) error {
	if err := x.write(summary(x.id, tree)); err != nil {
		return err
	}
	var done int64
	buf := make([]byte, 64<<10)
	send := func(msg []byte) error {
		select {
		case b := <-x.incoming:
			if err := result(b); err != nil {
				return err
			}
			return io.ErrUnexpectedEOF
		default:
			return x.write(msg)
		}
	}
	for _, item := range tree.Entries {
		if err := send(metadata(x.id, item)); err != nil {
			return err
		}
		if item.Folder {
			continue
		}
		err := item.Stream(x.ctx, buf, func(chunk []byte) error {
			b := record(x.id, rawRecord, len(chunk)+4)
			be.PutUint32(b[14:], uint32(len(chunk)))
			copy(b[18:], chunk)
			if err := send(b); err != nil {
				return err
			}
			done += int64(len(chunk))
			if report != nil {
				report(done)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if err := send(record(x.id, finishRecord, 4)); err != nil {
		return err
	}
	b, err := x.next()
	if err != nil {
		return err
	}
	return result(b)
}
