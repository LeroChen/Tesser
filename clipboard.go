// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"bytes"
	"crypto/sha256"
	"image/png"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LeroChen/Tesser/internal/win32"
	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/rfb/apple"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

type clipboardState struct {
	clip     clipboardLink
	copyID   uint32
	clipSync *ui.Signal[bool]
}

const clipboardTextLimit = 1 << 20
const copyPathnames uint32 = 1 << 24

// Keep physical modifiers separate from a translated copy chord. Synthetic
// key presses are balanced before the next physical event is processed.
type clipboardKeys struct {
	held      map[uint32]keymap.Event
	swallowed map[uint32]bool
}

func (k *clipboardKeys) forward(e keymap.Event, enabled bool, prepare func(uint32) bool, send func(uint32, uint32, bool)) {
	if k.swallowed[e.Code] {
		if !e.Down {
			delete(k.swallowed, e.Code)
		}
		return
	}
	if !e.Down {
		delete(k.held, e.Code)
		send(e.Code, e.KeySym, false)
		return
	}
	if k.held == nil {
		k.held = make(map[uint32]keymap.Event)
		k.swallowed = make(map[uint32]bool)
	}
	letter := e.KeySym | 0x20
	if letter == 'c' || letter == 'v' || letter == 'x' {
		var control, shift keymap.Event
		for _, mod := range k.held {
			switch mod.KeySym {
			case keymap.XK_Control_L, keymap.XK_Control_R:
				control = mod
			case keymap.XK_Shift_L, keymap.XK_Shift_R:
				shift = mod
			}
		}
		if control.Down && len(k.held) == 1 {
			k.swallowed[e.Code] = true
			send(control.Code, control.KeySym, false)
			if !enabled || prepare(letter) {
				send(0xdb, keymap.XK_Super_L, true)
				send(e.Code, letter, true)
				send(e.Code, letter, false)
				send(0xdb, keymap.XK_Super_L, false)
			}
			send(control.Code, control.KeySym, true)
			return
		}
		// Cmd-C is Copy. Ctrl-Shift-C explicitly sends the terminal's
		// Ctrl-C, without changing any other Control shortcut.
		if letter == 'c' && control.Down && shift.Down && len(k.held) == 2 {
			k.swallowed[e.Code] = true
			send(shift.Code, shift.KeySym, false)
			send(e.Code, 'c', true)
			send(e.Code, 'c', false)
			send(shift.Code, shift.KeySym, true)
			return
		}
	}
	if enabled && len(k.held) == 2 && letter == 'c' {
		var command, option bool
		for _, mod := range k.held {
			switch mod.KeySym {
			case keymap.XK_Super_L, keymap.XK_Super_R:
				command = true
			case keymap.XK_Alt_L, keymap.XK_Alt_R:
				option = true
			}
		}
		if command && option {
			prepare(copyPathnames)
		}
	}
	if enabled && len(k.held) == 1 && (letter == 'c' || letter == 'x' || letter == 'v') {
		for _, mod := range k.held {
			if mod.KeySym == keymap.XK_Super_L || mod.KeySym == keymap.XK_Super_R {
				if !prepare(letter) {
					k.swallowed[e.Code] = true
					return
				}
			}
		}
	}
	k.held[e.Code] = e
	send(e.Code, e.KeySym, true)
}

type clipboardData struct {
	text, html string
	image      []byte
}

func (p clipboardData) valid() bool {
	if p.html != "" && (len(p.html) > apple.MaxHTML || !utf8.ValidString(p.html) || strings.ContainsRune(p.html, 0)) {
		return false
	}
	if p.text != "" || p.html != "" {
		return len(p.text) <= clipboardTextLimit && !strings.ContainsRune(p.text, 0)
	}
	if len(p.image) == 0 || len(p.image) > rfb.MaxClipboardPNG {
		return false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(p.image))
	return err == nil && cfg.Width <= 8192 && cfg.Height <= 8192 && cfg.Width*cfg.Height <= 16<<20
}

func (p clipboardData) hash() [32]byte {
	if p.text != "" {
		return sha256.Sum256([]byte(p.text))
	}
	if p.html != "" {
		return sha256.Sum256([]byte(p.html))
	}
	return sha256.Sum256(p.image)
}

