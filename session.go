// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/LeroChen/Tesser/internal/mf"
	"github.com/LeroChen/Tesser/rfb"
	"github.com/LeroChen/Tesser/viewer"
	"github.com/egoist/mygo/ui"
)

type sessionState struct {
	requirePassword, fromShortcut bool
	addr, user, password, notice  *ui.Signal[string]
	state                         *ui.Signal[int]
	generation                    int
	cancel                        context.CancelFunc
	firstFrame                    *time.Timer
	session                       *viewer.Session
	canvas                        ui.Element
}

type connectionRequest struct {
	target               viewer.Target
	host, user, password string
	remember             bool
	size                 image.Point
	density              int
}

func (d *desk) useStoredPassword(host, user string) bool {
	return !d.requirePassword && d.remember.Peek() && d.savedFor(host, user)
}

// Capture credentials on the UI thread. A cancelled worker must not read new input.
func (d *desk) start() {
	inSession := d.state.Peek() == signIn
	if !inSession && (d.state.Peek() != home || d.page.Peek() != "connect") {
		return
	}
	if active := d.remoteFor(d.addr.Peek()); active != nil && active != d {
		active.bringForward()
		return
	}
	r := connectionRequest{
		host: strings.TrimSpace(d.addr.Peek()), user: strings.TrimSpace(d.user.Peek()),
		password: d.password.Peek(), remember: d.remember.Peek(),
	}
	target, err := viewer.ParseURL(r.host)
	if err != nil || r.host == "" {
		d.notice.Set("请输入有效的 Mac 地址。")
		return
	}
	r.target = target
	if r.user == "" || (r.password == "" && !d.useStoredPassword(r.host, r.user)) {
		d.notice.Set("请输入 Mac 的账户名称和登录密码。")
		return
	}
	if d.windows == nil {
		return
	}
	d.password.Set("")
	if inSession {
		d.notice.Set("正在连接 Mac…")
		d.state.Set(waiting)
		d.win.SetMinimumSize(364, 180)
		if d.full.Peek() {
			d.win.SetFullScreen(true)
		}
		d.begin(r)
		return
	}
	d.clearError()
	d.page.Set("library")
	d.windows.open(r)
}

func (d *desk) begin(r connectionRequest) {
	d.generation++
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	d.cancel = cancel
	d.prepareDisplay()
	r.size, r.density = d.requested, d.density
	go d.connect(ctx, d.generation, r, d.store, d.win.Update)
}

var errSavedPassword = errors.New("saved password unavailable")

func (r *connectionRequest) dial(ctx context.Context, store vault, publish func(func())) (*viewer.Session, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if r.password == "" {
		b, err := store.Get(secretKey(r.host, r.user))
		if err != nil || len(b) == 0 {
			return nil, errSavedPassword
		}
		r.password = string(b)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	opts := rfb.Options{
		ClientName:      "Tesser",
		Password:        func() (string, string, error) { return r.user, r.password, nil },
		MaxClipboard:    clipboardTextLimit,
		HighPerformance: &rfb.HighPerformance{Size: r.size, Density: r.density},
	}
	return viewer.Connect(ctx, r.target.Addr(), opts, mf.Auto, publish)
}

func (d *desk) connect(ctx context.Context, gen int, req connectionRequest, store vault, post func(func())) {
	publish := func(apply func()) {
		post(func() {
			// Transport callbacks also release buffers. Always run them,
			// but never paint an old session into a new one.
			apply()
			if gen == d.generation {
				d.presentFrame()
			}
		})
	}
	conn, err := req.dial(ctx, store, publish)
	if errors.Is(ctx.Err(), context.Canceled) {
		if conn != nil {
			conn.Close()
		}
		return
	}
	post(func() {
		if gen != d.generation || d.state.Peek() != waiting {
			if conn != nil {
				go conn.Close()
			}
			return
		}
		if d.cancel != nil {
			d.cancel()
			d.cancel = nil
		}
		if err != nil {
			d.requirePassword = errors.Is(err, errSavedPassword) || errors.Is(err, rfb.ErrLoginRejected)
			d.failed(connectionFailure(err))
			return
		}
		d.connected(conn, req)
		req.password = ""
	})
}

func connectionFailure(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "连接超时，请确认 Mac 已开启屏幕共享。"
	case errors.Is(err, errSavedPassword):
		return "无法读取已保存的密码，请重新输入。"
	case errors.Is(err, rfb.ErrNoHighPerformance):
		return "此 Mac 当前不支持高性能屏幕共享。"
	case errors.Is(err, rfb.ErrLoginRejected):
		return "Mac 未接受登录，请检查账户短名称和密码。"
	case errors.Is(err, rfb.ErrSessionSelectionDenied):
		return "Mac 未允许高性能会话，请先在 Mac 上登录后重试。"
	default:
		return "连接失败，请检查 Mac 地址、屏幕共享权限和登录信息。"
	}
}

