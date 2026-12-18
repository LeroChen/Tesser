//go:build !windows

package win32

import "image"

type Cursor struct{}

func (*Cursor) Show(uintptr, *image.RGBA, image.Point, float32) bool { return false }
func (*Cursor) Hide()                                                {}
func (*Cursor) Close()                                               {}
