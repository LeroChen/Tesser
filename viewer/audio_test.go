package viewer

import (
	"testing"
)

func TestHPAudioMuted(t *testing.T) {
	s := &Session{}
	a := newPCMBuffer(48000, 2, &s.muted)
	defer a.close()
	s.SetMuted(true)
	a.write([]byte{0, 0x40, 0, 0xc0})
	buf := make([]float32, 2)
	if n, err := a.Read(buf); err != nil || n != 2 || buf[0] != 0 || buf[1] != 0 {
		t.Fatalf("muted: %d samples %v, err %v", n, buf[:n], err)
	}
	s.SetMuted(false)
	a.write([]byte{0, 0x40, 0, 0xc0})
	if n, err := a.Read(buf); err != nil || n != 2 || buf[0] != 0.5 || buf[1] != -0.5 {
		t.Fatalf("unmuted: %d samples %v, err %v", n, buf[:n], err)
	}
}

func TestPCMPlayerFixedCapacity(t *testing.T) {
	p := newPCMBuffer(48000, 2, nil)
	defer p.close()

	// 100 stereo frames = 400 bytes = 200 float32 samples.
	chunk := make([]byte, 100*p.channels*2)
	for i := 0; i < len(chunk); i += 2 {
		chunk[i], chunk[i+1] = 0, 0x20
	}
	readBuf := make([]float32, 200)
	// First write+read establishes initial capacity.
	p.write(chunk)
	if n, err := p.Read(readBuf); err != nil || n != 200 {
		t.Fatalf("initial read: n=%d err=%v", n, err)
	}
	if p.queued != 0 {
		t.Fatalf("len after full drain = %d, want 0", p.queued)
	}
	initialCap := cap(p.buf)

	// Repeat many partial + full reads: capacity must not drift upward.
	half := make([]float32, 100)
	for range 200 {
		p.write(chunk)
		if n, err := p.Read(half); err != nil || n != 100 {
			t.Fatalf("partial read: n=%d err=%v", n, err)
		}
		if n, err := p.Read(half); err != nil || n != 100 {
			t.Fatalf("second read: n=%d err=%v", n, err)
		}
	}
	if p.queued != 0 {
		t.Fatalf("len after loop = %d, want 0", p.queued)
	}
	if cap(p.buf) != initialCap {
		t.Fatalf("backing array drifted: cap=%d, want %d", cap(p.buf), initialCap)
	}
}

// SetBackground is remembered on a Standard session too, which has no
// video to limit.
func TestSetBackgroundStandard(t *testing.T) {
	s := &Session{}
	s.SetBackground(true)
	if !s.Background() {
		t.Fatal("not in the background")
	}
	s.SetBackground(false)
	if s.Background() {
		t.Fatal("still in the background")
	}
}