func (d *desk) connected(conn *viewer.Session, req connectionRequest) {
	d.requirePassword = false
	d.session = conn
	if d.requested == (image.Point{}) {
		d.requested = rfb.OriginalDisplaySize(conn.OriginalSize)
	}
	main := d.owner()
	main.persistError = ""
	main.record(req.host, req.user, req.remember, req.password)
	main.save()
	if main.persistError != "" {
		problem(main.libraryUI, main.persistError)
	}
	d.bindClipboard(conn)
	d.bindSession(conn, req.host)
	d.notice.Set(fmt.Sprintf("正在准备高性能桌面  ·  %d × %d", d.requested.X, d.requested.Y))
	post := d.win.Update
	d.firstFrame = time.AfterFunc(12*time.Second, func() {
		post(func() {
			if d.session == conn && d.state.Peek() == waiting {
				d.failed(mediaFailure(rfb.ErrMediaNotArrived))
			}
		})
	})
	go func() {
		err := conn.Run()
		post(func() {
			if d.session != conn {
				return
			}
			if err == nil {
				d.disconnect()
				return
			}
			if errors.Is(err, rfb.ErrMediaOtherViewer) || errors.As(err, new(*rfb.MediaRefusedError)) {
				d.failed(mediaFailure(err))
			} else {
				d.failed("与 Mac 的连接已断开，请检查网络后重试。")
			}
		})
	}()
}

func (d *desk) bindSession(conn *viewer.Session, host string) {
	conn.OnName = func(name string) {
		if d.session != conn || name == "" {
			return
		}
		main := d.owner()
		c := main.cfg.Computers[host]
		if name == c.Name {
			return
		}
		c.Name = name
		main.cfg.Computers[host] = c
		d.cfg.Computers[host] = c
		d.refreshDevices()
		main.refreshDevices()
		main.save()
		d.win.SetTitle(d.name(host) + " · Tesser")
	}
	conn.OnMediaFallback = func(reason error) {
		if d.session == conn {
			d.failed(mediaFailure(reason))
		}
	}
	conn.OnResizeRefused = func() {
		if d.session != conn {
			return
		}
		d.dynamic = false
		d.alignWindow()
		d.cancelResize()
		problem(d.sessionUI, "Mac 未接受分辨率更改，已保留当前画面。")
	}
}

func (d *desk) cancelFirstFrame() {
	if d.firstFrame != nil {
		d.firstFrame.Stop()
		d.firstFrame = nil
	}
}

func mediaFailure(reason error) string {
	switch {
	case errors.Is(reason, rfb.ErrMediaOtherViewer):
		return "另一台设备正在使用高性能屏幕共享，请先断开该会话。"
	case errors.Is(reason, rfb.ErrMediaNotArrived):
		return "未收到高性能画面，请检查两台电脑的网络连接后重试。"
	case errors.As(reason, new(*rfb.MediaRefusedError)):
		return "Mac 拒绝了高性能会话，请检查屏幕共享设置后重试。"
	default:
		return "高性能视频流不可用，请重新连接。"
	}
}
func (d *desk) presentFrame() {
	v := d.session
	if v == nil || v.Screen == nil || v.Media == "" {
		return
	}
	if d.state.Peek() == waiting {
		d.cancelFirstFrame()
		d.state.Set(live)
		d.owner().refreshDevices()
		if d.win != nil {
			d.win.SetTitle(d.name(d.addr.Peek()) + " · Tesser")
			if d.win.IsMinimized() {
				v.SetBackground(true)
			} else {
				d.focusRemote()
			}
		}
		d.scheduleResize()
		d.updateStats()
	}
	d.observeFrameSize(image.Pt(v.Size()))
	newFrame := v.FrameID != d.lastFrame
	d.lastFrame = v.FrameID
	if d.positioned && d.canvas.Valid() {
		// The video can move under a stationary cursor after a resize.
		d.position(d.x, d.y)
	}
	if !newFrame {
		return
	}
	if d.canvas.Valid() {
		d.canvas.Repaint()
	}
}

func (d *desk) shutdown() {
	d.password.Set("")
	d.generation++
	d.cancelFirstFrame()
	d.cancelResize()
	d.resizeFastUntil = time.Time{}
	d.resetStats()
	d.cancelFiles()
	d.release()
	d.clip = clipboardLink{}
	d.sessionUI = nil
	d.nativeCursor.Close()
	d.fallback = cursorBitmap{}
	d.lastMove = time.Time{}
	d.lastFrame, d.drawnFrame = 0, 0
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	if active := d.session; active != nil {
		d.session = nil
		go active.Close()
	}
}
