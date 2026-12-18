package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/LeroChen/Tesser/internal/fileclip"
	"github.com/LeroChen/Tesser/internal/win32"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// One explicit user gesture owns a job. Completion has to match both the
// session and the gesture, even when a previous worker is still unwinding.
type fileJob struct {
	cancel   context.CancelFunc
	owner    *viewer.Session
	sequence uint32
	incoming bool
	retries  int
}
type fileState struct {
	job              *fileJob
	transferNote     *ui.Signal[string]
	transferProgress *ui.Signal[float64]
}

func (d *desk) cancelFiles() {
	if d.job == nil {
		return
	}
	d.job.cancel()
	d.job = nil
	d.transferNote.Set("")
	d.transferProgress.Set(-1)
}

func (l *clipboardLink) claimFiles(now time.Time, seq, id, current uint32) bool {
	if !l.fileGesture() || (id != 0 && id != current) {
		return false
	}
	if !now.Before(l.pending) && !l.pull(now, seq, false) {
		return false
	}
	if seq != l.pendingSeq {
		return false
	}
	*l = clipboardLink{shared: seq}
	return true
}

// Finder's Copy as Pathname uses one absolute POSIX path per line.
// Only an explicit Command-Option-C enables this interpretation.
func finderPaths(text string) []string {
	text = strings.TrimRight(text, "\r\n")
	names := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(names) > fileclip.MaxSelection {
		return nil
	}
	for i, p := range names {
		p = strings.TrimSuffix(p, "/")
		if !path.IsAbs(p) || path.Clean(p) != p || !fileclip.SafeName(path.Base(p)) || strings.ContainsRune(p, 0) {
			return nil
		}
		names[i] = p
	}
	return names
}

