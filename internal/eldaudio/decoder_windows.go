// Package eldaudio decodes the raw AAC-ELD access units of the remote
// system audio stream. No system codecs, installers or search-path lookup.
package eldaudio

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

const library = "libfdk-aac-2.dll"
const digest = "7bfcf9e19e25d799b14369109eb8a9a8b891d35df57b68258bb52270fc743191"

type streamInfo struct{ rate, frames, channels int32 }
type api struct {
	module windows.Handle
	open   func(int32, uint32) uintptr
	config func(uintptr, **byte, *uint32) int32
	fill   func(uintptr, **byte, *uint32, *uint32) int32
	decode func(uintptr, *int16, int32, uint32) int32
	info   func(uintptr) *streamInfo
	close  func(uintptr)
}

func load(dir string) (*api, error) {
	path, err := filepath.Abs(filepath.Join(dir, library))
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		return nil, errors.New("unexpected audio codec hash")
	}
	h, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return nil, err
	}
	a := &api{module: h}
	for name, target := range map[string]any{"Open": &a.open, "ConfigRaw": &a.config, "Fill": &a.fill, "DecodeFrame": &a.decode, "GetStreamInfo": &a.info, "Close": &a.close} {
		addr, err := windows.GetProcAddress(h, "aacDecoder_"+name)
		if err != nil {
			windows.FreeLibrary(h)
			return nil, err
		}
		purego.RegisterFunc(target, addr)
	}
	return a, nil
}

var system = sync.OnceValues(func() (*api, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return load(filepath.Dir(exe))
})

// Decoder is owned by a single audio goroutine. Output remains valid
// until the next call. Keep capacity for a maximum multichannel AAC frame
// even though the player only accepts negotiated 48 kHz stereo.
type Decoder struct {
	api     *api
	handle  uintptr
	samples [8 * 2048]int16
}

func Open(asc []byte) (*Decoder, error) {
	a, err := system()
	if err != nil {
		return nil, err
	}
	return a.newDecoder(asc)
}

func (a *api) newDecoder(asc []byte) (*Decoder, error) {
	if len(asc) == 0 {
		asc = []byte{0xf8, 0xe6, 0x50, 0x00}
	} // AOT 39, 48k, stereo, 480 frames
	h := a.open(0, 1) // TT_MP4_RAW, one layer
	if h == 0 {
		return nil, errors.New("AAC-ELD open failed")
	}
	p, n := &asc[0], uint32(len(asc))
	status := a.config(h, &p, &n)
	runtime.KeepAlive(asc)
	if status != 0 {
		a.close(h)
		return nil, fmt.Errorf("AAC-ELD config %#x", status)
	}
	return &Decoder{api: a, handle: h}, nil
}

func (d *Decoder) Close() {
	if d.handle != 0 {
		d.api.close(d.handle)
		d.handle = 0
	}
}

func (d *Decoder) Decode(au []byte) ([]byte, error) {
	if d.handle == 0 || len(au) == 0 || len(au) > 65535 {
		return nil, errors.New("invalid audio unit")
	}
	p, n := &au[0], uint32(len(au))
	left := n
	status := d.api.fill(d.handle, &p, &n, &left)
	runtime.KeepAlive(au)
	if status != 0 || left != 0 {
		return nil, fmt.Errorf("AAC-ELD input %#x (%d left)", status, left)
	}
	status = d.api.decode(d.handle, &d.samples[0], int32(len(d.samples)), 0)
	if status == 0x1002 {
		return nil, nil
	} // AAC_DEC_NOT_ENOUGH_BITS
	if status != 0 {
		return nil, fmt.Errorf("AAC-ELD frame %#x", status)
	}
	i := d.api.info(d.handle)
	if i == nil || i.rate != 48000 || i.channels != 2 || i.frames <= 0 || i.frames > 2048 {
		return nil, errors.New("unexpected PCM format")
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&d.samples[0])), int(i.frames)*4), nil
}
