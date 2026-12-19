package main

import (
	"path"
	"strings"
	"time"

	"github.com/LeroChen/Tesser/internal/fileclip"
	"github.com/LeroChen/Tesser/rfb/apple"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"golang.org/x/text/unicode/norm"
)

// Never infer file access from a copied string, even an absolute path.
// Path recovery needs both an explicit request and Finder metadata.
type finderIntent struct {
	detached                        bool
	announced, interrupted, recheck bool
	waitingForPath, pathnames       bool
	expected                        string
	textVersion                     uint64
	reply                           finderReply
}

type finderReply uint8

const (
	finderSilent finderReply = iota
	finderNameOnly
	finderSameIcon
	finderUnconfirmed
	finderDifferentFile
	finderInvalidPath
)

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

func (l *clipboardLink) finderItem(item apple.Selection) bool {
	return l.explicit && l.announced && !l.interrupted && !l.pathnames &&
		(item.FinderIcon || item.FileHint) && item.HTML == "" && len(item.PNG) == 0 && candidateNames(item.Text)
}

// Compare normalized display names but keep the original path for ARD.
// Accept a hidden extension only for one unambiguous, uninterrupted
// selection after Finder announces a fresh response to our shortcut.
func (f finderIntent) matches(id uint32, paths []string) bool {
	if len(paths) == 0 || f.expected == "" || id == 0 {
		return false
	}
	names := strings.Split(f.expected, "\n")
	if len(names) != len(paths) {
		return false
	}
	for i, p := range paths {
		base, name := norm.NFC.String(path.Base(p)), norm.NFC.String(names[i])
		if base == name {
			continue
		}
		ext := path.Ext(base)
		return len(names) == 1 && f.announced && !f.interrupted && !f.detached &&
			!strings.Contains(name, ".") && len(ext) > 1 && strings.TrimSuffix(base, ext) == name
	}
	return true
}

// Ignore stale responses without consuming the pending gesture. A text
// reply and a typed file URL must pass the same checks during lookup.
func (l *clipboardLink) claimPathnames(now time.Time, seq, id, current uint32, item apple.Selection) []string {
	if !l.pathnames || l.interrupted || !l.accepts(now, seq, id, current) {
		return nil
	}
	paths := item.Paths
	if len(paths) == 0 && len(item.Text) <= clipboardTextLimit {
		paths = finderPaths(item.Text)
	}
	if len(paths) == 0 {
		if id != 0 && strings.HasPrefix(item.Text, "/") {
			l.reply = finderInvalidPath
			return nil
		}
		if l.expected != "" && item.Text == l.expected && id == current && id != 0 {
			l.reply = max(l.reply, finderNameOnly)
			if item.FinderIcon {
				l.reply = max(l.reply, finderSameIcon)
			}
		}
		return nil
	}
	if !l.matches(id, paths) {
		if id == 0 || !l.announced {
			l.reply = max(l.reply, finderUnconfirmed)
		} else {
			l.reply = finderDifferentFile
		}
		return nil
	}
	if !l.claimFiles(now, seq, id, current) {
		return nil
	}
	return paths
}

func (l *clipboardLink) retryFinderShortcut() bool {
	return l.pathnames && l.expected != "" && l.reply == finderSameIcon && !l.interrupted && !l.announced
}

func (l *clipboardLink) finderFailure() string {
	switch l.reply {
	case finderNameOnly, finderSameIcon:
		return "Finder 只返回了文件名，请重新拷贝并保持选中。"
	case finderUnconfirmed:
		return "无法确认路径来自本次拷贝，请在 Finder 重新拷贝。"
	case finderDifferentFile:
		return "所选文件已变化，请在 Finder 重新拷贝。"
	case finderInvalidPath:
		return "路径或文件名不兼容，请检查文件名后重新拷贝。"
	default:
		return "未能复制到 Windows 剪贴板，请在 Finder 重新拷贝。"
	}
}

func (d *desk) afterCopy(delay time.Duration, action func()) {
	id, conn := d.copyID, d.session
	d.localClipboard.after(delay, func() {
		if d.session == conn && d.copyID == id && d.state.Peek() == live && (d.clip.explicit || d.autoSync.Peek()) && conn.Encrypted() && d.clip.active(time.Now(), d.localClipboard.sequence()) {
			action()
		}
	})
}

func (d *desk) canSendFinderKeys() bool {
	return !d.clip.interrupted && !d.clip.detached && d.clipboardReady()
}

func sendCommand(s *viewer.Session, letter uint32, pathname bool) {
	s.Key(0, keymap.XK_Super_L, true)
	if pathname {
		s.Key(0, keymap.XK_Alt_L, true)
	}
	s.Key(0, letter, true)
	s.Key(0, letter, false)
	if pathname {
		s.Key(0, keymap.XK_Alt_L, false)
	}
	s.Key(0, keymap.XK_Super_L, false)
}

// Switching to Explorer may finish an already issued, tagged pathname
// request. Never retry, restore or start synthetic keystrokes after blur.
func (d *desk) detachCopy() {
	d.queuedClipboard = nil
	d.clip.detached = true
}

func (d *desk) interruptCopy() {
	d.queuedClipboard = nil
	d.clip.interrupted = true
	if d.clip.pathnames {
		d.resetCopy()
		hint(d.sessionUI, "操作已中断，请重新选择文件并复制到 Windows。")
	}
}

func (d *desk) startFinderLookup() {
	if d.clip.expected == "" || d.clip.pathnames {
		return
	}
	if d.session.FileChannel() == nil {
		d.resetCopy()
		problem(d.sessionUI, "当前 Mac 会话不支持文件传输。")
		return
	}
	if !d.canSendFinderKeys() {
		d.resetCopy()
		hint(d.sessionUI, "请回到 Finder 重新复制，等文件准备好后再切换窗口。")
		return
	}
	// A separate request ID fences off late name-only replies.
	d.copyID++
	d.clip.pathnames = true
	d.clip.expires = time.Now().Add(4 * time.Second)
	d.clip.announced = false
	sendCommand(d.session, 'c', true)
	d.afterCopy(450*time.Millisecond, d.showFinderHint)
	// Reissue the chord at most once, only if a tagged poll still shows
	// the same Finder icon and title. A slow or missing reply is not proof.
	d.afterCopy(750*time.Millisecond, func() {
		if d.clip.retryFinderShortcut() && d.canSendFinderKeys() {
			sendCommand(d.session, 'c', true)
		}
	})
	for _, delay := range []time.Duration{180 * time.Millisecond, 550 * time.Millisecond, 1100 * time.Millisecond, 2100 * time.Millisecond, 3000 * time.Millisecond} {
		d.afterCopy(delay, func() {
			d.session.PullPasteboard(d.copyID)
		})
	}
	d.afterCopy(3600*time.Millisecond, func() {
		message := d.clip.finderFailure()
		if d.canSendFinderKeys() && d.clip.reply != finderDifferentFile {
			sendCommand(d.session, 'c', false)
		}
		d.resetCopy()
		problem(d.sessionUI, message)
	})
}
