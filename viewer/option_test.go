package viewer

import (
	"github.com/LeroChen/Tesser/viewer/keymap"
	"testing"
)

func TestMacOption(t *testing.T) {
	s := &Session{wake: make(chan struct{}, 1)}
	for _, tc := range []struct{ input, want uint32 }{{keymap.XK_Alt_L, 0xffe7}, {keymap.XK_Alt_R, 0xffe8}, {keymap.XK_Super_L, 0xffeb}, {keymap.XK_Control_L, 0xffe3}, {'c', 'c'}} {
		for _, down := range []bool{true, false} {
			s.Key(56, tc.input, down)
			in, ok := s.nextInput()
			if !ok || in.symbol != tc.want || in.keyCode != 56 || in.down != down {
				t.Fatalf("symbol %x down=%v got %x", tc.input, down, in.symbol)
			}
		}
	}
}
