package win32

import (
	"errors"
	"github.com/LeroChen/Tesser/viewer/keymap"
	"golang.org/x/sys/windows"
	"sync"
	"sync/atomic"
	"unsafe"
)

var (
	hook            = user32.NewProc("SetWindowsHookExW")
	unhook          = user32.NewProc("UnhookWindowsHookEx")
	nextHook        = user32.NewProc("CallNextHookEx")
	currentState    = user32.NewProc("GetKeyboardState")
	activeWindow    = user32.NewProc("GetForegroundWindow")
	parentOf        = user32.NewProc("IsChild")
	post            = user32.NewProc("PostMessageW")
	getLayout       = user32.NewProc("GetKeyboardLayout")
	mapVK           = user32.NewProc("MapVirtualKeyExW")
	translate       = user32.NewProc("ToUnicodeEx")
	queryKey        = user32.NewProc("GetAsyncKeyState")
	messageCallback = windows.NewCallback(onMessage)
	commandCallback = windows.NewCallback(onCommand)
	installed       atomic.Pointer[binding]
	command         atomic.Pointer[binding]
)

type binding struct {
	handle              uintptr
	receive             func(keymap.WinKey) bool
	leftHeld, rightHeld bool
}
type keyMessage struct {
	target    uintptr
	kind      uint32
	vk, flags uintptr
	timestamp uint32
}

func attach(b *binding, slot *atomic.Pointer[binding], kind, callback, thread uintptr) (func(), error) {
	if b.handle == 0 || !slot.CompareAndSwap(nil, b) {
		return nil, errors.New("invalid or duplicate Tesser keyboard target")
	}
	h, _, e := hook.Call(kind, callback, 0, thread)
	if h == 0 {
		slot.CompareAndSwap(b, nil)
		return nil, e
	}
	return sync.OnceFunc(func() {
		if slot.CompareAndSwap(b, nil) {
			unhook.Call(h)
		}
	}), nil
}

// Install runs on the MyGo window thread. An unhandled event always
// continues through the regular Windows message loop.
func Install(hwnd uintptr, receive func(keymap.WinKey) bool) (func(), error) {
	if receive == nil {
		return nil, errors.New("missing key handler")
	}
	return attach(&binding{handle: hwnd, receive: receive}, &installed, 3, messageCallback, uintptr(windows.GetCurrentThreadId()))
}
func onMessage(code, remove uintptr, m *keyMessage) uintptr {
	b := installed.Load()
	if b != nil && code == 0 && remove == 1 && m != nil && m.keyboard() {
		child, _, _ := parentOf.Call(b.handle, m.target)
		if m.target == b.handle || child != 0 {
			e := m.event()
			currentState.Call(uintptr(unsafe.Pointer(&e.State[0])))
			if e.VK < 256 {
				e.State[e.VK] &= 127
				if !e.Up {
					e.State[e.VK] |= 128
				}
			}
			if b.receive(e) {
				m.kind = 0
			}
		}
	}
	ret, _, _ := nextHook.Call(0, code, remove, uintptr(unsafe.Pointer(m)))
	return ret
}
func (m keyMessage) keyboard() bool { return m.kind&^5 == 256 }
func (m keyMessage) event() keymap.WinKey {
	return keymap.WinKey{VK: uint16(m.vk), Up: m.kind&1 == 1, Extended: m.flags&(1<<24) != 0, Scan: uint16(m.flags>>16) & 255, Time: m.timestamp}
}

// The optional foreground hook only handles the two Windows keys.
// It does not intercept other applications' events or modify lock LEDs.
func GrabCommand(hwnd uintptr) (func(), error) {
	pressed := func(key uintptr) bool { v, _, _ := queryKey.Call(key); return v&0x8000 != 0 }
	return attach(&binding{handle: hwnd, leftHeld: pressed(91), rightHeld: pressed(92)}, &command, 13, commandCallback, 0)
}

type systemKey struct {
	vk, scan, flags, timestamp uint32
	extra                      uintptr
}

func onCommand(code, message uintptr, key *systemKey) uintptr {
	b := command.Load()
	if code == 0 && b != nil && key != nil && (key.vk == 91 || key.vk == 92) {
		skip := &b.leftHeld
		if key.vk == 92 {
			skip = &b.rightHeld
		}
		window, _, _ := activeWindow.Call()
		if *skip {
			if key.flags&128 != 0 {
				*skip = false
			}
		} else if window == b.handle {
			lparam := uintptr(1 | (key.scan&255)<<16 | 1<<24)
			if key.flags&128 != 0 {
				lparam |= 3 << 30
			}
			sent, _, _ := post.Call(window, message, uintptr(key.vk), lparam)
			if sent != 0 {
				return 1
			}
		}
	}
	ret, _, _ := nextHook.Call(0, code, message, uintptr(unsafe.Pointer(key)))
	return ret
}

type Layout struct {
	cached uintptr
	altGr  bool
}

func activeLayout() uintptr           { value, _, _ := getLayout.Call(0); return value }
func (l *Layout) PrimaryLang() uint16 { return uint16(activeLayout() & 1023) }
func (l *Layout) VKToScan(v uint16) uint16 {
	n, _, _ := mapVK.Call(uintptr(v), 0, activeLayout())
	return uint16(n)
}
func (l *Layout) ScanToVK(n uint16) uint16 {
	v, _, _ := mapVK.Call(uintptr(n), 3, activeLayout())
	return uint16(v)
}
func (l *Layout) ToUnicode(v uint16, state *[256]byte) (rune, int) {
	var buf [8]uint16
	count, _, _ := translate.Call(uintptr(v), 0, uintptr(unsafe.Pointer(state)), uintptr(unsafe.Pointer(&buf[0])), 8, 4, activeLayout())
	return rune(buf[0]), int(int32(count))
}
func (l *Layout) HasAltGr() bool {
	id := activeLayout()
	if id != l.cached {
		l.cached, l.altGr = id, false
		var state [256]byte
		for _, v := range []int{17, 18, 162, 165} {
			state[v] = 128
		}
		for v := uint16(32); v <= 222; v++ {
			if r, n := l.ToUnicode(v, &state); n != 0 && r >= 32 && v != 32 {
				l.altGr = true
				break
			}
		}
	}
	return l.altGr
}
