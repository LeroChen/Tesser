// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type updatePhase int

const (
	updateOffline updatePhase = iota
	updateIdle
	updateChecking
	updateAvailable
	updateInstalling
	updateReady
)

type updateStatus struct {
	phase   updatePhase
	detail  string
	release *mygo.Update
}

// Only the library owns an updater. UI state changes on the main thread.
// Downloads and signature verification are delegated to the packaged MyGo
// updater, whose feed and public key are fixed at build time.
type updateManager struct {
	auto    *ui.Signal[bool]
	status  *ui.Signal[updateStatus]
	post    func(func())
	check   func(context.Context) (*mygo.Update, error)
	install func(context.Context, *mygo.Update, func(int64, int64)) error
	ctx     context.Context
	cancel  context.CancelFunc
	workers sync.WaitGroup
}

func newUpdates(auto bool) *updateManager {
	return &updateManager{
		auto:   ui.NewSignal(auto),
		status: ui.NewSignal(updateStatus{detail: "此版本未启用在线更新"}),
		check:  mygo.Updater.Check,
		install: func(ctx context.Context, r *mygo.Update, progress func(int64, int64)) error {
			return r.Install(ctx, progress)
		},
	}
}

func (u *updateManager) start(post func(func())) {
	if !mygo.Updater.Enabled() {
		return
	}
	u.post = post
	u.ctx, u.cancel = context.WithCancel(context.Background())
	detail := "从 GitHub 获取稳定版本"
	if mygo.Updater.RolledBack() != "" {
		detail = "上次更新启动失败，已恢复到当前版本"
	}
	u.status.Set(updateStatus{phase: updateIdle, detail: detail})
	u.workers.Go(func() {
		timer := time.NewTimer(10 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-u.ctx.Done():
				return
			case <-timer.C:
				post(func() { u.run(true) })
				timer.Reset(24 * time.Hour)
			}
		}
	})
}

// Wait for any final file replacement to finish after the UI exits.
func (u *updateManager) stop() {
	if u.cancel != nil {
		u.cancel()
		u.workers.Wait()
	}
}

func (u *updateManager) run(background bool) {
	if u.ctx == nil || u.ctx.Err() != nil || background && !u.auto.Peek() {
		return
	}
	status := u.status.Peek()
	if status.phase == updateAvailable {
		u.download(status.release)
		return
	}
	if status.phase != updateIdle {
		return
	}
	u.status.Set(updateStatus{phase: updateChecking, detail: "正在检查更新…"})
	u.workers.Go(func() {
		ctx, cancel := context.WithTimeout(u.ctx, 30*time.Second)
		defer cancel()
		release, err := u.check(ctx)
		u.post(func() {
			if u.ctx.Err() != nil {
				return
			}
			switch {
			case err != nil:
				u.status.Set(updateStatus{phase: updateIdle, detail: "暂时无法检查更新，请稍后重试"})
			case release == nil:
				u.status.Set(updateStatus{phase: updateIdle, detail: "已是最新版本"})
			case u.auto.Peek():
				u.download(release)
			default:
				u.status.Set(updateStatus{phase: updateAvailable, detail: "发现新版本 " + release.Version, release: release})
			}
		})
	})
}

func (u *updateManager) download(r *mygo.Update) {
	u.status.Set(updateStatus{phase: updateInstalling, detail: "正在下载 " + r.Version})
	u.workers.Go(func() {
		ctx, cancel := context.WithTimeout(u.ctx, 15*time.Minute)
		defer cancel()
		last := -1
		err := u.install(ctx, r, func(n, total int64) {
			if total <= 0 {
				return
			}
			percent := int(100 * float64(n) / float64(total))
			if percent == last {
				return
			}
			last = percent
			detail := fmt.Sprintf("正在下载 %s · %d%%", r.Version, percent)
			if n >= total {
				detail = "正在验证签名并安装更新…"
			}
			u.post(func() {
				if u.status.Peek().phase == updateInstalling {
					u.status.Set(updateStatus{phase: updateInstalling, detail: detail})
				}
			})
		})
		u.post(func() {
			if err != nil {
				u.status.Set(updateStatus{phase: updateIdle, detail: "更新未完成，请重新检查更新"})
				return
			}
			u.status.Set(updateStatus{phase: updateReady, detail: "已安装 " + r.Version + "，下次启动生效"})
		})
	})
}

func (d *desk) updateSettings() {
	u := d.updates
	title := "Tesser"
	if version := mygo.App.Version(); version != "" {
		title += " " + version
	}
	settingGroup("应用更新", func() {
		settingRow("info", title, func() string { return u.status.Get().detail }, nil, func() {
			ui.Dynamic(func() {
				switch u.status.Get().phase {
				case updateIdle:
					ui.Button("检查更新").OnClick(func() { u.run(false) })
				case updateAvailable:
					ui.Button("下载并安装").OnClick(func() { u.run(false) })
				case updateChecking, updateInstalling:
					ui.Text("请稍候").Style(s.FontSize(12), s.TextColor(mist))
				case updateReady:
					glyph("check", 18, accent)
				}
			})
		})
		ui.Show(func() bool { return u.status.Get().phase != updateOffline }, func() {
			ui.Divider()
			settingRow("clock", "自动更新", func() string { return "后台检查并安装稳定版，下次启动生效" }, nil, func() {
				ui.Switch(u.auto, "").Label("自动更新").OnChange(func() {
					d.save()
					if u.auto.Peek() {
						u.run(true)
					}
				})
			})
		})
	})
}
