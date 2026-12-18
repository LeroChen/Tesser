package rfb

import (
	"errors"
	"fmt"
	"github.com/LeroChen/Tesser/rfb/ard/media"
	"image"
	"net"
	"sync/atomic"
	"time"
)

var ErrMediaOtherViewer = errors.New("Mac is streaming to another viewer")
var ErrMediaNotArrived = errors.New("no video from the Mac")

type MediaRefusedError struct{ Type, Code uint32 }

func (e *MediaRefusedError) Error() string {
	return fmt.Sprintf("media refused (%d/%d)", e.Type, e.Code)
}

type HighPerformance struct {
	Size            image.Point
	Density, MaxFPS int
	AudioConfig     []byte
	AudioOff        bool
	OnUnit          func(*media.Unit)
	OnAudio         func(*media.AudioUnit)
	OnReply         func(media.Reply)
	OnFallback      func(error)
}
type videoLink struct {
	keys                              *media.Secrets
	ports                             [2]uint16
	requested, invited, waiting, live bool
	reduced                           atomic.Bool
	watch                             *time.Timer
	serial                            uint64
}

func (c *Client) MediaStream() *media.Stream  { return c.stream.Load() }
func (c *Client) LimitMediaFrameRate(on bool) { c.pro.reduced.Store(on) }
func (c *Client) negotiateLocked() error {
	v := &c.pro
	if !c.secure.Load() || !c.display.layout {
		return nil
	}
	if !v.requested {
		v.requested = true
		return c.writeLocked(encodings(true))
	}
	if !v.invited || v.waiting || c.display.timer != nil {
		return nil
	}
	v.invited, v.waiting = false, true
	p := media.Params{Width: c.width, Height: c.height, Tiles: 1, Flags: media.DefaultFlags}
	if v.reduced.Load() {
		p.Flags &^= media.Flag60FPS
	}
	if p.Width*p.Height > 8912896 {
		p.Tiles = 4
	}
	return c.writeLocked(v.keys.Offer(p))
}
func (c *Client) listen(ports [2]uint16) error {
	if c.pro.ports == ports && c.stream.Load() != nil {
		return nil
	}
	from, ok := c.conn.LocalAddr().(*net.TCPAddr)
	peer, valid := c.conn.RemoteAddr().(*net.TCPAddr)
	if !ok || !valid || ports[0] == 0 || ports[1] == 0 {
		return errInvalid
	}
	if previous := c.stream.Swap(nil); previous != nil {
		previous.Close()
	}
	config := c.opt.HighPerformance
	p := c.DesktopSize()
	s, err := media.Listen(media.StreamConfig{Local: from.IP, Peer: peer.IP, AudioPort: int(ports[0]), VideoPort: int(ports[1]), OnUnit: config.OnUnit, OnAudio: config.OnAudio, Secrets: c.pro.keys, Logger: c.log, DONL: p.X*p.Y > 8912896})
	if err != nil {
		return err
	}
	c.mu.Lock()
	if c.closed.Load() {
		c.mu.Unlock()
		s.Close()
		return net.ErrClosed
	}
	c.stream.Store(s)
	c.pro.ports = ports
	c.mu.Unlock()
	return nil
}
func (c *Client) mediaReply(packet []byte) error {
	if !c.Encrypted() {
		return errInvalid
	}
	reply, e := media.ParseReply(packet)
	if e == nil && reply.Kind == 0 {
		reply, e = media.ParseAVCMessage(packet)
	}
	if e != nil {
		return e
	}
	cfg := c.opt.HighPerformance
	if cfg.OnReply != nil {
		cfg.OnReply(reply)
	}
	switch reply.Kind {
	case media.ReplyError:
		if reply.ErrType == 1 && reply.ErrCode == 1 {
			return ErrMediaOtherViewer
		}
		return &MediaRefusedError{reply.ErrType, reply.ErrCode}
	case media.ReplyPorts:
		ports := [2]uint16{reply.AudioPort, reply.VideoPort}
		changed := c.pro.ports != ports
		if err := c.listen(ports); err != nil {
			return err
		}
		c.mu.Lock()
		if changed || !c.pro.waiting {
			c.pro.invited = true
			c.pro.waiting = false
			c.pro.live = false
		}
		c.mu.Unlock()
	case media.ReplyAnswer:
		s := c.MediaStream()
		if s == nil {
			return errInvalid
		}
		if a := reply.Answer; a != nil {
			s.SetVideoSize(int(a.Width), int(a.Height))
			s.SetBandCount(int(a.Tiles))
		}
		c.mu.Lock()
		v := &c.pro
		v.live = true
		v.waiting = false
		v.serial++
		id := v.serial
		if v.watch != nil {
			v.watch.Stop()
		}
		v.watch = time.AfterFunc(5*time.Second, func() {
			c.mu.Lock()
			current := v.serial == id && v.live && !c.closed.Load()
			c.mu.Unlock()
			if current && s.Stats().Video.SRTPOK == 0 {
				if cfg.OnFallback != nil {
					cfg.OnFallback(ErrMediaNotArrived)
				}
				c.Close()
			}
		})
		c.mu.Unlock()
	}
	return nil
}
