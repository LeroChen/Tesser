// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"bytes"
	"image/png"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LeroChen/Tesser/internal/win32"
	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/rfb/apple"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

type clipboardState struct {
	localClipboard clipboardHost
	clip           clipboardLink
	copyID         uint32
	autoSync       *ui.Signal[bool]
}

const clipboardTextLimit = 1 << 20

type clipboardData struct {
	text, html string
	image      []byte
	fileList   bool // presence only, never render a delayed file offer during auto-sync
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

// Each request is tied to one Windows clipboard generation. Only an
// explicit cross-device command is allowed to publish a file offer.
type clipboardLink struct {
	finderIntent
	expires     time.Time
	seq, shared uint32
	explicit    bool
}

func (l *clipboardLink) arm(now time.Time, seq uint32, explicit bool) {
	*l = clipboardLink{expires: now.Add(4 * time.Second), seq: seq, shared: seq, explicit: explicit}
}

func (l *clipboardLink) active(now time.Time, seq uint32) bool {
	return seq == l.seq && now.Before(l.expires)
}

func (l *clipboardLink) accepts(now time.Time, seq, id, current uint32) bool {
	return (id == 0 || id == current) && l.active(now, seq)
}

func (l *clipboardLink) claimFiles(now time.Time, seq, id, current uint32) bool {
	if !l.explicit || !l.accepts(now, seq, id, current) {
		return false
	}
	*l = clipboardLink{shared: seq}
	return true
}

func (d *desk) resetCopy() {
	if d.clip.pathnames {
		d.clearFinderHint()
	}
	d.copyID++
	d.clip = clipboardLink{shared: d.clip.shared}
}

func (d *desk) beginCopy(explicit bool) {
	d.resetCopy()
	d.clip.arm(time.Now(), d.localClipboard.sequence(), explicit)
	if explicit {
		d.afterCopy(3800*time.Millisecond, func() {
			d.resetCopy()
			problem(d.sessionUI, "未收到可复制的内容，请保持选中并重试。")
		})
	}
}

// A failed Windows import must not turn into a paste of stale Mac data.
// Only the mapped Command chord enters here. Control+C remains untouched.
func (d *desk) nativeClipboard(letter uint32) bool {
	switch letter {
	case 'c', 'x':
		if d.autoSync.Peek() && d.session.Encrypted() {
			d.beginCopy(false)
		} else {
			d.resetCopy()
		}
	case 'v':
		if d.autoSync.Peek() && d.session.Encrypted() {
			return d.importWindows(false) != pasteStopped
		}
	}
	return true
}

func (d *desk) clipboardReady() bool {
	return d.session != nil && d.state.Peek() == live && d.session.Encrypted() &&
		d.localClipboard.focused() && len(d.held)+len(d.localKeys) == 0 && d.buttons == 0
}

func (d *desk) copyToWindows() {
	if !d.clipboardReady() {
		return
	}
	d.beginCopy(true)
	sendCommand(d.session, 'c', false)
}

func (d *desk) pasteFromWindows() {
	if !d.clipboardReady() {
		return
	}
	d.resetCopy()
	if d.importWindows(true) == pastePrepared {
		sendCommand(d.session, 'v', false)
	}
}

// Keep OS clipboard access and scheduling on the owning window thread.
type clipboardHost interface {
	sequence() uint32
	focused() bool
	read(allowFiles bool) (clipboardData, []string)
	write(clipboardData) error
	offerFiles([]string, uint32)
	after(time.Duration, func())
}

type windowsClipboard struct{ desk *desk }

func (w windowsClipboard) sequence() uint32 { return win32.ClipboardSequence() }
func (w windowsClipboard) focused() bool    { return w.desk.win != nil && w.desk.win.IsFocused() }
func (w windowsClipboard) after(delay time.Duration, f func()) {
	post := w.desk.win.Update
	time.AfterFunc(delay, func() { post(f) })
}

func (w windowsClipboard) offerFiles(paths []string, seq uint32) { w.desk.offerFiles(paths, seq) }

func (windowsClipboard) write(p clipboardData) error {
	switch {
	case p.html != "":
		return mygo.Clipboard.Write(p.richContent())
	case p.text != "":
		return mygo.Clipboard.Write(transfer.TextData(p.text))
	default:
		return mygo.Clipboard.WriteImage(p.image)
	}
}

func (windowsClipboard) read(allowFiles bool) (clipboardData, []string) {
	formats := mygo.Clipboard.Formats()
	if slices.Contains(formats, transfer.FileList) {
		if allowFiles {
			if data, err := mygo.Clipboard.Read(transfer.FileList); err == nil {
				if paths, err := data.Files(); err == nil {
					return clipboardData{}, paths
				}
			}
		}
		return clipboardData{fileList: true}, nil
	}
	p := clipboardData{text: mygo.Clipboard.ReadText()}
	if slices.Contains(formats, transfer.HTML) {
		markup := mygo.Clipboard.ReadHTML()
		if len(markup) <= apple.MaxHTML && utf8.ValidString(markup) && strings.IndexByte(markup, 0) < 0 {
			p.html = markup
		}
	}
	if p.text == "" && p.html == "" {
		p.image = mygo.Clipboard.ReadImage()
	}
	return p, nil
}

func (p clipboardData) richContent() transfer.Data {
	html := transfer.Bytes(transfer.HTML, []byte(p.html))
	if p.text == "" {
		return transfer.New(transfer.NewItem(html))
	}
	return transfer.New(transfer.NewItem(html, transfer.Bytes(transfer.Text, []byte(p.text))))
}

type pasteResult uint8

const (
	pasteStopped  pasteResult = iota // failed, or handled separately as files
	pasteNative                      // preserve the existing Mac selection
	pastePrepared                    // Windows content queued ahead of Command+V
)

// Only explicit paste may open CF_HDROP. Avoid even requesting that
// format from a delayed OLE owner during automatic text/image sync.
func (d *desk) importWindows(explicit bool) pasteResult {
	seq := d.localClipboard.sequence()
	if !explicit && (seq == 0 || seq == d.clip.shared) {
		return pasteNative
	}
	if source, local := d.sourceSelection(); source != nil {
		if !explicit {
			return pasteNative
		}
		if local {
			hint(d.sessionUI, "文件来自这台 Mac，请在 Finder 中直接粘贴。")
		} else {
			d.sendFiles(nil, source)
		}
		return pasteStopped
	}
	p, paths := d.localClipboard.read(explicit)
	if seq != d.localClipboard.sequence() {
		problem(d.sessionUI, "Windows 剪贴板内容已更改，请重新粘贴。")
		return pasteStopped
	}
	if p.fileList && !explicit {
		return pasteNative
	}
	if len(paths) > 0 {
		if explicit {
			d.sendFiles(paths, nil)
		}
		return pasteStopped
	}
	if !p.valid() {
		if len(p.text) > clipboardTextLimit {
			problem(d.sessionUI, "未粘贴。文本超过 1 MiB，请分段复制。")
		} else {
			problem(d.sessionUI, "未粘贴。请在 Windows 重新复制后再试。")
		}
		return pasteStopped
	}
	d.resetCopy()
	d.clip.shared = seq
	d.session.PreparePaste(p.text, p.html, p.image)
	return pastePrepared
}

// Treat the current Windows selection as already seen. Content copied
// before connection or while sync was off requires an explicit paste.
func (d *desk) baselineClipboard() {
	if d.autoSync.Peek() {
		d.clip.shared = d.localClipboard.sequence()
	}
}

func (d *desk) bindClipboard(conn *viewer.Session) {
	d.baselineClipboard()
	liveConnection := func() bool {
		return d.session == conn && d.state.Peek() == live && conn.Encrypted()
	}
	current := func(id uint32) bool {
		return liveConnection() && (d.clip.explicit || d.autoSync.Peek()) &&
			d.clip.accepts(time.Now(), d.localClipboard.sequence(), id, d.copyID)
	}
	conn.OnClipboardAnnounced = func(available bool) {
		if !available {
			return
		}
		if !current(0) {
			// A menu or context-menu copy has no keyboard gesture. Respect
			// the new Mac selection without fetching unsolicited content.
			if liveConnection() && d.autoSync.Peek() && d.localClipboard.focused() && !time.Now().Before(d.clip.expires) {
				d.baselineClipboard()
			}
			return
		}
		d.clip.textVersion++
		d.clip.announced = true
		d.clip.recheck = false
		conn.PullPasteboard(d.copyID)
	}
	receive := func(id uint32, p clipboardData) {
		if !current(id) || d.clip.pathnames || d.clip.waitingForPath || !p.valid() {
			return
		}
		explicit := d.clip.explicit
		d.resetCopy()
		if err := d.localClipboard.write(p); err != nil {
			problem(d.sessionUI, "Windows 剪贴板暂时不可用，请重新复制。")
			return
		}
		d.clip.shared = d.localClipboard.sequence()
		if explicit {
			success(d.sessionUI, "已复制到 Windows 剪贴板。")
		}
	}
	// A legacy text push can precede a richer reply with Finder metadata.
	// Never interpret a path in ordinary text as a request to read a file.
	textFallback := func(id uint32, text string) {
		if !current(id) || d.clip.pathnames || d.clip.waitingForPath || text == "" {
			return
		}
		delay := 150 * time.Millisecond
		if candidateNames(text) {
			delay = 360 * time.Millisecond
			if !d.clip.announced && id == 0 {
				delay = 1200 * time.Millisecond
			}
			if !d.clip.recheck {
				d.clip.recheck = true
				d.afterCopy(120*time.Millisecond, func() {
					if !d.clip.waitingForPath {
						conn.PullPasteboard(d.copyID)
					}
				})
			}
		}
		version := d.clip.textVersion
		d.afterCopy(delay, func() {
			if version == d.clip.textVersion {
				receive(id, clipboardData{text: text})
			}
		})
	}
	conn.OnClipboard = func(text string) { textFallback(0, text) }
	conn.OnPasteboard = func(id uint32, item apple.Selection) {
		if !current(id) {
			return
		}
		now, seq := time.Now(), d.localClipboard.sequence()
		switch {
		case d.clip.pathnames:
			restore := d.canSendFinderKeys()
			if paths := d.clip.claimPathnames(now, seq, id, d.copyID, item); len(paths) > 0 {
				d.clearFinderHint()
				if restore {
					sendCommand(conn, 'c', false)
				}
				d.localClipboard.offerFiles(paths, seq)
			}
		case len(item.Paths) > 0:
			if d.clip.claimFiles(now, seq, id, d.copyID) {
				d.localClipboard.offerFiles(item.Paths, seq)
			} else {
				d.resetCopy()
			}
		case item.FileHint || item.FinderIcon:
			if !d.clip.explicit {
				d.resetCopy()
				return
			}
			d.clip.waitingForPath = true
			if d.clip.finderItem(item) {
				d.clip.expected = item.Text
				d.startFinderLookup()
			}
		case item.HTML != "":
			receive(id, clipboardData{text: item.Text, html: item.HTML})
		case len(item.PNG) > 0:
			receive(id, clipboardData{image: item.PNG})
		default:
			textFallback(id, item.Text)
		}
	}
}
