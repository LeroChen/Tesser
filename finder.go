package main

import (
	"path"
	"strings"
	"time"

	"github.com/LeroChen/Tesser/internal/fileclip"
	"github.com/LeroChen/Tesser/internal/win32"
	"github.com/LeroChen/Tesser/rfb/apple"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/LeroChen/Tesser/viewer/keymap"
)

// Finder on some macOS releases initially publishes just a name. A
// subsequent reply includes its file icon but suppresses the file URL.
// Only that richer reply after a fresh clipboard change can initiate
// Copy as Pathname. Bare text (including absolute paths) never does.
type finderIntent struct {
	announced, interrupted, recheck bool
	expected                        string
	textVersion                     uint64
}

func candidateNames(text string) bool {
	if text == "" || len(text) > clipboardTextLimit {
		return false
	}
	count := 0
	for name := range strings.SplitSeq(text, "\n") {
		count++
		if count > fileclip.MaxSelection || !fileclip.SafeName(name) {
			return false
		}
	}
	return true
}

func (l *clipboardLink) changed(now time.Time, seq uint32, focused bool) bool {
	l.shared = 0
	if !l.active(now, seq) {
		return false
	}
	// An early poll may have consumed the intent before Finder added the
	// icon. Discard the old name timer and ask for the published formats.
	l.announced = true
	l.textVersion++
	l.recheck = false
	return l.pull(now, seq, focused) || l.fileGesture() && now.Before(l.pending) && seq == l.pendingSeq
}

func (l *clipboardLink) finderItem(item apple.Selection) bool {
	return l.fileGesture() && !l.pathnames && item.FinderIcon && item.HTML == "" && len(item.PNG) == 0 && candidateNames(item.Text)
}

// A normal copy must match the exact selection we saw, and a manual
// Copy as Pathname must have changed the pasteboard since the shortcut.
func (f finderIntent) matches(id uint32, paths []string) bool {
	if len(paths) == 0 {
		return false
	}
	if f.expected == "" {
		return f.announced
	}
	if id == 0 {
		return false
	}
	names := strings.Split(f.expected, "\n")
	if len(names) != len(paths) {
		return false
	}
	for i, p := range paths {
		if path.Base(p) != names[i] {
			return false
		}
	}
	return true
}

func (d *desk) afterCopy(delay time.Duration, action func()) {
	id, conn, post := d.copyID, d.session, d.win.Update
	time.AfterFunc(delay, func() {
		post(func() {
			if d.session == conn && d.copyID == id && d.state.Peek() == live && d.clipSync.Peek() && conn.Encrypted() && d.clip.active(time.Now(), win32.ClipboardSequence()) {
				action()
			}
		})
	})
}

func (d *desk) canSendFinderKeys() bool {
	return !d.clip.interrupted && d.win.IsFocused() && len(d.clipKeys.held) == 0 && d.buttons == 0
}

func sendFinderCopy(s *viewer.Session, pathname bool) {
	s.Key(0, keymap.XK_Super_L, true)
	if pathname {
		s.Key(0, keymap.XK_Alt_L, true)
	}
	s.Key(0, 'c', true)
	s.Key(0, 'c', false)
	if pathname {
		s.Key(0, keymap.XK_Alt_L, false)
	}
	s.Key(0, keymap.XK_Super_L, false)
}

func (d *desk) lookupFinder(names string) {
	if !d.clip.announced || d.clip.waitingForPath {
		return
	}
	d.clip.waitingForPath = true
	d.clip.expected = names
	d.tryFinderLookup(0)
}

func (d *desk) tryFinderLookup(attempt int) {
	if d.clip.interrupted || attempt >= 30 {
		hint(d.sessionUI, "请在 Finder 中选中文件后按 Win + Alt + C。")
		return
	}
	if !d.canSendFinderKeys() {
		d.afterCopy(35*time.Millisecond, func() { d.tryFinderLookup(attempt + 1) })
		return
	}
	// A separate request ID fences off late name-only replies.
	d.copyID++
	d.clip.pathnames = true
	d.clip.intent = time.Now().Add(3 * time.Second)
	d.clip.pending = time.Time{}
	d.clip.announced = false
	sendFinderCopy(d.session, true)
	for _, delay := range []time.Duration{180 * time.Millisecond, 550 * time.Millisecond, 1100 * time.Millisecond} {
		d.afterCopy(delay, func() {
			d.clip.pull(time.Now(), win32.ClipboardSequence(), false)
			d.session.PullPasteboard(d.copyID)
		})
	}
	d.afterCopy(2200*time.Millisecond, func() {
		problem(d.sessionUI, "未取得匹配的文件路径。请重新选中后按 Win + Alt + C。")
	})
}
