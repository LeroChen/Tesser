package rfb

import (
	"errors"
	"io"

	"github.com/LeroChen/Tesser/internal/text"
	"github.com/LeroChen/Tesser/rfb/apple"
)

const (
	maxCutText      = 256 * 1024
	ardTextFlavor   = "public.utf8-plain-text"
	ardPNGFlavor    = "public.png"
	MaxClipboardPNG = 12 << 20
)

type pngReceiver interface{ ClipboardPNG([]byte) }
type pasteboardReceiver interface {
	Pasteboard(id uint32, item apple.Selection)
}

// PullPasteboard can be used after an explicit Copy even when the Mac has
// not sent a MiscStatus notification. Its echoed ID identifies stale replies.
func (c *Client) PullPasteboard(id uint32) error {
	if !c.appleARD || !c.Encrypted() {
		return nil
	}
	return c.write(apple.RequestMessage(id))
}

// Bound the inflater to this record. A failed decode still consumes the
// entire frame so a malformed selection cannot desynchronise video input.
func (c *Client) readARDPasteboard() error {
	var header [apple.PackedScrapHeaderSize - 1]byte
	c.rd.read(header[:])
	if c.rd.err != nil {
		return c.rd.err
	}
	token := be.Uint32(header[3:7])
	expanded := be.Uint32(header[7:11])
	compressed := be.Uint32(header[11:])
	if compressed > apple.MaximumClipboardSize {
		return apple.ErrTooLarge
	}
	payload := &io.LimitedReader{R: c.rd.r, N: int64(compressed)}
	sel, decodeErr := apple.ReadSelection(payload, int(expanded), c.maxCutText(), MaxClipboardPNG)
	if _, err := io.Copy(io.Discard, payload); err != nil {
		return err
	}
	if payload.N != 0 {
		return io.ErrUnexpectedEOF
	}
	if decodeErr != nil {
		c.log.Info("Skipped unreadable pasteboard", "err", decodeErr)
		return nil
	}
	if !c.Encrypted() {
		return nil
	}
	if len(sel.Paths) > 0 && !c.FileCopyAvailable() {
		return nil
	}
	sel.Text = text.ConvertLF(sel.Text)
	if h, ok := c.h.(pasteboardReceiver); ok {
		if sel.FileHint || len(sel.Paths) > 0 || sel.HTML != "" || sel.Text != "" || len(sel.PNG) > 0 {
			h.Pasteboard(token, sel)
		}
		return nil
	}
	if len(sel.PNG) > 0 {
		if h, ok := c.h.(pngReceiver); ok {
			h.ClipboardPNG(sel.PNG)
			return nil
		}
	}
	if sel.Text != "" {
		c.h.Clipboard(sel.Text)
	}
	return nil
}

func (c *Client) ClipboardHTML(plain, markup string) error {
	if !c.appleARD || !c.Encrypted() || len(plain) > c.maxCutText() {
		return errors.New("rfb: HTML clipboard unavailable")
	}
	packet, err := apple.PackHTML(text.ConvertLF(plain), markup)
	if err != nil {
		return err
	}
	return c.write(packet)
}

func (c *Client) maxCutText() int {
	if limit := c.opt.MaxClipboard; limit > 0 {
		return min(limit, apple.MaximumClipboardSize)
	}
	return maxCutText
}

func (c *Client) ClipboardText(value string) error {
	if len(value) > c.maxCutText() || !c.Encrypted() {
		return errInvalid
	}
	packet, e := apple.EncodePackedText(text.ConvertLF(value))
	if e != nil {
		return e
	}
	return c.write(packet)
}
func (c *Client) ClipboardPNG(data []byte) error {
	if len(data) == 0 || len(data) > MaxClipboardPNG || !c.Encrypted() {
		return errInvalid
	}
	packet, e := apple.Pack(ardPNGFlavor, data)
	if e != nil {
		return e
	}
	return c.write(packet)
}
