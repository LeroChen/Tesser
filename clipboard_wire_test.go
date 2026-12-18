package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"github.com/LeroChen/Tesser/internal/ardtest"
	"github.com/LeroChen/Tesser/internal/mf"
	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/rfb/apple"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"net"
	"testing"
	"time"
)

// This exercises the real writer and framing without opening the host clipboard.
func TestEncryptedWindowsPasteAndWheel(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	observed := make(chan []byte, 32)
	go func() {
		peer, e := listener.Accept()
		if e == nil {
			ardtest.ObserveInput(peer, observed)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	conn, err := viewer.Connect(ctx, listener.Addr().String(), rfb.Options{Password: ardtest.Login, HighPerformance: &rfb.HighPerformance{AudioOff: true}}, mf.Software, func(f func()) { f() })
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	go conn.Run()
	for !conn.Encrypted() {
		select {
		case <-ctx.Done():
			t.Fatal("handshake timeout")
		case <-time.After(time.Millisecond):
		}
	}
	const value = "文稿 ✓"
	const ctrl = keymap.XK_Control_L
	const cmd = keymap.XK_Super_L
	var keys clipboardKeys
	for _, sym := range []int{ctrl, 'v', -'v', -ctrl} {
		k := uint32(max(sym, -sym))
		keys.forward(keymap.Event{Down: sym > 0, Code: k, KeySym: k}, true, func(uint32) bool { conn.PreparePaste(value, "", nil); return true }, conn.Key)
	}
	conn.ScrollBurst(1, 120, 60, -2)
	next := func() []byte {
		select {
		case p := <-observed:
			return p
		case <-ctx.Done():
			t.Fatal("timed out waiting for input")
			return nil
		}
	}
	for _, symbol := range []int{ctrl, -ctrl, 0, cmd, 'v', -'v', -cmd, ctrl, -ctrl} {
		packet := next()
		if symbol == 0 {
			if packet[0] != 31 {
				t.Fatalf("expected pasteboard before Cmd+V, received %d", packet[0])
			}
			item, e := apple.ReadSelection(bytes.NewReader(packet[16:]), int(binary.BigEndian.Uint32(packet[8:])), 1024, 0)
			if e != nil || item.Text != value {
				t.Fatalf("pasteboard mismatch %q %v", item.Text, e)
			}
			continue
		}
		if packet[0] != 4 || int(binary.BigEndian.Uint32(packet[4:])) != max(symbol, -symbol) || (packet[1] != 0) != (symbol > 0) {
			t.Fatalf("expected key %d got %x", symbol, packet)
		}
	}
	for _, mask := range []byte{9, 1, 9, 1} {
		if got := next(); !bytes.Equal(got, []byte{5, mask, 0, 120, 0, 60}) {
			t.Fatalf("wheel %x", got)
		}
	}
}
