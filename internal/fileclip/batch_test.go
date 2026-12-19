package fileclip

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"testing"
	"time"
)

type testChannel struct {
	failAt, reads int
	dest          string
	tree          Tree
}

func (c *testChannel) ReceiveTree(ctx context.Context, src, dest string, budget *ReceiveBudget, report Progress) ([]string, error) {
	if err := budget.Take(true); err != nil {
		return nil, err
	}
	c.reads++
	p := filepath.Join(dest, path.Base(src))
	if err := os.WriteFile(p, []byte(src), 0600); err != nil {
		return nil, err
	}
	if c.reads == c.failAt {
		return nil, ErrChanged
	}
	report(int64(len(src)), int64(len(src)))
	return []string{p}, ctx.Err()
}
func (c *testChannel) SendTree(ctx context.Context, tree Tree, dest string, report func(int64)) error {
	c.dest, c.tree = dest, tree
	report(tree.Bytes)
	return ctx.Err()
}

func TestReceiveBudget(t *testing.T) {
	var b ReceiveBudget
	for range MaxSelection {
		if err := b.Take(true); err != nil {
			t.Fatal(err)
		}
	}
	if b.Take(true) != ErrLimit || b.Take(false) != nil {
		t.Fatal("root and nested entry limits must be independent")
	}
	left := uint64(MaxItems - MaxSelection - 1)
	if !b.Fits(left-1, 1) || b.Fits(left, 1) || b.Fits(^uint64(0), 2) {
		t.Fatal("incorrect remaining capacity")
	}
}

func TestDownloadBeforeAndDuringTransfer(t *testing.T) {
	base := t.TempDir()
	c := new(testChannel)
	if _, err := Download(t.Context(), c, base, []string{"/valid", "../invalid"}, nil); err != ErrName || c.reads != 0 {
		t.Fatal("invalid selection fetched data", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	paths := []string{"/one", "/two"}
	_, err := Download(ctx, c, base, paths, func(n, total int64) {
		if n != int64(len(paths[0])) || total != 0 {
			t.Fatal("incorrect multi-root progress", n, total)
		}
		cancel()
	})
	if !errors.Is(err, context.Canceled) || c.reads != 1 {
		t.Fatal("canceled batch continued", err, c.reads)
	}
	if list, err := os.ReadDir(base); err != nil || len(list) != 0 {
		t.Fatal("partial batch leaked", err)
	}
}

func TestBatchRollbackAndPrune(t *testing.T) {
	base := t.TempDir()
	paths := []string{"/a/photo.jpg", "/b/photo.jpg"}
	if _, err := Download(t.Context(), &testChannel{failAt: 2}, base, paths, nil); !errors.Is(err, ErrChanged) {
		t.Fatal("partial transfer succeeded")
	}
	if list, err := os.ReadDir(base); err != nil || len(list) != 0 {
		t.Fatal("temporary files leaked")
	}
	get := func() Batch {
		b, err := Download(t.Context(), &testChannel{}, base, paths, nil)
		if err != nil || len(b.Paths) != 2 || b.Paths[0] == b.Paths[1] {
			t.Fatal(err, b.Paths)
		}
		return b
	}
	old, newer := get(), get()
	other := filepath.Join(base, "copy-unrelated")
	if err := os.Mkdir(other, 0700); err != nil {
		t.Fatal(err)
	}
	newer.Prune(time.Now())
	if _, err := os.Stat(old.Paths[0]); err != nil {
		t.Fatal("removed recent batch")
	}
	newer.Prune(time.Now().Add(72 * time.Hour))
	if _, err := os.Stat(old.dir); !os.IsNotExist(err) {
		t.Fatal("old cache not cleaned")
	}
	for _, p := range []string{other, newer.Paths[0]} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal("removed current or unrelated data")
		}
	}
}

func TestUploadSelection(t *testing.T) {
	a, b := filepath.Join(t.TempDir(), "test.txt"), filepath.Join(t.TempDir(), "test.txt")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("abc"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c := &testChannel{}
	dest, err := Upload(t.Context(), c, "alex", []string{a, b}, nil)
	if err != nil || dest != "/Users/alex/Downloads" || dest != c.dest || c.tree.Bytes != 6 || c.tree.Entries[1].Name != "test (2).txt" {
		t.Fatal(err, c.dest)
	}
	if err := os.WriteFile(a, []byte("xyzabc"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := c.tree.Entries[0].Stream(t.Context(), make([]byte, 8), func([]byte) error { return nil }); !errors.Is(err, ErrChanged) {
		t.Fatal("source replaced")
	}
	if _, err = Upload(t.Context(), c, "../someone", []string{a}, nil); !errors.Is(err, ErrName) {
		t.Fatal("invalid login path")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Inspect(ctx, []string{b}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancel lost")
	}
}
func TestUploadFolderHasOneRoot(t *testing.T) {
	base := filepath.Join(t.TempDir(), "旅行照片")
	if err := os.MkdirAll(filepath.Join(base, "空目录"), 0700); err != nil {
		t.Fatal(err)
	}
	link := new(testChannel)
	dest, err := Upload(t.Context(), link, "alex", []string{base}, nil)
	if err != nil || dest != "/Users/alex/Downloads" || link.dest != dest || len(link.tree.Entries) != 2 {
		t.Fatal(dest, err)
	}
	for depth, item := range link.tree.Entries {
		if !item.Folder || item.Depth != depth || item.Name != []string{"旅行照片", "空目录"}[depth] {
			t.Fatal(item)
		}
	}
}
