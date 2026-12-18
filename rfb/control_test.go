package rfb

import (
	"image"
	"testing"
)

type event struct {
	img  *image.RGBA
	rect image.Rectangle
	text string
}
type testHandler struct{ ev chan event }

func newHandler() *testHandler { return &testHandler{make(chan event, 8)} }
func (h *testHandler) next(t *testing.T, kind string) event {
	t.Helper()
	select {
	case v := <-h.ev:
		return v
	default:
		t.Fatal(kind)
		return event{}
	}
}
func (*testHandler) Name(string)             {}
func (*testHandler) Resize(int, int)         {}
func (*testHandler) ClipboardAnnounced(bool) {}
func (h *testHandler) Clipboard(s string)    { h.ev <- event{text: s} }
func (h *testHandler) Cursor(img *image.RGBA, pt image.Point) {
	h.ev <- event{img: img, rect: image.Rectangle{Min: pt}}
}
