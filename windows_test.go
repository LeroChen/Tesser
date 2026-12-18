// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"context"
	"encoding/binary"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/LeroChen/Tesser/internal/ardtest"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"github.com/egoist/mygo/ui"
)

func TestSessionLibrary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	root := newDesk(path, sample())
	root.store = testVault{}
	g := newWindowSet(root)
	tt := ui.NewTester(root.view, 1056, 692)
	defer tt.Close()
	tt.Frame()
	a, b := root.cfg.Servers[0], root.cfg.Servers[1]
	one, fresh := g.reserve(connectionRequest{host: a, user: "test-one"})
	if !fresh {
		t.Fatal("first window not registered")
	}
	if same, newWindow := g.reserve(connectionRequest{host: "ard://MAC-MINI.local:5900"}); newWindow || same != one {
		t.Fatal("duplicate endpoint")
	}
	two, _ := g.reserve(connectionRequest{host: b, user: "test-two"})
	one.state.Set(live)
	snap(t, tt, "multi")
	if !tt.HasText("已连接") || !tt.HasText("连接中") || root.state.Peek() != home || len(g.sessions) != 2 {
		t.Fatal(tt.Texts())
	}
	pressControl(t, tt, "切回 Mac mini")
	root.launch(connectArgs(b))
	if root.page.Peek() != "library" || len(g.sessions) != 2 {
		t.Fatal("duplicate navigation")
	}
	one.resolution.Set(windowMode)
	one.full.Set(false)
	one.clipSync.Set(false)
	one.showStats.Set(true)
	one.save()
	if root.resolution.Peek() == windowMode || two.resolution.Peek() == windowMode || !two.full.Peek() || !two.clipSync.Peek() || two.showStats.Peek() {
		t.Fatal("cross-window preference leak")
	}
	root.record(b, "test-two", true, "dummy-two")
	root.record(a, "test-one", true, "dummy-one")
	root.save()
	restored := savedConfig(t, path)
	if restored.Computers[a].Username != "test-one" || restored.Computers[b].Username != "test-two" {
		t.Fatal("stale library overwrite")
	}
	root.edit(a)
	root.draftHost.Set("changed.local")
	root.commitDevice()
	if root.notice.Peek() == "" || root.removeDevice(a) == nil {
		t.Fatal("active host changed")
	}
	root.showLibrary("全部设备")
	g.detach(one)
	tt.Frame()
	if root.remoteFor(b) != two || root.remoteFor(a) != nil || tt.HasText("已连接") {
		t.Fatal("sibling not preserved")
	}
	again, _ := g.reserve(connectionRequest{host: a})
	g.detach(one)
	if root.remoteFor(a) != again {
		t.Fatal("stale detach removed a new window")
	}
	two.state.Set(live)
	tt.Resize(740, 612)
	tt.SetDark(true)
	snap(t, tt, "multi-dark")
	if len(tt.Untracked()) > 0 {
		t.Fatal(tt.Untracked())
	}
}

func TestSessionToolbar(t *testing.T) {
	root := newDesk("", sample())
	g := newWindowSet(root)
	d, _ := g.reserve(connectionRequest{host: root.cfg.Servers[0]})
	d.state.Set(live)
	d.toolbar.Set(true)
	d.full.Set(false)
	tt := ui.NewTester(d.view, 1056, 660)
	defer tt.Close()
	snap(t, tt, "session-controls")
	if !tt.HasText("设备库") || !tt.HasText("Mac mini") {
		t.Fatal(tt.Texts())
	}
	root.edit(d.addr.Peek())
	root.draftName.Set("Studio")
	root.commitDevice()
	tt.Frame()
	if !tt.HasText("Studio") {
		t.Fatal("toolbar kept old title", tt.Texts())
	}
	for _, width := range []float32{840, 820, 620, 485, 364} {
		tt.Resize(width, 300)
		tt.Frame()
		if r, ok := tt.Find("断开"); !ok || r.X+r.W > width || r.X < 0 {
			t.Fatalf("at %.0f: %v", width, r)
		}
	}
}

func TestConcurrentLoopbackSessions(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	root := newDesk("", sample())
	root.store = testVault{}
	g := newWindowSet(root)
	type peer struct {
		view  *desk
		input chan []byte
		done  chan struct{}
	}
	open := func() peer {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		events := make(chan []byte, 32)
		go func() {
			c, err := l.Accept()
			if err == nil {
				defer c.Close()
				ardtest.ObserveInput(c, events)
			}
		}()
		h := l.Addr().String()
		target, err := viewer.ParseURL(h)
		if err != nil {
			t.Fatal(err)
		}
		user, pass, _ := ardtest.Login()
		req := connectionRequest{host: h, target: target, user: user, password: pass}
		d, _ := g.reserve(req)
		conn, err := req.dial(ctx, d.store, func(f func()) { f() })
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(conn.Close)
		done := make(chan struct{})
		go func() { defer close(done); conn.Run() }()
		for !conn.Encrypted() {
			select {
			case <-ctx.Done():
				t.Fatal("handshake timeout")
			case <-time.After(time.Millisecond):
			}
		}
		d.session = conn
		d.state.Set(live)
		return peer{d, events, done}
	}
	one, two := open(), open()
	expect := func(p peer, sym uint32, down bool) {
		t.Helper()
		select {
		case packet := <-p.input:
			if len(packet) != 8 || packet[0] != 4 || binary.BigEndian.Uint32(packet[4:]) != sym || (packet[1] != 0) != down {
				t.Fatalf("misrouted key %x", packet)
			}
		case <-ctx.Done():
			t.Fatal("input timeout")
		}
	}
	key := keymap.WinKey{VK: 0x70, Scan: 0x3b}
	g.focus(one.view)
	if !one.view.key(key) || two.view.key(key) {
		t.Fatal("first routing")
	}
	expect(one, keymap.XK_F1, true)
	one.view.clip.arm(time.Now(), 1, true)
	g.focus(two.view)
	expect(one, keymap.XK_F1, false)
	if one.view.clip.fileGesture() || one.view.key(key) || !two.view.key(key) {
		t.Fatal("second routing or stale clipboard")
	}
	expect(two, keymap.XK_F1, true)
	one.view.shutdown()
	g.detach(one.view)
	select {
	case <-one.done:
	case <-ctx.Done():
		t.Fatal("first session still running")
	}
	key.Up = true
	if !two.view.key(key) {
		t.Fatal("closing first released second")
	}
	expect(two, keymap.XK_F1, false)
	two.view.shutdown()
	g.detach(two.view)
	select {
	case <-two.done:
	case <-ctx.Done():
		t.Fatal("second session still running")
	}
	if len(g.sessions) != 0 || g.input != nil {
		t.Fatal("stale session")
	}
}
