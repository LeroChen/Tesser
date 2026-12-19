package main

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFileCopyGesture(t *testing.T) {
	var link clipboardLink
	now := time.Now()
	link.arm(now, 8, false)
	if link.claimFiles(now, 8, 0, 2) {
		t.Fatal("mouse motion imported files")
	}
	link.arm(now, 8, true)
	if link.claimFiles(now, 8, 1, 2) || link.claimFiles(now, 9, 2, 2) {
		t.Fatal("stale selection")
	}
	if !link.claimFiles(now, 8, 2, 2) || link.claimFiles(now, 8, 2, 2) {
		t.Fatal("selection not consumed exactly once")
	}
	if link.shared != 8 {
		t.Fatal("paste inside Mac replaced native selection")
	}
}

func TestFileCopyOverlay(t *testing.T) {
	d := newDesk("", sample())
	d.state.Set(live)
	tt := ui.NewTester(d.view, 740, 612)
	defer tt.Close()
	tt.Frame()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d.job = &fileJob{cancel: cancel}
	d.transferNote.Set("发送到 Mac  ·  12.3 MB  ·  42%")
	d.transferProgress.Set(.42)
	snap(t, tt, "filecopy")
	hint(d.sessionUI, "已有文件正在传输。")
	snap(t, tt, "filecopy-feedback")
	tip, ok := tt.Find("关闭提示")
	progress, shown := tt.Find("取消传输")
	if !ok || !shown || tip.Y+tip.H >= progress.Y {
		t.Fatal("transfer overlap", tip, progress)
	}

	if err := tt.Click("取消传输"); err != nil || ctx.Err() == nil || d.job != nil {
		t.Fatal("cancel did not stop transfer", err)
	}
}

func TestFinderPaths(t *testing.T) {
	if !slices.Equal(finderPaths("/Users/a/中文 1\r\n/Users/b/test/\n"), []string{"/Users/a/中文 1", "/Users/b/test"}) {
		t.Fatal("multi-selection")
	}
	for _, bad := range []string{"file:///tmp/demo", "/", "/tmp/../../private", "/one\nrelative", "plain text"} {
		if finderPaths(bad) != nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestSelectionCoalescesFileRequests(t *testing.T) {
	started := make(chan *fileSelection, 8)
	s := newFileSelection(func(p *fileSelection) { started <- p })
	defer s.close()
	if len(started) != 0 {
		t.Fatal("copy triggered a transfer")
	}
	result := make(chan error, 8)
	input := []string{"文稿 #1.txt", "照片 💡"}
	for range 8 {
		go func() {
			got, err := s.read(t.Context())
			if err == nil && !slices.Equal(got, input) {
				err = errors.New("wrong files")
			}
			result <- err
		}()
	}
	(<-started).resolve(input, nil)
	for range 8 {
		if err := <-result; err != nil {
			t.Fatal(err)
		}
	}
	if len(started) != 0 {
		t.Fatal("duplicate download")
	}
	s.cancel()
	if _, err := s.read(t.Context()); !errors.Is(err, context.Canceled) {
		t.Fatal("stale copy served")
	}
}

func TestSelectionCanceledBeforeAndDuringPaste(t *testing.T) {
	for _, before := range []bool{true, false} {
		started := make(chan struct{})
		s := newFileSelection(func(*fileSelection) { close(started) })
		defer s.close()
		if before {
			s.cancel()
		}
		done := make(chan error, 1)
		go func() { _, err := s.read(t.Context()); done <- err }()
		if !before {
			<-started
			s.cancel()
		}
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if before {
			select {
			case <-started:
				t.Fatal("canceled offer started")
			default:
			}
		}
	}
}

func TestRapidCopiesAcrossSessions(t *testing.T) {
	a, b := newDesk("", sample()), newDesk("", sample())
	w := &windowSet{sessions: map[string]*desk{"a": a, "b": b}}
	a.windows, b.windows = w, w
	defer a.clearSelection()
	defer b.clearSelection()
	for range 50 {
		a.clip.arm(time.Now(), 42, true)
		id := a.copyID
		a.selection = newFileSelection(func(*fileSelection) { t.Fatal("stale download") })
		b.supersedeCopies()
		if a.clip.claimFiles(time.Now(), 42, id, a.copyID) || a.clip.claimFiles(time.Now(), 42, 0, a.copyID) {
			t.Fatal("late Finder reply won over a newer copy")
		}
		if _, err := a.selection.read(t.Context()); !errors.Is(err, context.Canceled) {
			t.Fatal("old offer was not retired")
		}
		a, b = b, a
	}
}

func TestCancelCrossMacPaste(t *testing.T) {
	started := make(chan struct{})
	s := newFileSelection(func(*fileSelection) { close(started) })
	defer s.close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := s.read(ctx); done <- err }()
	<-started
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) || s.ctx.Err() == nil {
		t.Fatal("source kept fetching after the destination canceled", err)
	}
}
