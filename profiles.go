// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LeroChen/Tesser/internal/settings"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type vault interface {
	Set(string, []byte) error
	Get(string) ([]byte, error)
	Delete(string) error
}

// Keep storage options local to the platform adapter. MyGo's default
// service and account key must remain stable across application updates.
type systemVault struct{ mygo.SecretsModule }

func (v systemVault) Set(key string, value []byte) error {
	return v.SecretsModule.Set(key, value)
}

type profiles struct {
	photos                        map[string]*coverPhoto
	draftPhoto                    *ui.Signal[*coverPhoto]
	fromLibrary                   bool
	prompt                        devicePrompt
	cfg                           settings.Config
	store                         vault
	remember, listMode            *ui.Signal[bool]
	query, ordering, library      *ui.Signal[string]
	page                          *ui.Signal[string]
	current, draftHost, draftName *ui.Signal[string]
	revision, draftCover          *ui.Signal[int]
	persistError                  string
}

func validHost(host string) bool {
	t, e := viewer.ParseURL(host)
	return host != "" && e == nil && t.Host != "" && !strings.ContainsAny(t.Host, " /@?#\t\n\\")
}

func (d *desk) initProfiles(cfg settings.Config) {
	cfg.DisplayMode = displayChoice(cfg.DisplayMode).key
	if cfg.Computers == nil {
		cfg.Computers = map[string]settings.Computer{}
	}
	seen := make(map[string]bool)
	ids := make(map[string]bool)
	cfg.Servers = slices.DeleteFunc(cfg.Servers, func(host string) bool {
		if seen[host] || !validHost(host) {
			return true
		}
		seen[host] = true
		c := cfg.Computers[host]
		if c.ID == "" {
			// Preserve existing Start menu links on the first load.
			c.ID = legacyDeviceID(host)
		}
		if raw, err := hex.DecodeString(c.ID); err != nil || len(raw) != 16 || ids[c.ID] {
			c.ID = newDeviceID()
		}
		ids[c.ID] = true
		cfg.Computers[host] = c
		return false
	})
	order := "最近使用"
	if cfg.SortByName {
		order = "设备名称"
	}
	d.profiles = profiles{
		cfg:        cfg,
		prompt:     devicePrompt{open: ui.NewSignal(false)},
		store:      systemVault{mygo.Secrets},
		photos:     make(map[string]*coverPhoto),
		draftPhoto: ui.NewSignal[*coverPhoto](nil),
		draftCover: ui.NewSignal(0),
		draftHost:  ui.NewSignal(""),
		draftName:  ui.NewSignal(""),
		current:    ui.NewSignal(""),
		remember:   ui.NewSignal(false),
		page:       ui.NewSignal("library"),
		listMode:   ui.NewSignal(cfg.ListView),
		query:      ui.NewSignal(""),
		ordering:   ui.NewSignal(order),
		library:    ui.NewSignal("全部设备"),
		revision:   ui.NewSignal(0),
	}
	if len(cfg.Servers) > 0 {
		d.pick(cfg.Servers[0])
		d.page.Set("library")
	} else {
		d.edit("")
	}
}
func (d *desk) pick(h string) {
	if remote := d.remoteFor(h); remote != nil {
		remote.bringForward()
		return
	}
	d.pickLogin(h, false)
}

