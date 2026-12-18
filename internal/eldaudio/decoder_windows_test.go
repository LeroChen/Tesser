package eldaudio

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

// Exercise the full compressed audio path with a synthesized tone. This
// test never opens the microphone or the system playback device.
func TestELDLoopback(t *testing.T) {
	a, err := load("../../resources/windows-amd64")
	if errors.Is(err, os.ErrNotExist) && os.Getenv("TESSER_REQUIRE_AUDIO") == "" {
		t.Skip("optional AAC runtime missing; run scripts/prepare-audio.ps1")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer windows.FreeLibrary(a.module)
	type buffers struct {
		count             int32
		data              *unsafe.Pointer
		id, size, element *int32
	}
	var open func(*uintptr, uint32, uint32) int32
	var set func(uintptr, int32, uint32) int32
	var encode func(uintptr, *buffers, *buffers, *[2]int32, *[4]int32) int32
	var closeEncoder func(*uintptr) int32
	var info func(uintptr, *[128]byte) int32
	for name, target := range map[string]any{"aacEncOpen": &open, "aacEncoder_SetParam": &set, "aacEncEncode": &encode, "aacEncClose": &closeEncoder, "aacEncInfo": &info} {
		addr, e := windows.GetProcAddress(a.module, name)
		if e != nil {
			t.Fatal(e)
		}
		purego.RegisterFunc(target, addr)
	}
	check := func(n int32) {
		t.Helper()
		if n != 0 {
			t.Fatalf("encoder error %#x", n)
		}
	}
	var h uintptr
	check(open(&h, 0, 2))
	defer closeEncoder(&h)
	for _, p := range [][2]uint32{{0x100, 39}, {0x103, 48000}, {0x106, 2}, {0x101, 128000}, {0x105, 480}, {0x104, 0}, {0x300, 0}} {
		check(set(h, int32(p[0]), p[1]))
	}
	check(encode(h, nil, nil, nil, nil))
	var conf [128]byte
	check(info(h, &conf))
	t.Logf("AAC-ELD ASC %x", conf[28:28+binary.LittleEndian.Uint32(conf[92:])])
	d, err := a.newDecoder(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var samples [960]int16
	var data [8192]byte
	desc := func(p unsafe.Pointer, id, size, el int32) *buffers { return &buffers{1, &p, &id, &size, &el} }
	in, out := desc(unsafe.Pointer(&samples[0]), 0, 1920, 2), desc(unsafe.Pointer(&data[0]), 3, 8192, 1)
	var frames, peak, crossings, last int
	for j := 0; j < 50; j++ {
		for i := 0; i < 480; i++ {
			v := int16(11000 * math.Sin(2*math.Pi*1000*float64(i)/48000))
			samples[2*i], samples[2*i+1] = v, v
		}
		var result [4]int32
		check(encode(h, in, out, &[2]int32{960, 0}, &result))
		if result[0] == 0 {
			continue
		}
		pcm, err := d.Decode(data[:result[0]])
		if err != nil {
			t.Fatal(err)
		}
		if len(pcm) != 1920 {
			t.Fatalf("unexpected frame length %d", len(pcm))
		}
		frames++
		for n := 0; n < len(pcm); n += 4 {
			x := int(int16(binary.LittleEndian.Uint16(pcm[n:])))
			peak = max(x, peak)
			if last <= 0 && x > 0 {
				crossings++
			}
			last = x
		}
	}
	t.Logf("%d frames, peak %d, %d positive zero crossings", frames, peak, crossings)
	if frames < 45 || peak < 5000 || crossings < 440 || crossings > 560 {
		t.Fatal("silent or distorted output")
	}
}
