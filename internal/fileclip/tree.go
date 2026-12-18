// Package fileclip models a single explicit copy between the two desktops.
// A selection is a tree of regular files and directories. Local absolute paths
// never appear as names on the wire.
package fileclip

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxItems     = 100000
	MaxDepth     = 128
	MaxSelection = 4096
)

var (
	ErrName    = errors.New("unsupported path component")
	ErrLink    = errors.New("links and special files cannot be transferred")
	ErrLimit   = errors.New("selection exceeds transfer limits")
	ErrChanged = errors.New("source changed during copy")
	ErrEmpty   = errors.New("no files selected")
)

type Entry struct {
	Name     string
	Depth    int
	Folder   bool
	Size     int64
	Modified time.Time
	source   string
	identity fs.FileInfo
}

type Tree struct {
	Entries []Entry
	Bytes   int64
	Folders int
}

// A component must be unambiguous on both systems. In particular a Windows
// alternate data stream or a reserved device must never become a target.
func SafeName(name string) bool {
	if len(name) == 0 || len(name) > 255 || !utf8.ValidString(name) || strings.ContainsAny(name, "\\/:*?\"<>|") || strings.TrimRight(name, " .") != name {
		return false
	}
	for _, c := range name {
		if c < 32 {
			return false
		}
	}
	base, _, _ := strings.Cut(strings.ToUpper(name), ".")
	base = strings.TrimRight(base, " ")
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return false
	}
	if strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT") {
		if r := []rune(base[3:]); len(r) == 1 && strings.ContainsRune("123456789¹²³", r[0]) {
			return false
		}
	}
	return true
}

func Inspect(ctx context.Context, roots []string) (Tree, error) {
	var tree Tree
	if len(roots) == 0 {
		return tree, ErrEmpty
	}
	if len(roots) > MaxSelection {
		return tree, ErrLimit
	}
	names := make(map[string]bool)
	for _, raw := range roots {
		if !filepath.IsAbs(raw) {
			return Tree{}, ErrName
		}
		root := filepath.Clean(raw)
		top := filepath.Base(root)
		if !SafeName(top) {
			return Tree{}, ErrName
		}
		alias := top
		for i := 2; names[strings.ToUpper(alias)]; i++ {
			ext := filepath.Ext(top)
			alias = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(top, ext), i, ext)
		}
		names[strings.ToUpper(alias)] = true
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if !plain(info) {
				return fmt.Errorf("%w: %s", ErrLink, d.Name())
			}
			item := Entry{Name: d.Name(), Folder: info.IsDir(), Modified: info.ModTime(), source: p, identity: info}
			if p == root {
				item.Name = alias
			} else {
				item.Depth = 1 + strings.Count(p[len(root)+1:], string(filepath.Separator))
			}
			if item.Depth > MaxDepth || len(tree.Entries) >= MaxItems {
				return ErrLimit
			}
			if !SafeName(item.Name) {
				return fmt.Errorf("%w: %s", ErrName, item.Name)
			}
			if item.Folder {
				tree.Folders++
			} else {
				item.Size = info.Size()
				if item.Size < 0 || tree.Bytes+item.Size < tree.Bytes {
					return ErrLimit
				}
				tree.Bytes += item.Size
			}
			tree.Entries = append(tree.Entries, item)
			return nil
		})
		if err != nil {
			return Tree{}, err
		}
	}
	return tree, nil
}

// Recheck the selected object before reading and after streaming, including
// its identity so replacing a selected file with a link cannot change input.
func (e Entry) Stream(ctx context.Context, buf []byte, send func([]byte) error) error {
	if e.Folder || e.identity == nil || len(buf) == 0 {
		return ErrChanged
	}
	same := func(i fs.FileInfo, err error) bool {
		return err == nil && plain(i) && os.SameFile(i, e.identity) && i.Size() == e.Size && i.ModTime().Equal(e.Modified)
	}
	if !same(os.Lstat(e.source)) {
		return ErrChanged
	}
	f, err := os.Open(e.source)
	if err != nil {
		return err
	}
	defer f.Close()
	if !same(f.Stat()) {
		return ErrChanged
	}
	for left := e.Size; left > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.ReadFull(f, buf[:min(left, int64(len(buf)))])
		if err != nil {
			return err
		}
		if err := send(buf[:n]); err != nil {
			return err
		}
		left -= int64(n)
	}
	if !same(f.Stat()) {
		return ErrChanged
	}
	return ctx.Err()
}
