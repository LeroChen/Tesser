//go:build !windows

package fileclip

import "io/fs"

func plain(i fs.FileInfo) bool { return i.IsDir() || i.Mode().IsRegular() }
