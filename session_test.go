package main

import (
	"context"
	"errors"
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
