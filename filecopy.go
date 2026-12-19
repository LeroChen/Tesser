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
	"github.com/LeroChen/Tesser/viewer"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// One explicit user gesture owns a job. Completion has to match both the
// session and the gesture, even when a previous worker is still unwinding.
type fileJob struct {
	cancel   context.CancelFunc
	owner    *viewer.Session
	incoming bool
}

type fileState struct {
	selection        *fileSelection
	job              *fileJob
	transferNote     *ui.Signal[string]
	transferRate     *ui.Signal[string]
	transferProgress *ui.Signal[float64]
}

func (d *desk) cancelFiles() {
	if d.job == nil {
		return
	}
	d.job.cancel()
	d.job = nil
	d.transferNote.Set("")
	d.transferRate.Set("")
	d.transferProgress.Set(-1)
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

func (d *desk) fileJob(incoming bool, count int, parent context.Context) (*fileJob, context.Context, fileclip.Progress) {
	ctx, cancel := context.WithCancel(parent)
	job := &fileJob{cancel: cancel, owner: d.session, incoming: incoming}
	d.job = job
	direction := "发送到 Mac"
	if incoming {
		direction = "从 Mac 接收"
	}
	d.transferNote.Set(fmt.Sprintf("%s  ·  正在准备 %d 项", direction, count))
	post := d.win.Update
	started := time.Now()
	var last time.Time
	report := func(sent, total int64) {
		now := time.Now()
		if now.Sub(last) < 120*time.Millisecond {
			return
		}
		last = now
		note := direction
		fraction := -1.0
		if total > 0 {
			fraction = min(1.0, float64(sent)/float64(total))
			note += fmt.Sprintf("  ·  %d%%", int(fraction*100))
		}
		note += fmt.Sprintf("  ·  %.1f MB", float64(sent)/1e6)
		rate := ""
		if elapsed := now.Sub(started); elapsed >= 500*time.Millisecond && sent > 0 {
			rate = fmt.Sprintf("  ·  %.1f MB/s", float64(sent)/1e6/elapsed.Seconds())
		}
		post(func() {
			if d.job != job {
				return
			}
			d.transferNote.Set(note)
			d.transferRate.Set(rate)
			d.transferProgress.Set(fraction)
		})
	}
	return job, ctx, report
}

func (d *desk) receiveFiles(s *fileSelection, paths []string) {
	if d.job != nil {
		hint(d.sessionUI, "已有文件正在传输，请稍后重新复制。")
		s.close()
		return
	}
	link := d.session.FileChannel()
	if link == nil {
		s.close()
		return
	}
	job, ctx, report := d.fileJob(true, len(paths), s.ctx)
	post := d.win.Update
	go func() {
		defer job.cancel()
		go s.watchOwner(ctx, job.cancel)
		base, err := os.UserCacheDir()
		var batch fileclip.Batch
		if err == nil {
			batch, err = fileclip.Download(ctx, link, filepath.Join(base, "Tesser", "Clipboard"), paths, report)
		}
		if err == nil && (ctx.Err() != nil || !s.native.Current()) {
			batch.Discard()
			err = context.Canceled
		}
		if err == nil {
			go batch.Prune(time.Now())
		}
		s.resolve(batch.Paths, err)
		post(func() {
			if d.job != job {
				return
			}
			d.cancelFiles()
			if !d.fileSession(job) || s != d.selection {
				return
			}
			if err != nil {
				d.clearSelection()
				d.fileError(err)
				return
			}
			success(d.sessionUI, fmt.Sprintf("已接收 %d 项。", len(batch.Paths)))
		})
	}()
}

func (d *desk) sendFiles(paths []string, source *fileSelection) {
	if d.job != nil {
		hint(d.sessionUI, "已有文件正在传输。")
		return
	}
	link := d.session.FileChannel()
	if link == nil {
		problem(d.sessionUI, "当前 Mac 会话不支持文件传输。")
		return
	}
	job, ctx, report := d.fileJob(false, len(paths), context.Background())
	if source != nil {
		d.transferNote.Set("正在从另一台 Mac 获取文件…")
	}
	user, post := d.user.Peek(), d.win.Update
	go func() {
		defer job.cancel()
		var err error
		if source != nil {
			paths, err = source.read(ctx)
		}
		if err == nil {
			_, err = fileclip.Upload(ctx, link, user, paths, report)
		}
		post(func() {
			if d.job != job {
				return
			}
			d.cancelFiles()
			if !d.fileSession(job) {
				return
			}
			if err != nil {
				d.fileError(err)
				return
			}
			success(d.sessionUI, "已发送到 Mac「下载」文件夹。")
		})
	}()
}

func (d *desk) fileSession(job *fileJob) bool {
	return job.owner == d.session && d.state.Peek() == live
}

func (d *desk) fileError(err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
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
}

func (d *desk) fileOverlay() {
	size := ui.Current().Size()
	compact := func() bool { return size.Get().Height < compactOverlayHeight }
	detail := func() string { return d.transferNote.Get() + d.transferRate.Get() }
	ui.Show(func() bool { return d.transferNote.Get() != "" }, func() {
		row(10).Style(s.Attach(s.AnchorBottom, s.AnchorBottom), s.Bottom(func() float32 {
			if compact() {
				return 6
			}
			return 22
		}), s.Width(448), s.MaxWidth(s.Percent(94)), s.Padding(5, 10), s.Radius(10), s.Background(paper), s.BorderWidth(1), s.BorderColor(stroke),
			s.Shadow(s.BoxShadow{Y: 5, Blur: 18, Color: s.RGBA(0, 0, 0, .17)}), entrance).Children(func() {
			ui.Show(func() bool { return !compact() }, func() { glyph("clipboard", 18, accent) })
			ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(5)).Children(func() {
				ui.Text(func() string {
					if size.Get().Width < 470 {
						return d.transferNote.Get()
					}
					return detail()
				}).Tooltip(detail).Style(s.FontSize(13), s.TextColor(ink), s.SingleLine(true), s.Ellipsis("…"))
				ui.ProgressBar(d.transferProgress).Label("文件传输进度").Style(s.Height(4))
			})
			ui.Button("取消传输").Style(s.Height(30)).OnClick(func() {
				if d.job != nil && d.job.incoming {
					d.clearSelection()
				}
				d.cancelFiles()
				hint(d.sessionUI, "已取消文件传输。")
			})
		})
	})
}
