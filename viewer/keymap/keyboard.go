package keymap

import (
	"maps"
	"slices"
	"unicode/utf16"
)

type Event struct {
	Down         bool
	Code, KeySym uint32
}
type WinKey struct {
	Up       bool
	VK, Scan uint16
	Extended bool
	Time     uint32
	State    [256]byte
}
type Layout interface {
	ToUnicode(uint16, *[256]byte) (rune, int)
	VKToScan(uint16) uint16
	ScanToVK(uint16) uint16
	HasAltGr() bool
	PrimaryLang() uint16
}
type Tracker struct{ pressed map[int]Event }

func (t *Tracker) Down(id int, code, sym uint32) Event {
	if sym == XK_ISO_Left_Tab {
		sym = XK_Tab
	}
	if sym == XK_Hyper_L || sym == XK_Hyper_L+1 {
		sym -= 2
	}
	if t.pressed == nil {
		t.pressed = make(map[int]Event, 8)
	}
	key := Event{true, code, sym}
	t.pressed[id] = key
	return key
}
func (t *Tracker) Up(id int) (Event, bool) {
	key, ok := t.pressed[id]
	delete(t.pressed, id)
	key.Down = false
	return key, ok
}
func (t *Tracker) ReleaseAll() (result []Event) {
	for _, id := range slices.Sorted(maps.Keys(t.pressed)) {
		k, _ := t.Up(id)
		result = append(result, k)
	}
	return
}

type Keyboard struct {
	base    Layout
	keys    Tracker
	delayed bool
	since   uint32
	ticket  uint64
	high    rune
}

func NewKeyboard(layout Layout) *Keyboard      { return &Keyboard{base: layout} }
func (k *Keyboard) AltGrPending() bool         { return k.delayed }
func (k *Keyboard) AltGrTimer() (uint64, bool) { return k.ticket, k.delayed }
func (k *Keyboard) ExpireAltGr(id uint64) []Event {
	if id != k.ticket {
		return nil
	}
	return k.FlushAltGr()
}
func (k *Keyboard) FlushAltGr() []Event {
	if !k.delayed {
		return nil
	}
	k.delayed = false
	return []Event{k.keys.Down(29, 29, XK_Control_L)}
}
func (k *Keyboard) Reset() []Event { k.delayed = false; k.high = 0; return k.keys.ReleaseAll() }
func (k *Keyboard) physical(e WinKey) int {
	switch e.VK {
	case VK_PAUSE, VK_CANCEL:
		return 198
	case VK_NUMLOCK:
		return 69
	case VK_MENU:
		if e.Scan == 0 {
			return 184
		}
	}
	n := e.Scan
	if n == 0 {
		n = k.base.VKToScan(e.VK)
	}
	if n >= 128 || n == 0 {
		return 0
	}
	if e.Extended {
		n += 128
	}
	return int(n)
}
func (k *Keyboard) read(v uint16, state [256]byte) uint32 {
	r, n := k.base.ToUnicode(v, &state)
	if n < 0 {
		return map[rune]uint32{'^': 0xfe52, '~': 0xfe53, 39: 0xfe51, 96: 0xfe50, '¨': 0xfe57, '´': 0xfe51}[r]
	}
	if n != 1 {
		return NoSymbol
	}
	return UCSToKeysym(uint32(r))
}
func (k *Keyboard) symbol(e WinKey, id int) uint32 {
	if s := special(e.VK, id, k.base); s != 0 {
		return s
	}
	st := e.State
	if k.base.HasAltGr() && st[VK_RMENU] >= 128 && st[VK_LCONTROL] >= 128 {
		if s := k.read(e.VK, st); s != 0 {
			return s
		}
	}
	for _, i := range []int{17, 18, 162, 163, 164, 165} {
		st[i] = 0
	}
	return k.read(e.VK, st)
}
func (k *Keyboard) Handle(e WinKey) (out []Event) {
	id := k.physical(e)
	if k.delayed {
		if !e.Up && id == 184 && e.Time-k.since < 50 {
			k.delayed = false
		} else {
			out = k.FlushAltGr()
		}
	}
	if e.VK == VK_PACKET {
		if e.Up {
			return
		}
		r, n := k.base.ToUnicode(e.VK, &e.State)
		if n != 1 {
			return
		}
		if r >= 0xd800 && r <= 0xdbff {
			k.high = r
			return
		}
		if k.high != 0 && r >= 0xdc00 && r <= 0xdfff {
			r = utf16.DecodeRune(k.high, r)
		}
		k.high = 0
		if s := UCSToKeysym(uint32(r)); s != 0 {
			out = append(out, Event{true, 0, s}, Event{false, 0, s})
		}
		return
	}
	if id == 0 {
		return
	}
	if e.Up {
		if up, exists := k.keys.Up(id); exists {
			out = append(out, up)
		}
		if e.VK == VK_SHIFT && e.State[VK_SHIFT] < 128 {
			for _, n := range []int{42, 54} {
				if up, ok := k.keys.Up(n); ok {
					out = append(out, up)
				}
			}
		}
		return
	}
	if prev, ok := k.keys.pressed[id]; ok {
		s := prev.KeySym
		if (s >= 0xffe1 && s <= 0xffee) || s == XK_Num_Lock || s == 0xff14 || s == XK_ISO_Level3_Shift {
			return
		}
	}
	if id == 29 && k.base.HasAltGr() {
		if _, alt := k.keys.pressed[184]; alt {
			return
		}
		k.since = e.Time
		k.ticket++
		k.delayed = true
		return
	}
	code := uint32(id)
	if e.VK == VK_SNAPSHOT {
		code = 84
	}
	out = append(out, k.keys.Down(id, code, k.symbol(e, id)))
	if e.VK == VK_OEM_AUTO {
		up, _ := k.keys.Up(id)
		out = append(out, up)
	}
	return
}
func (k *Keyboard) KeySyms(code uint32) (all []uint32) {
	n := uint16(code)
	if n >= 128 {
		n = n&127 | 0xe000
	}
	v := k.base.ScanToVK(n)
	if v == 0 {
		return nil
	}
	if s := special(v, int(code), k.base); s != 0 {
		return []uint32{s}
	}
	for _, mask := range []int{0, 17, 16} {
		var state [256]byte
		if mask > 0 {
			state[mask] = 128
			state[160+2*(mask-16)] = 128
		}
		if s := k.read(v, state); s != 0 && !slices.Contains(all, s) {
			all = append(all, s)
		}
	}
	if v >= 'A' && v <= 'Z' && !slices.Contains(all, uint32(v)) {
		all = append(all, uint32(v))
	}
	return
}
