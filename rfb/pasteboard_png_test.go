package rfb

import (
	"bytes"
	"image"
	"image/png"
	"log/slog"
	"testing"
)

type pasteboardRecorder struct {
	*testHandler
	png []byte
}

func (h *pasteboardRecorder) ClipboardPNG(b []byte) { h.png = b }

func TestEncryptedPasteboardPNG(t *testing.T) {
	h := &pasteboardRecorder{testHandler: newHandler()}
	var out, pic bytes.Buffer
	c := &Client{h: h, appleARD: true, out: &out, log: slog.New(slog.DiscardHandler)}
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 12, 8))); err != nil {
		t.Fatal(err)
	}
	if c.ClipboardPNG(pic.Bytes()) == nil || out.Len() != 0 {
		t.Fatal("sent image without encryption")
	}
	c.secure.Store(true)
	if err := c.PullPasteboard(0); err != nil || !bytes.Equal(out.Bytes(), []byte{11, 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatal("missing request")
	}
	out.Reset()
	if err := c.ClipboardPNG(pic.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := c.KeyEventCode(0, 0xffeb, true); err != nil {
		t.Fatal(err)
	}
	c.rd.r = &out
	if err := c.readMsg(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pic.Bytes(), h.png) || !bytes.Equal(out.Bytes(), []byte{4, 1, 0, 0, 0, 0, 0xff, 0xeb}) {
		t.Fatal("PNG or following command corrupted")
	}
}
