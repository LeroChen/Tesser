// Tesser. A multi-window Windows client for macOS screen sharing.
// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/LeroChen/Tesser/internal/eldaudio"
	"github.com/LeroChen/Tesser/internal/settings"
	"github.com/LeroChen/Tesser/internal/win32"
	_ "github.com/LeroChen/Tesser/locales"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	home = iota
	signIn
	waiting
	live
)

type desk struct {
	profiles
	sessionState
	displayState
	keyboardState
	pointerState
	wheelState
	clipboardState
	fileState
	toolbarState
	updates *updateManager

	windows              *windowSet
	navMode              *ui.Signal[int]
	win                  *mygo.Window
	hwnd                 uintptr
	path                 string
	focusSearch          func()
	libraryUI, sessionUI *ui.Context
}

func newDesk(path string, cfg settings.Config) *desk {
	d := &desk{navMode: ui.NewSignal(0), path: path}
	d.state = ui.NewSignal(home)
	d.addr = ui.NewSignal("")
	d.user = ui.NewSignal("")
	d.password = ui.NewSignal("")
	d.notice = ui.NewSignal("")
	d.mode = ui.NewSignal("")
	d.full = ui.NewSignal(cfg.FullScreen)
	d.toolbar = ui.NewSignal(false)
	d.pinned = ui.NewSignal(false)
	d.maximized = ui.NewSignal(false)
	d.hasCursor = ui.NewSignal(false)
	d.initProfiles(cfg)
	d.updates = newUpdates(cfg.AutoUpdate)
	d.transferNote = ui.NewSignal("")
	d.transferRate = ui.NewSignal("")
	d.transferProgress = ui.NewSignal(float64(-1))
	d.localClipboard = windowsClipboard{d}
	d.autoSync = ui.NewSignal(cfg.AutoSyncClipboard)
	d.resolution = ui.NewSignal(displayChoice(cfg.DisplayMode).title)
	d.showStats = ui.NewSignal(cfg.Stats)
	d.wheelSpeed = ui.NewSignal(wheelLabels[min(max(cfg.ScrollSpeed, 0), len(wheelLabels)-1)])
	d.kb = keymap.NewKeyboard(&win32.Layout{})
	d.modifiers = ui.NewSignal(loadModifiers(cfg.ModifierKeys))
	d.clipboardShortcut = ui.NewSignal(loadClipboardShortcut(cfg.ClipboardShortcut))
	return d
}

func (d *desk) windowOptions() mygo.WindowOptions {
	return mygo.WindowOptions{Title: "Tesser", Width: 1056, Height: 692, MinWidth: 740, MinHeight: 612,
		TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true, Vibrancy: mygo.VibrancySidebar, Content: ui.View(d.view)}
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--install-audio" {
		if err := eldaudio.InstallRuntime(); err != nil {
			slog.Error("Could not install optional audio runtime", "error", err)
			os.Exit(1)
		}
		return
	}
	root, err := os.UserConfigDir()
	if err != nil {
		slog.Error("Tesser startup failed", "error", err)
		os.Exit(1)
	}
	path := filepath.Join(root, "Tesser", "config.json")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	cfg, err := settings.Load(path)
	if err != nil {
		slog.Warn("Settings unavailable", "error", err)
		path = ""
	}
	var updates *updateManager
	mygo.App.WhenReady(func() {
		d := newDesk(path, cfg)
		if err != nil {
			d.notice.Set("无法读取本地设置。已暂停保存，以免覆盖原文件。")
		}
		group := newWindowSet(d)
		args := os.Args[1:]
		d.createWindow(group.libraryOptions(args))
		group.bindLibrary()
		updates = d.updates
		updates.start(d.win.Update)
		mygo.App.OnSecondInstance(func(args []string, _ string) { d.launch(args) })
		d.launch(args)
		d.updateTasks()
	})
	runErr := mygo.App.Run()
	if updates != nil {
		updates.stop()
	}
	if runErr != nil {
		slog.Error("Tesser startup failed", "error", runErr)
		os.Exit(1)
	}
}
