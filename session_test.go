package main

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"

	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/viewer"
)

func TestLateSessionCallbacks(t *testing.T) {
	d := newDesk("", sample())
	d.state.Set(live)
	old, current := &viewer.Session{}, &viewer.Session{}
	d.session = old
	d.bindSession(old, "mac-mini.local")
	d.session = current
	d.dynamic = true
	old.OnName("Stale")
	old.OnResizeRefused()
	old.OnMediaFallback(rfb.ErrMediaNotArrived)
	if d.session != current || !d.dynamic || d.cfg.Computers["mac-mini.local"].Name != "Mac mini" {
		t.Fatal("old session modified current state")
	}
	d.bindSession(current, "mac-mini.local")
	d.resizeTimer = time.NewTimer(time.Hour)
	current.OnResizeRefused()
	if d.resizeTimer != nil || d.dynamic {
		t.Fatal("pending resize survived refusal")
	}
}

func TestResizeRefusalRestoresFrameAndAllowsRetry(t *testing.T) {
	d := newDesk("", sample())
	d.state.Set(live)
	d.session = &viewer.Session{OriginalSize: image.Pt(2560, 1440)}
	d.bindSession(d.session, d.addr.Peek())
	d.density = 1
	hd, uhd := displayChoice("1920x1080"), displayChoice("3840x2160")
	d.selectDisplay(hd)
	d.observeFrameSize(hd.pixels)
	d.selectDisplay(uhd)
	d.session.OnResizeRefused()
	if d.resolution.Peek() != hd.title || d.framePixels != hd.pixels || !d.changeDisplay(uhd.pixels, 1) {
		t.Fatal("lost last working resolution or blocked retry")
	}
	d.selectDisplay(displayChoice(windowMode))
	custom := image.Pt(1580, 1000)
	d.changeDisplay(custom, 1)
	d.observeFrameSize(custom)
	d.changeDisplay(uhd.pixels, 2)
	d.session.OnResizeRefused()
	if d.dynamic || d.density != 1 || d.resolution.Peek() != "当前画面   1580 × 1000" || !d.changeDisplay(uhd.pixels, 2) {
		t.Fatal("failed dynamic resize did not fall back to the visible pixels")
	}
}

func TestCancelledConnection(t *testing.T) {
	d := newDesk("", sample())
	var req connectionRequest
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d.connect(ctx, 0, req, nil, func(func()) { t.Fatal("posted from cancelled attempt") })
	if _, err := req.dial(context.Background(), testVault{}, nil); !errors.Is(err, errSavedPassword) {
		t.Fatal("unavailable credential must stop before network access")
	}
}
