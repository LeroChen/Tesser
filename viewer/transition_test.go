package viewer

import (
	"image"
	"testing"

	"github.com/LeroChen/Tesser/rfb/apple"
)

func TestResizeKeepsFrameUntilMediaArrives(t *testing.T) {
	s := &Session{display: display{Media: "HEVC", mediaResizeID: 2}}
	old := image.NewRGBA(image.Rect(0, 0, 640, 360))
	s.present(old)
	screen := s.Screen
	s.Resize(1280, 720)
	if s.Screen != screen || s.Shown != old || !s.waitingForSize(1280, 720, 2) || s.waitingForSize(1280, 720, 1) {
		t.Fatal("premature switch or stale recovery")
	}
	s.present(image.NewRGBA(image.Rect(0, 0, 1280, 720)))
	if s.Screen == screen || s.waitingForSize(1280, 720, 2) {
		t.Fatal("recovery after new frame")
	}
}

func TestClipboardNotificationPostedToUI(t *testing.T) {
	var tasks []func()
	s := &Session{post: func(fn func()) { tasks = append(tasks, fn) }}
	var calls []string
	s.OnClipboardAnnounced = func(b bool) {
		if b {
			calls = append(calls, "notify")
		}
	}
	s.OnClipboard = func(p string) { calls = append(calls, p) }
	s.OnPasteboard = func(id uint32, p apple.Selection) {
		if id == 1 {
			calls = append(calls, string(p.PNG))
		}
	}
	s.ClipboardAnnounced(true)
	s.Clipboard("中文")
	s.Pasteboard(1, apple.Selection{PNG: []byte("pic")})
	if len(calls) != 0 {
		t.Fatal("reader touched UI")
	}
	for _, fn := range tasks {
		fn()
	}
	if len(calls) != 3 || calls[0] != "notify" || calls[1] != "中文" || calls[2] != "pic" {
		t.Fatal(calls)
	}
}
