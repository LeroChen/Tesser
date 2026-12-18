package rfb

import (
	"bytes"
	"image"
	"testing"
)

func TestMediaOnlyBoundaries(t *testing.T) {
	c := &Client{width: 3840, height: 2160}
	for _, tt := range []struct {
		encoding int32
		packet   []byte
		ok       bool
	}{
		{0, []byte{1, 2, 3, 4, 5, 6, 7, 8}, true},
		{16, []byte{0, 0, 0, 3, 1, 2, 3}, true},
		{16, []byte{0xff, 0xff, 0xff, 0xff}, false},
		{0, []byte{1, 2, 3}, false},
		{7, nil, false},
	} {
		b := bytes.NewReader(append(tt.packet, 0x1f))
		c.rd = reader{r: b}
		err := c.rect(image.Rect(0, 0, 2, 1), tt.encoding)
		if (err == nil) != tt.ok || (tt.ok && (b.Len() != 1 || c.rd.u8() != 0x1f)) {
			t.Fatalf("encoding %v consumed wrong number of bytes: %v", tt.encoding, err)
		}
	}
	if c.rect(image.Rect(0, 0, 3841, 2160), 0) == nil {
		t.Fatal("accepted invalid bounds")
	}
}
