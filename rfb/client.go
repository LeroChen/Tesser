// Package rfb implements the control connection for Apple high-performance
// screen sharing. The video plane has a separate lifetime and never falls
// back to the traditional VNC framebuffer.
package rfb

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"github.com/LeroChen/Tesser/rfb/ard"
	"github.com/LeroChen/Tesser/rfb/ard/media"
	"image"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
)

var be = binary.BigEndian

const SecTypeDH = 30

var (
	ErrLoginRejected          = errors.New("Mac rejected the login")
	ErrSessionSelectionDenied = errors.New("Mac did not grant the requested session")
	ErrNoHighPerformance      = errors.New("Apple screen sharing required")
	errInvalid                = errors.New("invalid screen sharing record")
)

type Options struct {
	ClientName      string
	Password        func() (string, string, error)
	MaxClipboard    int
	HighPerformance *HighPerformance
	Logger          *slog.Logger
}
type Handler interface {
	Name(string)
	Resize(int, int)
	Cursor(*image.RGBA, image.Point)
	Clipboard(string)
	ClipboardAnnounced(bool)
}
type Client struct {
	conn          net.Conn
	opt           Options
	log           *slog.Logger
	h             Handler
	rd            reader
	out           io.Writer
	mu            sync.Mutex
	closed        atomic.Bool
	files         fileChannel
	name          string
	appleARD      bool
	secure        atomic.Bool
	ardCommands   [16]byte
	key           [16]byte
	session       *[2][16]byte
	width, height int
	cursorCache   map[uint32]ardCursor
	cursorTick    uint64
	display       displayState
	pro           videoLink
	stream        atomic.Pointer[media.Stream]
}

func Dial(ctx context.Context, address string, opts Options, h Handler) (*Client, error) {
	socket, e := new(net.Dialer).DialContext(ctx, "tcp", address)
	if e != nil {
		return nil, e
	}
	return NewClient(ctx, socket, opts, h)
}
func NewClient(ctx context.Context, socket net.Conn, opts Options, h Handler) (*Client, error) {
	c := &Client{conn: socket, out: socket, h: h, opt: opts, appleARD: true, log: opts.Logger}
	if c.log == nil {
		c.log = slog.New(slog.DiscardHandler)
	}
	if opts.HighPerformance == nil || opts.Password == nil || h == nil {
		socket.Close()
		return nil, ErrNoHighPerformance
	}
	c.rd.r = bufio.NewReaderSize(socket, 64<<10)
	stop := context.AfterFunc(ctx, func() { socket.Close() })
	e := c.open()
	c.opt.Password = nil
	if !stop() || ctx.Err() != nil {
		e = ctx.Err()
	}
	if e != nil {
		c.Close()
		return nil, e
	}
	return c, nil
}
func (c *Client) open() error {
	const banner = "RFB 003.889\n"
	if string(c.rd.bytes(12)) != banner {
		return ErrNoHighPerformance
	}
	if err := c.write([]byte(banner)); err != nil {
		return err
	}
	methods := c.rd.bytes(int(c.rd.u8()))
	if !bytes.Contains(methods, []byte{SecTypeDH}) {
		return ErrNoHighPerformance
	}
	if err := c.write([]byte{SecTypeDH}); err != nil {
		return err
	}
	key, err := ard.DHAuth(c.rd.r, c.out, rand.Reader, c.opt.Password)
	if err != nil {
		return err
	}
	c.key = key
	login := c.rd.u32()
	if c.rd.err != nil {
		return c.rd.err
	}
	if login != 0 {
		return ErrLoginRejected
	}
	if err := c.write([]byte{193}); err != nil {
		return err
	}
	c.width, c.height = int(c.rd.u16()), int(c.rd.u16())
	c.rd.skip(16)
	record := c.rd.sized(1 << 20)
	if c.rd.err != nil {
		return c.rd.err
	}
	if len(record) < 22 || be.Uint16(record) != 0 || c.width == 0 || c.height == 0 {
		return ErrNoHighPerformance
	}
	copy(c.ardCommands[:], record[6:22])
	c.name = strings.ToValidUTF8(string(record[bytes.LastIndexByte(record, 0)+1:]), "�")
	if be.Uint32(record[2:])&4 != 0 {
		if err := c.selectDesktop(); err != nil {
			return err
		}
	}
	c.pro.keys, err = media.NewSecrets()
	if err != nil {
		return err
	}
	return c.startDesktop()
}
func (c *Client) selectDesktop() error {
	offer := c.rd.short()
	if len(offer) < 11 {
		return errInvalid
	}
	flags := be.Uint32(offer[2:])
	n := 72
	if flags&3 == 0 {
		if flags&12 != 4 {
			return ErrSessionSelectionDenied
		}
		n = 200
	}
	response := make([]byte, n+2)
	be.PutUint16(response, uint16(n))
	copy(response[10:73], c.opt.ClientName)
	if n == 72 {
		response[3] = 1
		if flags&2 != 0 {
			response[8] = 1
		}
	} else {
		response[3], response[8] = 2, 2
		u, p, e := c.opt.Password()
		if e != nil {
			return e
		}
		if len(u) >= 64 || len(p) >= 64 {
			return ErrSessionSelectionDenied
		}
		copy(response[74:], u)
		copy(response[138:], p)
		ard.EncryptECB(c.key, response[74:])
	}
	if err := c.write(response); err != nil {
		return err
	}
	reply := c.rd.short()
	if len(reply) < 3 || reply[2] != 0 {
		return ErrSessionSelectionDenied
	}
	return c.rd.err
}
func (c *Client) Run() error {
	defer c.Close()
	c.h.Name(c.name)
	p := c.DesktopSize()
	c.h.Resize(p.X, p.Y)
	for !c.closed.Load() {
		if err := c.readMsg(); err != nil {
			if c.closed.Load() {
				return nil
			}
			return err
		}
	}
	return nil
}
func (c *Client) Close() error {
	if c.closed.Swap(true) {
		return nil
	}
	c.files.close()
	var e error
	if c.conn != nil {
		e = c.conn.Close()
	}
	c.mu.Lock()
	if c.display.timer != nil {
		c.display.timer.Stop()
	}
	if c.pro.watch != nil {
		c.pro.watch.Stop()
	}
	s := c.stream.Swap(nil)
	c.mu.Unlock()
	if s != nil {
		s.Close()
	}
	return e
}
func (c *Client) Encrypted() bool { return c.secure.Load() && !c.closed.Load() }
func (c *Client) DesktopSize() image.Point {
	c.mu.Lock()
	defer c.mu.Unlock()
	return image.Pt(c.width, c.height)
}
func (c *Client) accepts(cmd byte) bool {
	return c.appleARD && c.ardCommands[cmd/8]&(128>>(cmd%8)) != 0
}

// The ack is the last cleartext client message. Both directions change
// framing at exactly this boundary, preserving any prefetched bytes.
func (c *Client) upgrade() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session == nil {
		return nil
	}
	if c.secure.Load() {
		return errInvalid
	}
	if err := c.writeLocked([]byte{18, 0, 0, 2, 0, 1, 0, 0}); err != nil {
		return err
	}
	secret, iv := c.session[0], c.session[1]
	c.rd.r = bufio.NewReaderSize(ard.NewReader(c.rd.r, secret, iv), 64<<10)
	c.out = ard.NewWriter(c.out, secret, iv)
	clear(c.key[:])
	c.session = nil
	c.secure.Store(true)
	return nil
}
