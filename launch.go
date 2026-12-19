package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/LeroChen/Tesser/internal/win32"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Links identify only an existing library entry. Never accept an arbitrary
// endpoint, account, password or display override on the command line.
func legacyDeviceID(host string) string {
	digest := sha256.Sum256([]byte("Tesser/connection/v1\x00" + host))
	return hex.EncodeToString(digest[:16])
}
func newDeviceID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func (d *desk) resolveLaunch(args []string) string {
	if len(args) != 2 || args[0] != "--connect" || len(args[1]) != 32 {
		return ""
	}
	for _, h := range d.cfg.Servers {
		if d.cfg.Computers[h].ID == args[1] {
			return h
		}
	}
	return ""
}
func shortcutName(name string) string {
	safe := strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			return -1
		}
		if strings.ContainsRune("\\/:*?\"<>|", c) {
			return '-'
		}
		return c
	}, name)
	letters := []rune(safe)
	safe = strings.Trim(string(letters[:min(48, len(letters))]), " .")
	if strings.EqualFold(filepath.Ext(safe), ".lnk") {
		safe = strings.TrimSuffix(safe, filepath.Ext(safe))
	}
	safe = strings.Trim(safe, " .")
	if safe == "" {
		safe = "Mac"
	}
	stem, _, _ := strings.Cut(safe, ".")
	if !filepath.IsLocal(strings.TrimSpace(stem)) || strings.EqualFold(safe, "Tesser") {
		safe = "Mac - " + safe
	}
	return safe + ".lnk"
}

func (d *desk) shortcutMenu(h string) func(*ui.Menu) {
	ctx := ui.Current()
	return func(m *ui.Menu) {
		m.Item("添加到开始菜单").OnClick(func() { d.addShortcut(ctx, h, win32.StartMenu, "开始菜单") })
		m.Item("添加到桌面").OnClick(func() { d.addShortcut(ctx, h, win32.Desktop, "桌面") })
	}
}

func (d *desk) shortcutButton(h string) ui.Element {
	return commandButton("shortcut", "快捷方式").Label("添加快捷方式").Menu(d.shortcutMenu(h))
}

// Sort by stable ID so connecting to another Mac never changes the numbers.
// Skip numbers already used by an explicit device name.
func (d *desk) linkName(h string) string {
	name := shortcutName(d.name(h))
	var ids []string
	used := map[string]bool{}
	for _, other := range d.cfg.Servers {
		label := shortcutName(d.name(other))
		if strings.EqualFold(label, name) {
			ids = append(ids, d.cfg.Computers[other].ID)
		}
		used[strings.ToLower(label)] = true
	}
	if len(ids) < 2 {
		return name
	}
	slices.Sort(ids)
	rank := slices.Index(ids, d.cfg.Computers[h].ID)
	for i := 1; ; i++ {
		candidate := strings.TrimSuffix(name, ".lnk") + " (" + strconv.Itoa(i) + ").lnk"
		if used[strings.ToLower(candidate)] {
			continue
		}
		if rank <= 0 {
			return candidate
		}
		rank--
	}
}

func (d *desk) addShortcut(ctx *ui.Context, h string, loc win32.ShortcutLocation, label string) {
	if d.win == nil {
		return
	}
	name := d.linkName(h)
	id := d.cfg.Computers[h].ID
	kind := deviceKind(d.cfg.Computers[h].Name, d.name(h), h)
	post := d.win.Update
	exe, err := os.Executable()
	if err != nil {
		problem(ctx, "无法定位 Tesser，请重新打开程序。")
		return
	}
	go func() {
		icon, err := deviceIconPath(kind)
		if err != nil {
			post(func() { problem(ctx, "无法保存设备图标，请检查本地存储空间。") })
			return
		}
		path, err := win32.CreateShortcut(loc, name, exe, id, icon)
		post(func() {
			reveal := func() { mygo.Shell.ShowItemInFolder(path) }
			switch {
			case loc == win32.StartMenu && (err == nil || errors.Is(err, os.ErrExist)):
				startMenuNotice(ctx, name, err == nil, reveal)
			case err == nil:
				toastAction(ctx, "success", "已添加到"+label+"  ·  "+strings.TrimSuffix(name, ".lnk"), "查看位置", reveal)
			case errors.Is(err, os.ErrExist):
				toastAction(ctx, "info", label+"已有同名项目，未覆盖。", "查看位置", reveal)
			default:
				problem(ctx, "无法创建快捷方式，请检查"+label+"写入权限。")
			}
		})
	}()
}