// Windows owns a new sequence number after every copy. A reply from an
// earlier gesture must never replace a newer local copy, even after Alt+Tab.
// Keep no background listener and no copy of the user's Windows clipboard.
type clipboardLink struct {
	finderIntent
	intent, pending       time.Time
	intentSeq, pendingSeq uint32
	explicit, pathnames   bool
	menuUntil             time.Time
	menu, waitingForPath  bool
	shared                uint32
	sent                  [32]byte
}

// Finder's menu command has no keyboard event. Only the next primary
// click following a context click may accept a typed file selection.
// Opening a menu alone never requests or downloads the clipboard.
func (l *clipboardLink) contextMenu(now time.Time) {
	l.menuUntil = now.Add(15 * time.Second)
}
func (l *clipboardLink) fileGesture() bool { return l.explicit || l.menu }
func (l *clipboardLink) arm(now time.Time, seq uint32, explicit bool) {
	menu := !explicit && now.Before(l.menuUntil)
	if !explicit && !menu && l.fileGesture() && (now.Before(l.intent) || now.Before(l.pending)) {
		return
	}
	l.finderIntent = finderIntent{}
	l.intent = now.Add(3 * time.Second)
	l.intentSeq = seq
	l.explicit, l.menu = explicit, menu
	l.pending, l.menuUntil = time.Time{}, time.Time{}
	l.pathnames, l.waitingForPath = false, false
	if l.fileGesture() {
		l.sent = [32]byte{}
	}
}
func (l *clipboardLink) active(now time.Time, seq uint32) bool {
	return now.Before(l.intent) && l.intentSeq == seq || now.Before(l.pending) && l.pendingSeq == seq
}
func (d *desk) armCopy(explicit bool) {
	now, seq := time.Now(), win32.ClipboardSequence()
	if !explicit && !now.Before(d.clip.menuUntil) && d.clip.fileGesture() && d.clip.active(now, seq) {
		return
	}
	if d.windows != nil && (explicit || now.Before(d.clip.menuUntil)) {
		// Only the latest copy can publish to the Windows clipboard.
		// Outgoing transfers continue regardless of keyboard focus.
		for _, other := range d.windows.sessions {
			if other != d && other.job != nil && other.job.incoming {
				other.cancelFiles()
			}
		}
	}
	d.copyID++
	d.clip.arm(now, seq, explicit)
	if !explicit {
		return
	}
	id, conn, post := d.copyID, d.session, d.win.Update
	// A change notification can precede Finder publishing its URLs.
	// Re-read only for this specific copy and only while it is unresolved.
	for i, delay := range []time.Duration{240 * time.Millisecond, 750 * time.Millisecond, 2500 * time.Millisecond} {
		time.AfterFunc(delay, func() {
			post(func() {
				if d.session != conn || d.copyID != id || !d.clipSync.Peek() || !conn.Encrypted() || !d.clip.explicit || !d.clip.active(time.Now(), win32.ClipboardSequence()) {
					return
				}
				if i == 2 {
					problem(d.sessionUI, "Mac 未返回可用内容。拷贝 Finder 文件可按 Win + Alt + C。")
					return
				}
				if d.clip.pull(time.Now(), seq, d.win.IsFocused()) || i == 1 {
					conn.PullPasteboard(id)
				}
			})
		})
	}
}

func (l *clipboardLink) pull(now time.Time, seq uint32, focused bool) bool {
	if !now.Before(l.intent) || seq != l.intentSeq || (!focused && !l.fileGesture()) {
		return false
	}
	l.intent = time.Time{}
	l.pending, l.pendingSeq = now.Add(4*time.Second), seq
	return true
}

func (l *clipboardLink) useMac(now time.Time, seq uint32) bool {
	return (seq != 0 && seq == l.shared) || (l.explicit && now.Before(l.intent) && seq == l.intentSeq) ||
		(now.Before(l.pending) && seq == l.pendingSeq)
}

