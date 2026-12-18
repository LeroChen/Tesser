package mf

import (
	"fmt"
	"golang.org/x/sys/windows"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	platform     = windows.NewLazySystemDLL("mfplat.dll")
	ole          = windows.NewLazySystemDLL("ole32.dll")
	initialize   = ole.NewProc("CoInitializeEx")
	uninitialize = ole.NewProc("CoUninitialize")
	freeTask     = ole.NewProc("CoTaskMemFree")
	startMF      = sync.OnceValue(func() error {
		p := platform.NewProc("MFStartup")
		if err := p.Find(); err != nil {
			return err
		}
		r, _, _ := p.Call(0x20070, 0)
		return status(r).check("MFStartup")
	})
)

type status uint32

func (s status) check(op string) error {
	if int32(s) >= 0 {
		return nil
	}
	return fmt.Errorf("%s returned HRESULT 0x%08x", op, uint32(s))
}
func initThreadCOM() (bool, error) {
	r, _, _ := initialize.Call(0, 0)
	if e := status(r).check("CoInitializeEx"); e != nil && status(r) != 0x80010106 {
		return false, e
	}
	return int32(r) >= 0, startMF()
}
func leaveApartment() { uninitialize.Call() }
func apartment(run func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	joined, e := initThreadCOM()
	if joined {
		defer leaveApartment()
	}
	if e != nil {
		return e
	}
	return run()
}

func uuid(value string) windows.GUID {
	g, e := windows.GUIDFromString("{" + value + "}")
	if e != nil {
		panic(e)
	}
	return g
}

// Native interfaces are owned by the caller until drop. Only the shared
// D3D devices survive the decoder apartment which created a transform.
type object struct{ vtable *[64]uintptr }

//go:uintptrescapes
func (o *object) invoke(slot int, params ...uintptr) status {
	var argv [12]uintptr
	argv[0] = uintptr(unsafe.Pointer(o))
	copy(argv[1:], params)
	hr, _, _ := syscall.SyscallN(o.vtable[slot], argv[:1+len(params)]...)
	runtime.KeepAlive(o)
	return status(hr)
}
func (o *object) drop() {
	if o != nil {
		o.invoke(2)
	}
}
func (o *object) as(id windows.GUID) *object {
	var found *object
	if int32(o.invoke(0, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&found)))) < 0 {
		return nil
	}
	return found
}
func (o *object) number(key windows.GUID, otherwise uint32) uint32 {
	var n uint32
	if int32(o.invoke(7, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&n)))) < 0 {
		return otherwise
	}
	return n
}
func (o *object) name() string {
	var address *uint16
	var length uint32
	if int32(o.invoke(13, uintptr(unsafe.Pointer(&friendly)), uintptr(unsafe.Pointer(&address)), uintptr(unsafe.Pointer(&length)))) < 0 || address == nil {
		return ""
	}
	defer freeTask.Call(uintptr(unsafe.Pointer(address)))
	return windows.UTF16ToString(unsafe.Slice(address, length))
}
func (o *object) setID(key, value windows.GUID) error {
	return o.invoke(24, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value))).check("IMFAttributes.SetGUID")
}