func (d *desk) pickLogin(h string, requirePassword bool) {
	d.requirePassword = requirePassword
	d.current.Set(h)
	d.addr.Set(h)
	d.user.Set(d.cfg.Computers[h].Username)
	d.password.Set("")
	d.remember.Set(d.savedFor(h, d.user.Peek()))
	d.notice.Set("")
	d.page.Set("connect")
}
func (d *desk) name(h string) string {
	if title := d.cfg.Computers[h].DisplayName(); title != "" {
		return title
	}
	if t, e := viewer.ParseURL(h); e == nil {
		return strings.TrimSuffix(t.Host, ".local")
	}
	return "Mac"
}
func (d *desk) edit(h string) {
	d.password.Set("")
	d.fromLibrary = d.page.Peek() == "library" && h != ""
	if h != "" {
		d.current.Set(h)
	}
	d.draftPhoto.Set(d.photo(h))
	d.draftCover.Set(d.cfg.Computers[h].Cover)
	d.draftHost.Set(h)
	d.draftName.Set(d.cfg.Computers[h].Alias)
	d.notice.Set("")
	if h == "" {
		d.page.Set("add")
	} else {
		d.page.Set("edit")
	}
}
func (d *desk) commitDevice() {
	h := strings.TrimSpace(d.draftHost.Peek())
	if !validHost(h) {
		d.notice.Set("请填写 Mac 的 IP 地址或主机名。")
		return
	}
	old := ""
	if d.page.Peek() == "edit" {
		old = d.current.Peek()
	}
	key := endpoint(h)
	if old != "" && key == endpoint(old) {
		// Keep the original spelling and its credential-manager key.
		h = old
	}
	if old != h && slices.ContainsFunc(d.cfg.Servers, func(existing string) bool { return existing != old && endpoint(existing) == key }) {
		d.notice.Set("这台 Mac 已在设备列表中。")
		return
	}
	if old == "" && len(d.cfg.Servers) >= settings.MaxServers {
		d.notice.Set("设备列表已满，请先移除一台。")
		return
	}
	c := d.cfg.Computers[old]
	if old == "" {
		c = settings.Computer{ID: newDeviceID()}
	}
	if old != "" && old != h && d.remoteFor(old) != nil {
		d.notice.Set("请在断开这台 Mac 后更改地址。")
		return
	}
	if old != "" && old != h {
		if err := d.forget(old); err != nil {
			d.notice.Set(err.Error())
			return
		}
		d.cfg.RemoveServer(old)
		delete(d.photos, old)
		c = settings.Computer{ID: c.ID, Favorite: c.Favorite, Display: c.Display}
	}
	c.Cover = d.draftCover.Peek()
	c.CoverJPEG = ""
	delete(d.photos, h)
	if p := d.draftPhoto.Peek(); p != nil {
		c.CoverJPEG = p.encoded
		d.photos[h] = p
	}
	c.Alias = strings.TrimSpace(d.draftName.Peek())
	d.cfg.Computers[h] = c
	d.cfg.AddServer(h)
	if active := d.remoteFor(h); active != nil {
		active.cfg.Computers[active.addr.Peek()] = c
		active.refreshDevices()
		if active.win != nil {
			active.win.SetTitle(d.name(h) + " · Tesser")
		}
		d.showLibrary(d.library.Peek())
	} else {
		d.pick(h)
	}
	if old == "" {
		d.library.Set("全部设备")
	}
	if old != "" && d.fromLibrary {
		d.page.Set("library")
	} else {
		d.query.Set("")
	}
	d.revision.Update(func(i int) int { return i + 1 })
	d.save()
	d.updateTasks()
}
func (d *desk) removeDevice(h string) error {
	if d.remoteFor(h) != nil {
		return fmt.Errorf("请先断开这台 Mac，再移除设备。")
	}
	if err := d.forget(h); err != nil {
		return err
	}
	d.cfg.RemoveServer(h)
	d.updateTasks()
	delete(d.photos, h)
	d.revision.Update(func(i int) int { return i + 1 })
	if len(d.cfg.Servers) > 0 {
		d.current.Set(d.cfg.Servers[0])
		d.showLibrary(d.library.Peek())
	} else {
		d.current.Set("")
		d.showLibrary("全部设备")
	}
	d.save()
	return nil
}
func secretKey(h, user string) string {
	return fmt.Sprintf("ard-%x", sha256.Sum256([]byte(h+"\x00"+user)))
}
func (d *desk) savedFor(h, user string) bool {
	return user != "" && user == d.cfg.Computers[h].SavedAccount
}
func (d *desk) forget(h string) error {
	c := d.cfg.Computers[h]
	if c.SavedAccount == "" {
		return nil
	}
	if err := d.store.Delete(secretKey(h, c.SavedAccount)); err != nil && err != mygo.ErrSecretNotFound {
		return fmt.Errorf("未能从 Windows 凭据管理器移除密码，请稍后重试。")
	}
	c.SavedAccount = ""
	d.cfg.Computers[h] = c
	return nil
}
func (d *desk) record(host, user string, remember bool, password string) {
	c := d.cfg.Computers[host]
	c.Username = user
	c.Last = time.Now()
	if c.SavedAccount != "" && (!remember || user != c.SavedAccount) {
		if err := d.forget(host); err == nil {
			c.SavedAccount = ""
		} else {
			d.persistError = err.Error()
			remember = false
		}
	}
	if remember {
		if err := d.store.Set(secretKey(host, user), []byte(password)); err == nil {
			c.SavedAccount = user
		} else {
			d.persistError = "密码保存失败"
		}
	}
	d.cfg.Computers[host] = c
	d.cfg.AddServer(host)
	d.updateTasks()
	d.revision.Update(func(i int) int { return i + 1 })
}

func (d *desk) save() {
	if d.path == "" {
		return
	}
	d.cfg.ListView = d.listMode.Peek()
	d.cfg.SortByName = d.ordering.Peek() == "设备名称"
	d.cfg.FullScreen = d.full.Peek()
	d.cfg.DisplayMode = displayChoice(d.resolution.Peek()).key
	d.cfg.Stats = d.showStats.Peek()
	d.cfg.AutoUpdate = d.updates.auto.Peek()
	d.cfg.ScrollSpeed = max(0, slices.Index(wheelLabels, d.wheelSpeed.Peek()))
	d.cfg.ModifierKeys = d.modifiers.Peek().config()
	d.cfg.ClipboardShortcut = d.clipboardShortcut.Peek().id
	d.cfg.AutoSyncClipboard = d.autoSync.Peek()
	const failedSave = "无法保存本地设置，请检查磁盘空间和写入权限。"
	if d.cfg.Save(d.path) != nil {
		d.persistError = failedSave
		d.notice.Set(failedSave)
		return
	}
	if d.persistError == failedSave {
		d.persistError = ""
	}
	if d.notice.Peek() == failedSave {
		d.clearError()
	}
}
