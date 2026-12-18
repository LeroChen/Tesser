// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"image"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	cursorGDI      = windows.NewLazySystemDLL("gdi32.dll")
	cursorControls = windows.NewLazySystemDLL("comctl32.dll")
	createDIB      = cursorGDI.NewProc("CreateDIBSection")
	createMask     = cursorGDI.NewProc("CreateBitmap")
	deleteBitmap   = cursorGDI.NewProc("DeleteObject")
	newIcon        = user32.NewProc("CreateIconIndirect")
	freeIcon       = user32.NewProc("DestroyIcon")
	setPointer     = user32.NewProc("SetCursor")
	currentPointer = user32.NewProc("GetCursor")
	loadPointer    = user32.NewProc("LoadCursorW")
	findSurface    = user32.NewProc("FindWindowExW")
	addCursorProc  = cursorControls.NewProc("SetWindowSubclass")
	delCursorProc  = cursorControls.NewProc("RemoveWindowSubclass")
	nextCursorProc = cursorControls.NewProc("DefSubclassProc")
	cursorProc     = syscall.NewCallback(surfaceCursor)
)

// Only attached to our own MyGo canvas while the remote desktop is hovered.
// The reference is a Windows HCURSOR, never a Go pointer.
func surfaceCursor(hwnd, msg, wp, lp, id, ref uintptr) uintptr {
	if msg == 0x20 && uint16(lp) == 1 { // WM_SETCURSOR, HTCLIENT
		setPointer.Call(ref)
		return 1
	}
	if msg == 0x82 { // WM_NCDESTROY
		delCursorProc.Call(hwnd, id, id)
	}
	r, _, _ := nextCursorProc.Call(hwnd, msg, wp, lp)
	return r
}

// Cursor belongs to the UI thread. Reuse its HCURSOR across mouse moves
// and video frames, rebuilding only for a new shape, hotspot or scale.
type Cursor struct {
	surface, handle uintptr
	pixels          *image.RGBA
	hot, size, tip  image.Point
	active          bool
}

func (c *Cursor) Show(parent uintptr, img *image.RGBA, hot image.Point, scale float32) bool {
	if img == nil || img.Rect.Empty() || scale <= 0 || parent == 0 {
		c.Hide()
		return false
	}
	if c.surface == 0 {
		name, _ := syscall.UTF16PtrFromString("MyGoSurface")
		c.surface, _, _ = findSurface.Call(parent, 0, uintptr(unsafe.Pointer(name)), 0)
		if c.surface == 0 {
			return false
		}
	}
	// The same logical size may move to a display with a different DPI.
	dpi, _, _ := procGetDpiForWindow.Call(c.surface)
	scale *= float32(max(dpi, 96)) / 96
	size, tip := CursorGeometry(img.Rect.Size(), hot, scale)
	changed := img != c.pixels || hot != c.hot || size != c.size || tip != c.tip
	if c.active && !changed {
		return true
	}
	next := c.handle
	if changed {
		next = makeCursor(img, hot, scale)
		if next == 0 {
			c.Hide()
			return false
		}
	}
	// Using the same subclass ID updates its reference in place. Switch
	// directly to the new handle before disposing of the old one.
	ok, _, _ := addCursorProc.Call(c.surface, cursorProc, cursorProc, next)
	if ok == 0 {
		if changed {
			freeIcon.Call(next)
		}
		c.Hide()
		return false
	}
	previous := c.handle
	c.active = true
	c.handle, c.pixels, c.hot, c.size, c.tip = next, img, hot, size, tip
	setPointer.Call(next)
	if changed && previous != 0 {
		freeIcon.Call(previous)
	}
	return true
}

func (c *Cursor) Hide() {
	if !c.active {
		return
	}
	c.active = false
	delCursorProc.Call(c.surface, cursorProc, cursorProc)
	if h, _, _ := currentPointer.Call(); h == c.handle {
		arrow, _, _ := loadPointer.Call(0, 32512)
		setPointer.Call(arrow)
	}
}

func (c *Cursor) Close() {
	c.Hide()
	if c.handle != 0 {
		freeIcon.Call(c.handle)
	}
	*c = Cursor{}
}

func makeCursor(img *image.RGBA, hot image.Point, scale float32) uintptr {
	pointer, tip := RasterCursor(img, hot, scale)
	w, h := pointer.Rect.Dx(), pointer.Rect.Dy()
	// BITMAPINFOHEADER, top-down 32-bit BGRA.
	header := [10]int32{40, int32(w), -int32(h), 1 | 32<<16}
	var bits unsafe.Pointer
	col, _, _ := createDIB.Call(0, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if col == 0 {
		return 0
	}
	defer deleteBitmap.Call(col)
	if bits == nil {
		return 0
	}
	mask, _, _ := createMask.Call(uintptr(w), uintptr(h), 1, 1, 0)
	if mask == 0 {
		return 0
	}
	defer deleteBitmap.Call(mask)
	pix := unsafe.Slice((*byte)(bits), w*h*4)
	for y := range h {
		row := pointer.Pix[y*pointer.Stride:][:w*4]
		dst := pix[y*w*4:][:w*4]
		for x := 0; x < len(row); x += 4 {
			dst[x], dst[x+1], dst[x+2], dst[x+3] = row[x+2], row[x+1], row[x], row[x+3]
		}
	}
	info := struct {
		icon, x, y  uint32
		mask, color uintptr
	}{0, uint32(tip.X), uint32(tip.Y), mask, col}
	handle, _, _ := newIcon.Call(uintptr(unsafe.Pointer(&info)))
	return handle
}