func (l *clipboardLink) receive(now time.Time, seq uint32, p clipboardData) bool {
	if !now.Before(l.pending) {
		return false
	}
	l.pending = time.Time{}
	return seq == l.pendingSeq && p.valid() && p.hash() != l.sent
}

func (l *clipboardLink) accept(now time.Time, seq uint32, focused bool, id, current uint32, p clipboardData) bool {
	if id != 0 && id != current {
		return false
	}
	if !now.Before(l.pending) && !l.pull(now, seq, focused) {
		return false
	}
	return l.receive(now, seq, p)
}

// Read a single Windows selection. HTML is kept alongside its fallback.
func readLocalContent() clipboardData {
	p := clipboardData{text: mygo.Clipboard.ReadText()}
	if slices.Contains(mygo.Clipboard.Formats(), transfer.HTML) {
		markup := mygo.Clipboard.ReadHTML()
		if len(markup) <= apple.MaxHTML && utf8.ValidString(markup) && strings.IndexByte(markup, 0) < 0 {
			p.html = markup
		}
	}
	if p.text == "" && p.html == "" {
		p.image = mygo.Clipboard.ReadImage()
	}
	return p
}

func (p clipboardData) richContent() transfer.Data {
	html := transfer.Bytes(transfer.HTML, []byte(p.html))
	if p.text == "" {
		return transfer.New(transfer.NewItem(html))
	}
	return transfer.New(transfer.NewItem(html, transfer.Bytes(transfer.Text, []byte(p.text))))
}

func (d *desk) clipboardAction(letter uint32) bool {
	if d.session == nil || !d.session.Encrypted() || !d.win.IsFocused() {
		return false
	}
	seq := win32.ClipboardSequence()
	now := time.Now()
	if letter != 'v' {
		if d.job != nil && d.job.incoming {
			d.cancelFiles()
		}
		d.armCopy(true)
		d.clip.pathnames = letter == copyPathnames
		return true
	}
	// Keep rich formats intact for a copy/paste entirely inside the Mac,
	// including a paste that beats the pasteboard notification.
	if d.clip.useMac(now, seq) {
		return true
	}
	// Only a native Explorer selection may start a file upload. A file:
	// link in a web page or in plain text is never a request to read it.
	if slices.Contains(mygo.Clipboard.Formats(), transfer.FileList) {
		for range 2 {
			data, err := mygo.Clipboard.Read(transfer.FileList)
			paths, readErr := data.Files()
			if err != nil || readErr != nil || len(paths) == 0 {
				break
			}
			current := win32.ClipboardSequence()
			if current != seq {
				seq = current
				continue
			}
			d.beginFiles(paths, seq, false)
			return false
		}
		problem(d.sessionUI, "未能读取所选文件，请在资源管理器中重新复制。")
		return false
	}
	p := readLocalContent()
	if seq != win32.ClipboardSequence() {
		seq = win32.ClipboardSequence()
		p = readLocalContent()
	}
	if !p.valid() || seq != win32.ClipboardSequence() {
		problem(d.sessionUI, "未发送。支持文件、文件夹、1 MiB 文本、4 MiB HTML 和 12 MiB PNG。")
		return false
	}
	d.clip = clipboardLink{shared: seq, sent: p.hash()}
	d.session.PreparePaste(p.text, p.html, p.image)
	return true
}