func startMenuNotice(ctx *ui.Context, name string, created bool, reveal func()) {
	title, kind := "应用列表已有同名项目，未覆盖", "info"
	detail := "请先定位并核对快捷方式，再右键固定到开始。"
	if created {
		title, kind = "已添加到「开始」的应用列表", "success"
		detail = "点击定位，右键快捷方式选择「固定到开始」。"
	}
	ctx.AddToast(ui.Toast{ID: "start:" + name, Title: title, Type: kind,
		Description: detail,
		Action:      "定位", OnAction: reveal, Timeout: 10 * time.Second})
}

func (d *desk) taskList() []mygo.JumpListTask {
	var tasks []mygo.JumpListTask
	for _, h := range d.cfg.Servers {
		if !d.savedFor(h, d.cfg.Computers[h].Username) {
			continue
		}
		tasks = append(tasks, mygo.JumpListTask{Title: "连接 " + d.name(h), Args: []string{"--connect", d.cfg.Computers[h].ID}})
		if len(tasks) == 5 {
			break
		}
	}
	return tasks
}
func (d *desk) updateTasks() {
	if d.win == nil || d.path == "" {
		return
	}
	if err := mygo.App.JumpList.SetTasks(d.taskList()); err != nil {
		slog.Warn("Taskbar shortcuts unavailable")
	}
}

func (d *desk) activateDevice(h string) {
	if d.state.Peek() != home {
		return
	}
	if active := d.remoteFor(h); active != nil {
		active.bringForward()
		return
	}
	user := d.cfg.Computers[h].Username
	if d.windows != nil && d.savedFor(h, user) {
		if target, err := viewer.ParseURL(h); err == nil {
			d.windows.open(connectionRequest{host: h, user: user, remember: true, target: target})
			return
		}
	}
	d.pick(h)
	d.bringForward()
}

// A shortcut owns its own login and retry UI, even with no stored
// credential. Do not navigate or activate an already open library.
func (g *windowSet) prepareShortcut(h string) (*desk, connectionRequest, bool) {
	root := g.library
	user := root.cfg.Computers[h].Username
	target, err := viewer.ParseURL(h)
	r := connectionRequest{host: h, user: user, target: target, remember: root.savedFor(h, user)}
	d, fresh := g.reserve(r)
	if fresh {
		d.fromShortcut = true
		if !r.remember || err != nil {
			d.notice.Set("")
			d.state.Set(signIn)
			if err != nil {
				d.notice.Set("设备地址无效，请在设备库中更新地址。")
			}
		}
	}
	return d, r, fresh
}

func (d *desk) launch(args []string) {
	if d.state.Peek() != home {
		return
	}
	if len(args) == 0 || args[0] != "--connect" {
		d.bringForward()
		return
	}
	h := d.resolveLaunch(args)
	if h == "" {
		if d.prompt.open.Peek() {
			d.bringForward()
			return
		}
		d.showLibrary("全部设备")
		d.notice.Set("找不到该设备。请在设备库重新创建快捷方式。")
		d.bringForward()
		return
	}
	if d.windows == nil {
		d.activateDevice(h)
		return
	}
	remote, r, fresh := d.windows.prepareShortcut(h)
	if !fresh {
		remote.bringForward()
		return
	}
	remote.openRemoteWindow(false)
	if remote.state.Peek() == waiting {
		remote.begin(r)
	}
}
