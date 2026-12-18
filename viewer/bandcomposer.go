package viewer

import (
	"errors"
	"image"
	"image/draw"

	"github.com/LeroChen/Tesser/internal/mf"
	"github.com/LeroChen/Tesser/rfb/ard/media"
)

// Each independent stream has its own reference frames. Never allocate a
// redundant full-frame decoder for a tiled desktop.
type bandComposer struct {
	codec  media.Codec
	mode   mf.Mode
	bands  []videoDecoder
	images []*image.RGBA
}

var errNotCompound = errors.New("invalid screen bands")

func (c *bandComposer) close() {
	for _, d := range c.bands {
		d.Close()
	}
	*c = bandComposer{}
}

func (c *bandComposer) configure(codec media.Codec, mode mf.Mode, count int) error {
	if len(c.bands) == count && c.codec == codec && c.mode == mode {
		return nil
	}
	c.close()
	c.codec, c.mode = codec, mode
	c.images = make([]*image.RGBA, count)
	for range count {
		d, err := newVideoDecoder(codec, mode)
		if err != nil {
			c.close()
			return err
		}
		c.bands = append(c.bands, d)
	}
	return nil
}

func bandNALs(unit *media.Unit) [][][]byte {
	if len(unit.BandSizes) == 0 || len(unit.BandSizes) > 64 {
		return nil
	}
	rest := unit.BandNALs
	groups := make([][][]byte, len(unit.BandSizes))
	for i, size := range unit.BandSizes {
		if size < 1 || size > len(rest) {
			return nil
		}
		groups[i], rest = rest[:size], rest[size:]
	}
	if len(rest) > 0 {
		return nil
	}
	return groups
}

// Feed every decoder even while one band is waiting for a keyframe.
// Dropping an incomplete picture must not starve the other reference chains.
func (c *bandComposer) decode(unit *media.Unit, pts int64, mode mf.Mode) (*image.RGBA, mf.Info, error) {
	groups := bandNALs(unit)
	if groups == nil {
		return nil, mf.Info{}, errNotCompound
	}
	if err := c.configure(unit.Codec, mode, len(groups)); err != nil {
		return nil, mf.Info{}, err
	}
	defer clear(c.images)
	var width, height int
	var problem error
	ready := true
	for i, d := range c.bands {
		packet := media.Unit{NALs: groups[i]}
		frames, err := d.Decode(packet.AnnexB(), pts)
		if err != nil {
			problem = err
			continue
		}
		if len(frames) == 0 {
			ready = false
			continue
		}
		img := frames[len(frames)-1].RGBA
		if img == nil || img.Rect.Empty() {
			ready = false
			continue
		}
		if width != 0 && width != img.Rect.Dx() {
			problem = errNotCompound
		}
		width = img.Rect.Dx()
		height += img.Rect.Dy()
		c.images[i] = img
	}
	if problem != nil || !ready {
		return nil, mf.Info{}, problem
	}
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 || width*height > 32<<20 {
		return nil, mf.Info{}, errNotCompound
	}
	full := image.NewRGBA(image.Rect(0, 0, width, height))
	y := 0
	for _, img := range c.images {
		next := y + img.Rect.Dy()
		draw.Draw(full, image.Rect(0, y, width, next), img, img.Rect.Min, draw.Src)
		y = next
	}
	return full, c.bands[0].Info(), nil
}
