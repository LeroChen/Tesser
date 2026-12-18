package win32

import "testing"

func TestMessageClassification(t *testing.T) {
	for n := uint32(0); n < 0x400; n++ {
		m := keyMessage{kind: n, vk: 91, flags: 0x15b0001, timestamp: 23}
		if m.keyboard() != (n == 256 || n == 257 || n == 260 || n == 261) {
			t.Fatal(n)
		}
		if m.keyboard() {
			e := m.event()
			if !e.Extended || e.Scan != 91 || e.Time != 23 || e.Up != (n%2 == 1) {
				t.Fatal(e)
			}
		}
	}
}
