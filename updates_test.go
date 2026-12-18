// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func testUpdates(t *testing.T, u *updateManager) func() {
	t.Helper()
	queue := make(chan func(), 8)
	u.ctx, u.cancel = context.WithCancel(context.Background())
	u.post = func(fn func()) { queue <- fn }
	u.status.Set(updateStatus{phase: updateIdle, detail: "从 GitHub 获取稳定版本"})
	u.check = func(context.Context) (*mygo.Update, error) { return &mygo.Update{Version: "0.0.2"}, nil }
	u.install = func(_ context.Context, _ *mygo.Update, progress func(int64, int64)) error {
		progress(1, 2)
		progress(2, 2)
		return nil
	}
	t.Cleanup(u.stop)
	return func() {
		t.Helper()
		select {
		case fn := <-queue:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("update stalled")
		}
	}
}

func TestUpdatePreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	d := newDesk(path, sample())
	tt := ui.NewTester(d.view, 1056, 780)
	defer tt.Close()
	tt.Frame()
	pressControl(t, tt, "设置")
	if !tt.HasText("此版本未启用在线更新") {
		t.Fatal(tt.Texts())
	}
	u := d.updates
	next := testUpdates(t, u)
	snap(t, tt, "channel")
	pressControl(t, tt, "自动更新")
	if savedConfig(t, path).AutoUpdate || u.auto.Peek() {
		t.Fatal("auto update opt-out not saved")
	}
	u.run(true)
	if u.status.Peek().phase != updateIdle {
		t.Fatal("background update while disabled")
	}
	pressControl(t, tt, "检查更新")
	next()
	tt.Frame()
	if u.status.Peek().phase != updateAvailable {
		t.Fatal(u.status.Peek())
	}
	pressControl(t, tt, "下载并安装")
	next()
	if u.status.Peek().detail != "正在下载 0.0.2 · 50%" {
		t.Fatal(u.status.Peek())
	}
	next()
	next()
	if u.status.Peek().phase != updateReady {
		t.Fatal(u.status.Peek())
	}
}

func TestAutoUpdate(t *testing.T) {
	u := newUpdates(true)
	next := testUpdates(t, u)
	u.run(true)
	u.run(false)
	next()
	if u.status.Peek().phase != updateInstalling {
		t.Fatal("automatic install not started")
	}
	next()
	next()
	next()
	u.run(true)
	if u.status.Peek().phase != updateReady {
		t.Fatal(u.status.Peek())
	}
}

func TestUpdateFailureAndRetry(t *testing.T) {
	u := newUpdates(true)
	next := testUpdates(t, u)
	u.install = func(context.Context, *mygo.Update, func(int64, int64)) error { return errors.New("invalid signature") }
	u.run(true)
	next()
	next()
	if u.status.Peek().phase != updateIdle {
		t.Fatal("failed installation not retryable")
	}
	u.check = func(context.Context) (*mygo.Update, error) { return nil, nil }
	u.run(false)
	next()
	if u.status.Peek().detail != "已是最新版本" {
		t.Fatal(u.status.Peek())
	}
}

func TestCancelUpdateOnExit(t *testing.T) {
	u := newUpdates(true)
	next := testUpdates(t, u)
	u.check = func(ctx context.Context) (*mygo.Update, error) { <-ctx.Done(); return nil, ctx.Err() }
	u.run(true)
	u.stop()
	next()
	if u.status.Peek().phase == updateInstalling {
		t.Fatal("installed during shutdown")
	}
}
