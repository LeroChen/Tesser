package viewer

import (
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/LeroChen/Tesser/internal/mf"
	"github.com/LeroChen/Tesser/rfb/ard/media"
)

// Owned exclusively by the decoding goroutine. Switching between tiled
// and single-stream pictures releases the previous decoder set.
type decodeState struct {
	single videoDecoder
	codec  media.Codec
	health hwHealth
	index  int64
}

func (d *decodeState) reset(p *videoPipe) {
	if d.single != nil {
		d.single.Close()
		d.single = nil
	}
	p.bands.close()
	d.health = hwHealth{}
}

func (d *decodeState) consume(p *videoPipe, u *media.Unit) {
	tiled := len(u.BandSizes) > 0
	if d.codec != u.Codec || (tiled && d.single != nil) || (!tiled && len(p.bands.bands) > 0) {
		d.reset(p)
		d.codec = u.Codec
	}
	depth := len(p.units)
	p.win.sample(depth)
	started := time.Now()
	timestamp := d.index * 10000000 / 60
	d.index++
	var frame *image.RGBA
	var info mf.Info
	var err error
	var decoded int
	switch {
	case tiled:
		frame, info, err = p.bands.decode(u, timestamp, p.mode)
		if frame != nil {
			decoded = 1
		}
	default:
		if d.single == nil {
			d.single, err = newVideoDecoder(u.Codec, p.mode)
			if err != nil {
				break
			}
		}
		if depth >= unseenBehind {
			decoded, err = d.single.DecodeHidden(u.AnnexB(), timestamp)
		} else {
			var frames []mf.Frame
			frames, err = d.single.Decode(u.AnnexB(), timestamp)
			decoded = len(frames)
			if decoded > 0 {
				frame = frames[decoded-1].RGBA
			}
		}
		info = d.single.Info()
	}
	elapsed := time.Since(started).Nanoseconds()
	p.n.mediaDecoded.Add(int64(decoded))
	p.n.mediaDecodeNs.Add(elapsed)
	p.win.decoded++
	p.win.decodeNs += elapsed
	if err == nil {
		d.health.ok(u.Key)
		if frame != nil {
			p.showFrame(frame, u.Codec, info)
		}
		return
	}
	if errors.Is(err, mf.ErrNoDecoder) {
		p.noCodec(&NoDecoderError{u.Codec, err})
		return
	}
	p.keyframe()
	if (tiled || info.GPU != "") && p.mode != mf.Software && d.health.failed(u.Key) {
		p.fellBack = fmt.Sprintf("hardware decode failed, using software: %v", err)
		d.reset(p)
		p.mode = mf.Software
	}
}
