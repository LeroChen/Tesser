package win32

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

var user32 = windows.NewLazySystemDLL("user32.dll")
var procGetDpiForWindow = user32.NewProc("GetDpiForWindow")
var guiInfo = user32.NewProc("GetGUIThreadInfo")

func InMoveSize() bool {
	var state struct {
		size, flags                               uint32
		active, focus, capture, menu, move, caret uintptr
		bounds                                    [4]int32
	}
	state.size = uint32(unsafe.Sizeof(state))
	ok, _, _ := guiInfo.Call(uintptr(windows.GetCurrentThreadId()), uintptr(unsafe.Pointer(&state)))
	return ok != 0 && state.flags&2 != 0
}
