package fileclip

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// A nil Progress disables transfer notifications.
type Progress func(sent, total int64)

func (p Progress) report(sent, total int64) {
	if p != nil {
		p(sent, total)
	}
}

// ReceiveBudget spans every sequential tree in one clipboard operation.
// Announced totals are advisory. Charge each entry before creating it.
type ReceiveBudget struct {
	items, roots int
}

func (b *ReceiveBudget) Fits(files, folders uint64) bool {
	left := uint64(MaxItems - b.items)
	return files <= left && folders <= left-files
}

func (b *ReceiveBudget) Take(root bool) error {
	if b.items >= MaxItems || root && b.roots >= MaxSelection {
		return ErrLimit
	}
	b.items++
	if root {
		b.roots++
	}
	return nil
}

type Channel interface {
	SendTree(context.Context, Tree, string, func(int64)) error
	ReceiveTree(context.Context, string, string, *ReceiveBudget, Progress) ([]string, error)
}

func Upload(ctx context.Context, link Channel, user string, paths []string, progress Progress) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !SafeName(user) || strings.HasPrefix(user, ".") || strings.ContainsAny(user, "@\\/") {
		return "", ErrName
	}
	t, err := Inspect(ctx, paths)
	if err != nil {
		return "", err
	}
	// ARD takes the destination directory. Each top-level item already
	// carries its own name, including user-selected folders.
	dest := path.Join("/Users", user, "Downloads")
	progress.report(0, t.Bytes)
	err = link.SendTree(ctx, t, dest, func(done int64) { progress.report(done, t.Bytes) })
	if err != nil {
		return "", err
	}
	return dest, nil
}

type Batch struct {
	base, dir string
	Paths     []string
}

// Discard only a directory allocated by Download for this job. The caller
// transfers ownership to the clipboard on success and never deletes sources.
func (b Batch) Discard() {
	if b.dir == "" || !filepath.IsAbs(b.dir) || filepath.Dir(b.dir) != b.base || !strings.HasPrefix(filepath.Base(b.dir), "copy-") {
		return
	}
	root, err := os.OpenRoot(b.base)
	if err == nil {
		defer root.Close()
		_ = root.RemoveAll(filepath.Base(b.dir))
	}
}

func ValidateSelection(paths []string) error {
	if len(paths) == 0 {
		return ErrEmpty
	}
	if len(paths) > MaxSelection {
		return ErrLimit
	}
	for _, src := range paths {
		if !path.IsAbs(src) || path.Clean(src) != src || len(src) > 4095 || !SafeName(path.Base(src)) || strings.ContainsRune(src, 0) {
			return ErrName
		}
	}
	return nil
}

func Download(ctx context.Context, link Channel, base string, paths []string, progress Progress) (Batch, error) {
	if err := ValidateSelection(paths); err != nil {
		return Batch{}, err
	}
	if err := ctx.Err(); err != nil {
		return Batch{}, err
	}
	if !filepath.IsAbs(base) {
		return Batch{}, ErrName
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		return Batch{}, err
	}
	dir, err := os.MkdirTemp(base, "copy-")
	if err != nil {
		return Batch{}, err
	}
	batch := Batch{dir: dir, base: filepath.Clean(base)}
	committed := false
	defer func() {
		if !committed {
			batch.Discard()
		}
	}()
	var budget ReceiveBudget
	var previous int64
	for i, src := range paths {
		if err := ctx.Err(); err != nil {
			return Batch{}, err
		}
		// A private slot per selection also keeps like-named files distinct.
		slot := filepath.Join(dir, fmt.Sprint(i))
		if err := os.Mkdir(slot, 0700); err != nil {
			return Batch{}, err
		}
		var current int64
		made, err := link.ReceiveTree(ctx, src, slot, &budget, func(n, size int64) {
			current = n
			// ARD reports each root separately. Don't project a percentage
			// from the first file onto a selection of unknown total size.
			if len(paths) != 1 || size < n {
				size = 0
			}
			progress.report(previous+n, size)
		})
		if err != nil {
			return Batch{}, err
		}
		if len(made) == 0 {
			return Batch{}, ErrEmpty
		}
		for _, name := range made {
			if filepath.Dir(name) != slot || !SafeName(filepath.Base(name)) {
				return Batch{}, ErrName
			}
			batch.Paths = append(batch.Paths, name)
		}
		previous += current
	}
	if err := ctx.Err(); err != nil {
		return Batch{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, ".tesser-clipboard"), []byte(filepath.Base(dir)), 0600); err != nil {
		return Batch{}, err
	}
	committed = true
	return batch, nil
}

// Prune runs after a newer clipboard has been published, never on startup.
// Only a completed Tesser batch bearing its matching ownership marker is eligible.
func (b Batch) Prune(now time.Time) {
	if b.base == "" || b.dir == "" {
		return
	}
	home, err := os.OpenRoot(b.base)
	if err != nil {
		return
	}
	defer home.Close()
	entries, err := fs.ReadDir(home.FS(), ".")
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || !strings.HasPrefix(name, "copy-") || name == filepath.Base(b.dir) {
			continue
		}
		marker := filepath.Join(name, ".tesser-clipboard")
		st, err := home.Lstat(marker)
		if err != nil || !st.Mode().IsRegular() || st.Size() != int64(len(name)) || now.Sub(st.ModTime()) < 48*time.Hour {
			continue
		}
		if v, err := home.ReadFile(marker); err == nil && string(v) == name {
			_ = home.RemoveAll(name)
		}
	}
}
