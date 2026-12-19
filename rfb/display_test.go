// SPDX-License-Identifier: GPL-2.0-or-later
package rfb

import (
	"bytes"
	"image"
	"testing"
)

type displayObserver struct {
	*testHandler
	failed int
}

func (h *displayObserver) DesktopSizeFailed(status int) { h.failed = status }

func TestRejectedDisplayCanBeRetried(t *testing.T) {
	for _, queued := range []bool{false, true} {
		var out bytes.Buffer
		h := &displayObserver{testHandler: newHandler()}
		c := &Client{h: h, out: &out, appleARD: true, width: 1920, height: 1080}
		t.Cleanup(func() { c.Close() })
		c.ardCommands[29/8] = 128 >> (29 % 8)
		request := func(w, height int) {
			t.Helper()
			if err := c.SetDisplayConfiguration(w, height, 1); err != nil {
				t.Fatal(err)
			}
		}
		request(3840, 2160)
		size := out.Len()
		if queued {
			request(2560, 1440)
		}
		if size == 0 || size != out.Len() {
			t.Fatal("did not serialize requests")
		}
		c.rd.r = bytes.NewReader(make([]byte, 4))
		if err := c.rect(image.Rect(1, 2, 3841, 2162), -308); err != nil {
			t.Fatal(err)
		}
		if c.DesktopSize() != image.Pt(1920, 1080) {
			t.Fatal("refusal applied as a new layout")
		}
		want := screen(image.Pt(2560, 1440), 1)
		if queued {
			if h.failed != 0 {
				t.Fatal("rejection overwrote newer request")
			}
		} else {
			if h.failed != 2 {
				t.Fatal("requester did not receive error")
			}
			request(3840, 2160)
			want = screen(image.Pt(3840, 2160), 1)
		}
		if out.Len() != 2*size || !bytes.HasSuffix(out.Bytes(), want.packet()) {
			t.Fatal("retry or pending resize not written")
		}
	}
}
