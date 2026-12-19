// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// OLE asks for available formats when populating menus. Only GetData for
// CF_HDROP may resolve the selection. Run the data object in its own STA:
// even a synchronous shell client must not block MyGo's message loop.
var (
	clipboardOLE    = windows.NewLazySystemDLL("ole32.dll")
	initOLE         = clipboardOLE.NewProc("OleInitialize")
	uninitOLE       = clipboardOLE.NewProc("OleUninitialize")
	setOLE          = clipboardOLE.NewProc("OleSetClipboard")
	currentOLE      = clipboardOLE.NewProc("OleIsCurrentClipboard")
	disconnectOLE   = clipboardOLE.NewProc("CoDisconnectObject")
	enumFormats     = windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateStdEnumFmtEtc")
	clipboardOwner  = user32.NewProc("GetClipboardOwner")
	registerFormat  = user32.NewProc("RegisterClipboardFormatW")
	waitMessages    = user32.NewProc("MsgWaitForMultipleObjectsEx")
	peekMessage     = user32.NewProc("PeekMessageW")
	dispatchMessage = user32.NewProc("DispatchMessageW")
	clipboardKernel = windows.NewLazySystemDLL("kernel32.dll")
	allocGlobal     = clipboardKernel.NewProc("GlobalAlloc")
	lockGlobal      = clipboardKernel.NewProc("GlobalLock")
	unlockGlobal    = clipboardKernel.NewProc("GlobalUnlock")
	freeGlobal      = clipboardKernel.NewProc("GlobalFree")
	copyGlobal      = clipboardKernel.NewProc("RtlMoveMemory")
)

const (
	fileDrop      = 15
	hGlobal       = 1
	contentAspect = 1
	badFormat     = 0x80040064
	notImpl       = 0x80004001
	invalidPtr    = 0x80004003
	failedData    = 0x80004005
)

type formatEtc struct {
	format uint16
	device uintptr
	aspect uint32
	index  int32
	medium uint32
}

type storageMedium struct {
	kind            uint32
	handle, release uintptr
}

type FileOffer struct {
	owner atomic.Uintptr
}

// Current tracks ownership, not the clipboard sequence. Rendering even a
// non-file format can advance the latter without a new user copy.
func (o *FileOffer) Current() bool {
	h := o.owner.Load()
	if h == 0 {
		return false
	}
	actual, _, _ := clipboardOwner.Call()
	return h == actual
}

func (o *FileOffer) Serve(ctx context.Context, seq uint32, ready func(), files func() ([]string, error)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := initOLE.Call(0)
	if int32(hr) < 0 {
		return fmt.Errorf("OleInitialize: %#x", hr)
	}
	defer uninitOLE.Call()

	obj, err := newFileObject(func() ([]string, error) {
		if ctx.Err() != nil || !o.Current() {
			return nil, context.Canceled
		}
		paths, err := files()
		if ctx.Err() != nil || !o.Current() {
			return nil, context.Canceled
		}
		return paths, err
	})
	if err != nil {
		return err
	}
	defer obj.release()
	ptr := uintptr(unsafe.Pointer(&obj.data))
	// The prior owner may briefly hold the clipboard. Never retry over a
	// newer selection, and never flush an unrequested file representation.
	for attempt := 0; ; attempt++ {
		if ctx.Err() != nil || ClipboardSequence() != seq {
			return context.Canceled
		}
		hr, _, _ = setOLE.Call(ptr)
		if hr == 0 {
			break
		}
		if uint32(hr) != 0x800401d0 || attempt >= 4 {
			return fmt.Errorf("OleSetClipboard: %#x", hr)
		}
		time.Sleep(20 * time.Millisecond << attempt)
	}
	defer disconnectOLE.Call(ptr, 0)
	h, _, _ := clipboardOwner.Call()
	current, _, _ := currentOLE.Call(ptr)
	if current != 0 {
		return context.Canceled
	}
	if h == 0 {
		return errors.New("missing OLE clipboard owner")
	}
	o.owner.Store(h)
	defer o.owner.Store(0)
	if ctx.Err() == nil {
		ready()
	}
	for ctx.Err() == nil && o.Current() {
		if err := pumpClipboard(200); err != nil {
			return err
		}
	}
	if o.Current() {
		if current, _, _ := currentOLE.Call(ptr); current == 0 {
			setOLE.Call(0)
		}
	}
	return nil
}

