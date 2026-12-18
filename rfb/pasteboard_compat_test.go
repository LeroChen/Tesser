package rfb

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/LeroChen/Tesser/rfb/apple"
)

type taggedClipboard struct {
	*testHandler
	id         uint32
	text, html string
}

func (h *taggedClipboard) Pasteboard(id uint32, item apple.Selection) {
	h.id, h.text, h.html = id, item.Text, item.HTML
}

func TestAppleClipboardVariants(t *testing.T) {
	h := &taggedClipboard{testHandler: newHandler()}
	var wire bytes.Buffer
	c := &Client{appleARD: true, out: &wire, log: slog.New(slog.DiscardHandler), h: h}
	c.secure.Store(true)
	if err := c.PullPasteboard(712); err != nil || !bytes.Equal(wire.Bytes(), []byte{11, 0, 0, 0, 0, 0, 2, 200}) {
		t.Fatal("pull without announcement", err)
	}
	for _, v := range []struct {
		name string
		data []byte
		want string
	}{
		{"public.utf16-plain-text", []byte{0xff, 0xfe, 0x60, 0x4f, 0x7d, 0x59}, "你好"},
		{"public.utf16-external-plain-text", []byte{0xfe, 0xff, 0x4f, 0x60, 0x59, 0x7d}, "你好"},
		{"public.plain-text", []byte("one\r\ntwo"), "one\ntwo"},
		{"NSStringPboardType", []byte("你好"), "你好"},
	} {
		msg, err := apple.Pack(v.name, v.data)
		if err != nil {
			t.Fatal(err)
		}
		be.PutUint32(msg[4:], 712)
		h.id, h.text = 0, ""
		c.rd.r = bytes.NewReader(msg)
		if err := c.readMsg(); err != nil || h.id != 712 || h.text != v.want {
			t.Fatal(v.name, h.id, h.text, err)
		}
	}
}

func TestRichPasteboardRoundTrip(t *testing.T) {
	const html = "<table><tr><td>值 💡</td></tr></table>"
	const plain = "值 💡"
	var wire bytes.Buffer
	h := &taggedClipboard{testHandler: newHandler()}
	c := &Client{h: h, appleARD: true, out: &wire, log: slog.New(slog.DiscardHandler)}
	if err := c.ClipboardHTML(plain, html); err == nil || wire.Len() > 0 {
		t.Fatal("sent unencrypted clipboard")
	}
	c.secure.Store(true)
	if err := c.ClipboardHTML(plain, html); err != nil {
		t.Fatal(err)
	}
	be.PutUint32(wire.Bytes()[4:], 91)
	c.rd.r = &wire
	if err := c.readMsg(); err != nil || h.id != 91 || h.text != plain || h.html != html || wire.Len() != 0 {
		t.Fatal("missing rich or plain data", err, h.id, h.text, h.html)
	}
	if err := c.ClipboardHTML(plain, "bad\x00data"); err == nil || wire.Len() > 0 {
		t.Fatal("sent invalid HTML")
	}
}
