package mf

import (
	"image"
	"testing"
)

func TestAYUVStrideInPixels(t *testing.T) {
	raw := make([]byte, 4*2*2)
	for i := 0; i < len(raw); i += 4 {
		copy(raw[i:], []byte{128, 128, 235, 255})
	}
	l := videoLayout{width: 2, height: 2, colors: newYUV(true, false), crop: image.Rect(0, 0, 2, 2)}
	var f Frame
	if err := l.convert(&f, &raw[0], 2, len(raw)); err != nil || f.RGBAAt(1, 1).R != 255 {
		t.Fatalf("AYUV conversion failed %v", err)
	}
	if err := l.convert(&f, &raw[0], 2, len(raw)-1); err == nil {
		t.Fatal("short buffer accepted")
	}
}