func (d *desk) beginFiles(paths []string, seq uint32, incoming bool) {
	if d.job != nil {
		hint(d.sessionUI, "已有文件正在传输。")
		return
	}
	link := d.session.FileChannel()
	if link == nil {
		problem(d.sessionUI, "当前 Mac 会话不支持文件传输。")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &fileJob{cancel: cancel, owner: d.session, sequence: seq, incoming: incoming}
	d.job = job
	direction := "发送到 Mac"
	if incoming {
		direction = "从 Mac 接收"
	}
	d.transferNote.Set(fmt.Sprintf("%s  ·  正在准备 %d 项", direction, len(paths)))
	user, post := d.user.Peek(), d.win.Update
	go func() {
		defer cancel()
		var last time.Time
		report := func(sent, total int64) {
			if time.Since(last) < 120*time.Millisecond {
				return
			}
			last = time.Now()
			note := fmt.Sprintf("%s  ·  %.1f MB", direction, float64(sent)/1e6)
			fraction := -1.0
			if total > 0 {
				fraction = min(1.0, float64(sent)/float64(total))
				note += fmt.Sprintf("  ·  %d%%", int(fraction*100))
			}
			post(func() {
				if d.job != job {
					return
				}
				if incoming && win32.ClipboardSequence() != seq {
					d.cancelFiles()
					hint(d.sessionUI, "Windows 已复制其他内容，本次接收已取消。")
					return
				}
				d.transferNote.Set(note)
				d.transferProgress.Set(fraction)
			})
		}
		var received fileclip.Batch
		var err error
		if incoming {
			var base string
			base, err = os.UserCacheDir()
			if err == nil {
				received, err = fileclip.Download(ctx, link, filepath.Join(base, "Tesser", "Clipboard"), paths, report)
			}
		} else {
			_, err = fileclip.Upload(ctx, link, user, paths, report)
		}
		post(func() { d.finishFiles(job, received, err) })
	}()
}

func (d *desk) finishFiles(job *fileJob, received fileclip.Batch, err error) {
	if d.job != job {
		go received.Discard()
		return
	}
	if job.incoming && err == nil && job.owner == d.session && d.state.Peek() == live && d.clipSync.Peek() && win32.ClipboardSequence() == job.sequence {
		offer, e := explorerFiles(received.Paths)
		if e == nil {
			if mygo.Clipboard.Write(offer) == nil {
				d.cancelFiles()
				d.publishFiles(received)
				return
			}
			// Clipboard viewers can hold an exclusive lock briefly. Never block
			// the UI or replace a newer Windows copy when the lock clears.
			if job.retries < 4 {
				delay := time.Duration(40<<job.retries) * time.Millisecond
				job.retries++
				post := d.win.Update
				time.AfterFunc(delay, func() { post(func() { d.finishFiles(job, received, nil) }) })
				return
			}
		}
	}
	d.cancelFiles()
	go received.Discard()
	if job.owner != d.session || d.state.Peek() != live || !d.clipSync.Peek() {
		return
	}
	if err != nil {
		switch {
		case errors.Is(err, fileclip.ErrLink):
			problem(d.sessionUI, "所选内容包含链接或特殊文件，请选择原始文件。")
		case errors.Is(err, fileclip.ErrName):
			problem(d.sessionUI, "账户路径或文件名不兼容，未完成复制。")
		case errors.Is(err, fileclip.ErrChanged):
			problem(d.sessionUI, "源文件在传输中发生变化，请重新复制。")
		case errors.Is(err, fileclip.ErrLimit):
			problem(d.sessionUI, "所选项目过多或目录过深，请分批复制。")
		case errors.Is(err, context.DeadlineExceeded):
			problem(d.sessionUI, "Mac 文件传输超时，请重试。")
		default:
			problem(d.sessionUI, "文件传输未完成，请检查两端的磁盘空间和访问权限。")
		}
		return
	}
	if !job.incoming {
		success(d.sessionUI, "已发送到 Mac「下载」文件夹。")
		return
	}
	if win32.ClipboardSequence() != job.sequence {
		hint(d.sessionUI, "Windows 已复制其他内容，本次接收已取消。")
	} else {
		problem(d.sessionUI, "Windows 剪贴板暂时不可用，请重新复制。")
	}
}

func (d *desk) publishFiles(received fileclip.Batch) {
	// Materialize CF_HDROP before exiting so Explorer can still paste after disconnect.
	flushErr := mygo.Clipboard.Flush()
	d.clip = clipboardLink{shared: win32.ClipboardSequence()}
	go received.Prune(time.Now())
	if flushErr != nil {
		success(d.sessionUI, "文件已就绪，请在退出 Tesser 前粘贴。")
		return
	}
	success(d.sessionUI, fmt.Sprintf("已复制 %d 项，可在 Windows 中按 Ctrl + V 粘贴。", len(received.Paths)))
}

// Offer Explorer a native file list with DROPEFFECT_COPY. In particular
// a file URL must not win over CF_HDROP or be pasted as an Internet shortcut.
func explorerFiles(paths []string) (transfer.Data, error) {
	if len(paths) == 0 {
		return transfer.Data{}, fileclip.ErrEmpty
	}
	data, err := transfer.FileData(paths...)
	if err != nil {
		return transfer.Data{}, err
	}
	files, err := data.Read(transfer.FileList)
	if err != nil {
		return transfer.Data{}, err
	}
	return transfer.New(transfer.NewItem(transfer.Bytes(transfer.FileList, files), transfer.Bytes("Preferred DropEffect", []byte{1, 0, 0, 0}))), nil
}
func (d *desk) fileOverlay() {
	ui.Show(func() bool { return d.transferNote.Get() != "" }, func() {
		row(14).Style(s.Attach(s.AnchorBottom, s.AnchorBottom), s.Bottom(22), s.Width(382), s.MaxWidth(s.Percent(94)), s.Padding(11, 14), s.Radius(10), s.Background(paper), s.BorderWidth(1), s.BorderColor(stroke),
			s.Shadow(s.BoxShadow{Y: 5, Blur: 18, Color: s.RGBA(0, 0, 0, .17)}), entrance).Children(func() {
			glyph("clipboard", 18, accent)
			ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(7)).Children(func() {
				ui.Text(d.transferNote).Style(s.FontSize(13), s.TextColor(ink))
				ui.ProgressBar(d.transferProgress).Label("文件传输进度").Style(s.Height(4))
			})
			ui.Button("取消传输").OnClick(d.cancelFiles)
		})
	})
}
