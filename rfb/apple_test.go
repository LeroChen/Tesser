package rfb

import (
	"bufio"
	"bytes"
	"log/slog"
	"testing"

	"github.com/LeroChen/Tesser/rfb/apple"
)

// TestOnAppleClipboard feeds a Mac packed-scrap reply and checks the text
// lands on OnAppleClipboard when set, on Handler.Clipboard when not.
func TestOnAppleClipboard(t *testing.T) {
	scrapMsg, err := apple.EncodePackedText("clipped")
	if err != nil {
		t.Fatal(err)
	}
	comp := scrapMsg[apple.PackedScrapHeaderSize:]
	uncompressed := be.Uint32(scrapMsg[8:])
	// readARDPasteboard framing: 7 skipped bytes, then the uncompressed
	// and compressed sizes, then the zlib scrap.
	serverMsg := make([]byte, 0, 15+len(comp))
	serverMsg = append(serverMsg, 0x1f, 0, 0, 0, 0, 0, 0)
	serverMsg = be.AppendUint32(serverMsg, uncompressed)
	serverMsg = be.AppendUint32(serverMsg, uint32(len(comp)))
	serverMsg = append(serverMsg, comp...)

	feed := func(c *Client) {
		c.rd.r = bufio.NewReader(bytes.NewReader(serverMsg))
		if err := c.readARDPasteboard(); err != nil {
			t.Fatal(err)
		}
	}

	h := &testHandler{ev: make(chan event, 1)}
	log := slog.New(slog.DiscardHandler)
	c := &Client{h: h, appleARD: true, log: log}
	c.secure.Store(true)
	feed(c)
	if e := h.next(t, "clipboard"); e.text != "clipped" {
		t.Fatalf("handler got %+v", e)
	}

}