func (d *desk) bindClipboard(conn *viewer.Session) {
	files := func(id uint32, paths []string) {
		if d.session != conn || d.state.Peek() != live || !d.clipSync.Peek() || !conn.Encrypted() || len(paths) == 0 {
			return
		}
		seq := win32.ClipboardSequence()
		if d.clip.claimFiles(time.Now(), seq, id, d.copyID) {
			d.beginFiles(paths, seq, true)
		}
	}
	conn.OnClipboardAnnounced = func(available bool) {
		if d.session != conn || d.state.Peek() != live || !available || !d.clipSync.Peek() || !conn.Encrypted() {
			return
		}
		if d.clip.changed(time.Now(), win32.ClipboardSequence(), d.win.IsFocused()) {
			conn.PullPasteboard(d.copyID)
		}
	}
	receive := func(id uint32, p clipboardData) {
		var paths []string
		if d.clip.pathnames {
			paths = finderPaths(p.text)
			if !d.clip.matches(id, paths) {
				return
			}
		}
		if d.session != conn || d.state.Peek() != live || !d.clipSync.Peek() || !conn.Encrypted() ||
			!d.clip.accept(time.Now(), win32.ClipboardSequence(), d.win.IsFocused(), id, d.copyID, p) {
			return
		}
		if d.clip.pathnames {

			seq := d.clip.pendingSeq
			if d.clip.expected != "" && d.canSendFinderKeys() {
				sendFinderCopy(conn, false)
			}
			d.clip = clipboardLink{shared: seq}
			d.beginFiles(paths, seq, true)
			return
		}
		var err error
		if p.html != "" {
			err = mygo.Clipboard.Write(p.richContent())
		} else if p.text != "" {
			err = mygo.Clipboard.Write(transfer.TextData(p.text))
		} else {
			err = mygo.Clipboard.WriteImage(p.image)
		}
		if err != nil {
			problem(d.sessionUI, "Windows 剪贴板暂时不可用，请重新复制。")
			return
		}
		d.clip = clipboardLink{shared: win32.ClipboardSequence()}
	}
	// Legacy cut text may be just the file name. Give the native
	// pasteboard reply priority and never let delayed text outlive a copy.
	textFallback := func(id uint32, p clipboardData) {
		if d.session != conn || d.state.Peek() != live || !d.clipSync.Peek() || !conn.Encrypted() {
			return
		}
		now, seq := time.Now(), win32.ClipboardSequence()
		if !d.clip.fileGesture() || d.clip.pathnames || !d.clip.active(now, seq) {
			receive(id, p)
			return
		}
		if id != 0 && id != d.copyID {
			return
		}
		ticket, version := d.copyID, d.clip.textVersion
		if d.clip.pull(now, seq, d.win.IsFocused()) {
			conn.PullPasteboard(ticket)
		}
		delay := 175 * time.Millisecond
		if candidateNames(p.text) {
			delay = 360 * time.Millisecond
			if !d.clip.announced {
				delay = 1200 * time.Millisecond
			}
			if !d.clip.recheck {
				d.clip.recheck = true
				d.afterCopy(120*time.Millisecond, func() {
					if d.clip.textVersion == version && !d.clip.pathnames && !d.clip.waitingForPath {
						conn.PullPasteboard(ticket)
					}
				})
			}
		}
		d.afterCopy(delay, func() {
			if d.clip.textVersion == version && !d.clip.waitingForPath {
				receive(id, p)
			}
		})
	}
	conn.OnClipboard = func(text string) { textFallback(0, clipboardData{text: text}) }
	conn.OnPasteboard = func(id uint32, item apple.Selection) {
		switch {
		case len(item.Paths) > 0:
			files(id, item.Paths)
		case d.clip.finderItem(item):
			if d.session == conn && (id == 0 || id == d.copyID) && d.clipSync.Peek() && conn.Encrypted() && d.clip.active(time.Now(), win32.ClipboardSequence()) {
				d.lookupFinder(item.Text)
			}
		case item.FileHint && d.clip.fileGesture() && !d.clip.pathnames:
			if d.session != conn || d.state.Peek() != live || !d.clipSync.Peek() || !conn.Encrypted() || id != 0 && id != d.copyID {
				return
			}
			now, seq := time.Now(), win32.ClipboardSequence()
			if !d.clip.active(now, seq) || d.clip.waitingForPath {
				return
			}
			d.clip.waitingForPath = true
			if d.clip.pull(now, seq, d.win.IsFocused()) || d.clip.menu {
				conn.PullPasteboard(d.copyID)
			}
			if d.clip.menu {
				problem(d.sessionUI, "Finder 未提供文件路径。请选中文件后按 Win + Alt + C。")
			}
		case item.HTML != "":
			receive(id, clipboardData{text: item.Text, html: item.HTML})
		case len(item.PNG) > 0:
			receive(id, clipboardData{image: item.PNG})
		default:
			if !d.clip.waitingForPath || d.clip.pathnames {
				textFallback(id, clipboardData{text: item.Text})
			}
		}
	}
}