func pumpClipboard(delay uintptr) error {
	// Wake for COM calls and periodically recheck cancellation. MSG is 48
	// bytes on Windows x64. No keyboard input belongs to this apartment.
	var msg struct {
		hwnd      uintptr
		id        uint32
		wp, lp    uintptr
		timestamp uint32
		x, y      int32
		private   uint32
	}
	result, _, err := waitMessages.Call(0, 0, delay, 0x04ff, 4)
	if uint32(result) == 0xffffffff {
		return err
	}
	for range 64 {
		ok, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
		if ok == 0 {
			break
		}
		if msg.id == 0x12 {
			return context.Canceled
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}

	return nil
}

// The two COM interface pointers share a single reference count. OLE
// holds them beyond the call to OleSetClipboard, so pin until final Release.
type fileInterface struct {
	table *[12]uintptr
	obj   *fileObject
}
type fileObject struct {
	data, async       fileInterface
	refs              atomic.Int32
	pin               runtime.Pinner
	asyncMode, active bool
	formats           []formatEtc
	files             func() ([]string, error)
}

func newFileObject(files func() ([]string, error)) (*fileObject, error) {
	o := &fileObject{files: files, asyncMode: true}
	for _, name := range []string{"", "Preferred DropEffect", "ExcludeClipboardContentFromMonitorProcessing", "CanIncludeInClipboardHistory", "CanUploadToCloudClipboard"} {
		id := uintptr(fileDrop)
		if name != "" {
			s, _ := windows.UTF16PtrFromString(name)
			id, _, _ = registerFormat.Call(uintptr(unsafe.Pointer(s)))
			if id == 0 {
				return nil, errors.New("cannot register clipboard format")
			}
		}
		o.formats = append(o.formats, formatEtc{format: uint16(id), aspect: contentAspect, index: -1, medium: hGlobal})
	}
	o.data = fileInterface{&fileTable, o}
	o.async = fileInterface{&asyncTable, o}
	o.refs.Store(1)
	o.pin.Pin(o)
	// Native references alone are not roots for Go's garbage collector.
	liveFileObjects.Store(o, struct{}{})
	return o, nil
}

var (
	liveFileObjects sync.Map
	unknownIID      = windows.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	dataIID         = windows.GUID{Data1: 0x10e, Data4: unknownIID.Data4}
	asyncIID        = windows.GUID{Data1: 0x3d8b0590, Data2: 0xf691, Data3: 0x11d2, Data4: [8]byte{0x8e, 0xa9, 0, 0x60, 0x97, 0xdf, 0x5b, 0xd4}}
	fileTable       = [12]uintptr{
		windows.NewCallback(fileQuery), windows.NewCallback(fileAddRef), windows.NewCallback(fileRelease),
		windows.NewCallback(fileGet), windows.NewCallback(func(_, _, _ uintptr) uintptr { return notImpl }),
		windows.NewCallback(fileCanGet), windows.NewCallback(func(_, _ uintptr, out *formatEtc) uintptr {
			if out != nil {
				out.device = 0
			}
			return notImpl
		}),
		windows.NewCallback(func(_, _, _, _ uintptr) uintptr { return notImpl }), windows.NewCallback(fileEnum),
		windows.NewCallback(func(_, _, _, _, _ uintptr) uintptr { return 0x80040003 }),
		windows.NewCallback(func(_, _ uintptr) uintptr { return 0x80040003 }),
		windows.NewCallback(func(_, _ uintptr) uintptr { return 0x80040003 }),
	}
	asyncTable = [12]uintptr{
		fileTable[0], fileTable[1], fileTable[2],
		windows.NewCallback(func(i *fileInterface, v uintptr) uintptr { i.obj.asyncMode = v != 0; return 0 }),
		windows.NewCallback(func(i *fileInterface, out *int32) uintptr { return fileBool(out, i.obj.asyncMode) }),
		windows.NewCallback(func(i *fileInterface, _ uintptr) uintptr { i.obj.active = true; return 0 }),
		windows.NewCallback(func(i *fileInterface, out *int32) uintptr { return fileBool(out, i.obj.active) }),
		windows.NewCallback(func(i *fileInterface, _, _, _ uintptr) uintptr { i.obj.active = false; return 0 }),
	}
)

func fileBool(out *int32, v bool) uintptr {
	if out == nil {
		return invalidPtr
	}
	*out = 0
	if v {
		*out = 1
	}
	return 0
}
func fileQuery(i *fileInterface, id *windows.GUID, out **fileInterface) uintptr {
	if id == nil || out == nil {
		return invalidPtr
	}
	switch *id {
	case unknownIID, dataIID:
		*out = &i.obj.data
	case asyncIID:
		*out = &i.obj.async
	default:
		*out = nil
		return 0x80004002
	}
	fileAddRef(i)
	return 0
}
func fileAddRef(i *fileInterface) uintptr  { return uintptr(i.obj.refs.Add(1)) }
func fileRelease(i *fileInterface) uintptr { return i.obj.release() }
func (o *fileObject) release() uintptr {
	n := o.refs.Add(-1)
	if n == 0 {
		liveFileObjects.Delete(o)
		o.pin.Unpin()
	}
	return uintptr(n)
}
func fileEnum(i *fileInterface, dir uintptr, out *uintptr) uintptr {
	if out == nil {
		return invalidPtr
	}
	*out = 0
	if dir != 1 {
		return notImpl
	}
	formats := i.obj.formats
	hr, _, _ := enumFormats.Call(uintptr(len(formats)), uintptr(unsafe.Pointer(&formats[0])), uintptr(unsafe.Pointer(out)))
	return hr
}
func fileCanGet(i *fileInterface, f *formatEtc) uintptr {
	if f == nil {
		return invalidPtr
	}
	if f.aspect != contentAspect || f.medium&hGlobal == 0 || f.index != -1 {
		return badFormat
	}
	for _, v := range i.obj.formats {
		if v.format == f.format {
			return 0
		}
	}
	return badFormat
}
func fileGet(i *fileInterface, f *formatEtc, m *storageMedium) uintptr {
	if m == nil {
		return invalidPtr
	}
	*m = storageMedium{}
	if hr := fileCanGet(i, f); hr != 0 {
		return hr
	}
	var data []byte
	switch f.format {
	case fileDrop:
		paths, err := i.obj.files()
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return 0x800704c7
			}
			return failedData
		}
		data, err = dropPaths(paths)
		if err != nil {
			return failedData
		}
	case i.obj.formats[1].format:
		data = []byte{1, 0, 0, 0} // DROPEFFECT_COPY
	default:
		data = make([]byte, 4)
	}
	h, _, _ := allocGlobal.Call(0x42, uintptr(len(data)))
	if h == 0 {
		return 0x8007000e
	}
	p, _, _ := lockGlobal.Call(h)
	if p == 0 {
		freeGlobal.Call(h)
		return failedData
	}
	copyGlobal.Call(p, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	unlockGlobal.Call(h)
	*m = storageMedium{kind: hGlobal, handle: h}
	return 0
}

// DROPFILES followed by a double-NUL-terminated UTF-16 path list.
func dropPaths(paths []string) ([]byte, error) {
	if len(paths) == 0 {
		return nil, errors.New("empty selection")
	}
	data := make([]byte, 20)
	binary.LittleEndian.PutUint32(data, 20)
	data[16] = 1
	for _, path := range paths {
		s, err := windows.UTF16FromString(path)
		if err != nil || !filepath.IsAbs(path) {
			return nil, errors.New("invalid file path")
		}
		for _, v := range s {
			data = binary.LittleEndian.AppendUint16(data, v)
		}
	}
	return append(data, 0, 0), nil
}
