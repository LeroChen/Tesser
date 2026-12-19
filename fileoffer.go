// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/LeroChen/Tesser/internal/fileclip"
	"github.com/LeroChen/Tesser/internal/win32"
)

// A selection lives as long as its source session and clipboard ownership.
// The shell may ask for the same data several times, including concurrently.
type fileSelection struct {
	native   win32.FileOffer
	lifetime context.Context
	close    context.CancelFunc
	ctx      context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
	readers  int
	start    func()
	done     chan struct{}
	paths    []string
	err      error
}

func newFileSelection(start func(*fileSelection)) *fileSelection {
	lifetime, closeOffer := context.WithCancel(context.Background())
	ctx, cancel := context.WithCancel(lifetime)
	s := &fileSelection{lifetime: lifetime, close: closeOffer, ctx: ctx, cancel: cancel, done: make(chan struct{})}
	s.start = sync.OnceFunc(func() { start(s) })
	return s
}

func (s *fileSelection) resolve(paths []string, err error) {
	s.paths, s.err = paths, err
	close(s.done)
}

func (s *fileSelection) read(ctx context.Context) ([]string, error) {
	s.mu.Lock()
	if s.ctx.Err() != nil || ctx.Err() != nil {
		s.mu.Unlock()
		return nil, context.Canceled
	}
	s.readers++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.readers--
		// Cancel a cross-Mac fetch when the last destination gives up.
		// A completed batch remains reusable for subsequent pastes.
		if s.readers == 0 && ctx.Err() != nil && s.ctx.Err() == nil {
			select {
			case <-s.done:
			default:
				s.close()
			}
		}
	}()
	s.start()
	select {
	case <-s.ctx.Done():
		return nil, context.Canceled
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.done:
		if s.ctx.Err() != nil || ctx.Err() != nil {
			return nil, context.Canceled
		}
		return s.paths, s.err
	}
}

// While GetData waits, the OLE thread cannot dispatch the ownership change.
func (s *fileSelection) watchOwner(ctx context.Context, cancel context.CancelFunc) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !s.native.Current() {
				cancel()
				return
			}
		}
	}
}

// Stop serving the old selection immediately, but don't empty the Windows
// clipboard mid-gesture. Doing so would change the sequence of the new copy.
func (d *desk) supersedeSelection() {
	if s := d.selection; s != nil {
		s.cancel()
		if !s.native.Current() {
			s.close()
		} else {
			// A failed Finder reply must not strand a dead clipboard owner.
			time.AfterFunc(8*time.Second, s.close)
		}
	}
	if d.job != nil && d.job.incoming {
		d.cancelFiles()
	}
}

func (d *desk) supersedeCopies() {
	d.supersedeSelection()
	if d.windows == nil {
		return
	}
	for _, other := range d.windows.sessions {
		if other != d {
			other.supersedeSelection()
			other.resetCopy()
		}
	}
}

func (d *desk) clearSelection() {
	if d.selection != nil {
		d.selection.close()
		d.selection = nil
	}
}

// Called only for a validated Finder gesture, never for arbitrary text.
func (d *desk) offerFiles(paths []string, seq uint32) {
	if err := fileclip.ValidateSelection(paths); err != nil {
		d.fileError(err)
		return
	}
	owner, post := d.session, d.win.Update
	if owner.FileChannel() == nil {
		problem(d.sessionUI, "当前 Mac 会话不支持文件传输。")
		return
	}
	paths = slices.Clone(paths)
	d.supersedeCopies()
	s := newFileSelection(func(s *fileSelection) {
		post(func() {
			if s.ctx.Err() != nil {
				return
			}
			if s != d.selection || d.session != owner || d.state.Peek() != live || !s.native.Current() {
				s.close()
				return
			}
			d.receiveFiles(s, paths)
		})
	})
	// Leave the previous owner in place until OleSetClipboard succeeds.
	// Emptying the clipboard here would invalidate the copy's sequence.
	previous := d.selection
	d.selection = s
	go func() {
		retirePrevious := func() {
			if previous != nil {
				previous.close()
				previous = nil
			}
		}
		err := s.native.Serve(s.lifetime, seq, func() {
			retirePrevious()
			post(func() {
				if d.selection == s && s.ctx.Err() == nil && s.native.Current() {
					success(d.sessionUI, fmt.Sprintf("%d 项可在 Windows 粘贴，粘贴时开始传输。", len(paths)))
				}
			})
		}, func() ([]string, error) { return s.read(s.ctx) })
		retirePrevious()
		s.close()
		post(func() {
			if d.selection != s {
				return
			}
			d.selection = nil
			if d.session != owner || d.state.Peek() != live {
				return
			}
			if err != nil && !errors.Is(err, context.Canceled) {
				problem(d.sessionUI, "Windows 剪贴板暂时不可用，请重新复制。")
			}
		})
	}()
}

// An OLE read of our own object on MyGo's thread would wait for the same
// thread to start the download. Route local and cross-Mac pastes explicitly.
func (d *desk) sourceSelection() (*fileSelection, bool) {
	if s := d.selection; s != nil && s.native.Current() {
		return s, true
	}
	if d.windows != nil {
		for _, other := range d.windows.sessions {
			if s := other.selection; s != nil && s.native.Current() {
				return s, false
			}
		}
	}
	return nil, false
}
