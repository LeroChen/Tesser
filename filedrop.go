package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// Only accept native file lists. Negotiating Copy exclusively prevents
// Explorer from removing a source after a successful drop.
func (d *desk) bindFileDrop(surface ui.Element) {
	over := ui.NewSignal(false)
	surface.OnDataDragOver(func(_ transfer.Offer, inside bool) { over.Set(inside) })
	surface.OnDataDrop(transfer.DropOptions{Formats: []transfer.Format{transfer.FileList}, Operations: transfer.Copy}, func(drop transfer.Drop) {
		over.Set(false)
		if drop.Operation != transfer.Copy || d.state.Peek() != live {
			return
		}
		if !d.clipSync.Peek() {
			hint(d.sessionUI, "请先开启剪贴板同步。")
			return
		}
		if d.session == nil || !d.session.FileCopyAvailable() {
			problem(d.sessionUI, "当前 Mac 会话不支持文件传输。")
			return
		}
		paths, err := drop.Data.Files()
		if err != nil || len(paths) == 0 {
			problem(d.sessionUI, "未能读取拖入的文件。")
			return
		}
		d.beginFiles(paths, 0, false)
	})
	ui.Show(over, func() {
		ui.Text(func() string {
			if !d.clipSync.Get() {
				return "请先开启剪贴板同步"
			}
			if d.transferNote.Get() != "" {
				return "请等待当前传输完成"
			}
			return "松开即可复制到 Mac「下载」"
		}).PassThrough(true).Style(s.Attach(s.AnchorCenter, s.AnchorCenter), s.Background(paper), s.Radius(10), s.Padding(14, 20), s.BorderWidth(1), s.BorderColor(accent), s.TextColor(ink), s.FontSize(14), entrance)
	})
}
