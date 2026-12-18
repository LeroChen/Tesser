package fileclip

import (
	"io/fs"
	"syscall"
)

func plain(i fs.FileInfo) bool {
	attrs, ok := i.Sys().(*syscall.Win32FileAttributeData)
	return ok && attrs.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT == 0 && (i.IsDir() || i.Mode().IsRegular())
}
