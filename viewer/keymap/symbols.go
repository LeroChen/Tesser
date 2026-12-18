// Package keymap translates Windows hardware events into Mac-compatible
// X11 key symbols. Physical key identity is kept separate from text.
package keymap

import (
	"unicode"
	"unicode/utf8"
)

const (
	XK_t                = 't'
	VK_CANCEL           = 3
	VK_RETURN           = 13
	VK_SHIFT            = 16
	VK_CONTROL          = 17
	VK_MENU             = 18
	VK_PAUSE            = 19
	VK_CAPITAL          = 20
	VK_HANGUL           = 21
	VK_KANJI            = 25
	VK_SPACE            = 32
	VK_PRIOR            = 33
	VK_NEXT             = 34
	VK_UP               = 38
	VK_SNAPSHOT         = 44
	VK_INSERT           = 45
	VK_DELETE           = 46
	VK_LWIN             = 91
	VK_RWIN             = 92
	VK_APPS             = 93
	VK_NUMPAD0          = 96
	VK_MULTIPLY         = 106
	VK_DECIMAL          = 110
	VK_DIVIDE           = 111
	VK_F1               = 112
	VK_NUMLOCK          = 144
	VK_LSHIFT           = 160
	VK_RSHIFT           = 161
	VK_LCONTROL         = 162
	VK_RCONTROL         = 163
	VK_LMENU            = 164
	VK_RMENU            = 165
	VK_VOLUME_MUTE      = 173
	VK_OEM_5            = 220
	VK_PACKET           = 231
	VK_OEM_AUTO         = 243
	LANG_JAPANESE       = 17
	scanFake            = 170
	NoSymbol            = 0
	XK_Shift_L          = 0xffe1
	XK_Shift_R          = 0xffe2
	XK_Control_L        = 0xffe3
	XK_Control_R        = 0xffe4
	XK_Caps_Lock        = 0xffe5
	XK_Meta_L           = 0xffe7
	XK_Meta_R           = 0xffe8
	XK_Alt_L            = 0xffe9
	XK_Alt_R            = 0xffea
	XK_Super_L          = 0xffeb
	XK_Super_R          = 0xffec
	XK_Hyper_L          = 0xffed
	XK_g                = 'g'
	XK_G                = 'G'
	XK_m                = 'm'
	XK_M                = 'M'
	XK_F1               = 0xffbe
	XK_KP_Enter         = 0xff8d
	XK_Return           = 0xff0d
	XK_Tab              = 0xff09
	XK_ISO_Left_Tab     = 0xfe20
	XK_Delete           = 0xffff
	XK_ISO_Level3_Shift = 0xfe03
	XK_KP_0             = 0xffb0
	XK_KP_Decimal       = 0xffae
	XK_KP_Divide        = 0xffaf
	XK_KP_Insert        = 0xff9e
	XK_KP_Multiply      = 0xffaa
	XK_KP_Up            = 0xff97
	XK_Up               = 0xff52
	XK_Menu             = 0xff67
	XK_Num_Lock         = 0xff7f
	XK_Break            = 0xff6b
	XK_Pause            = 0xff13
	XK_Sys_Req          = 0xff15
	XK_Print            = 0xff61
	XK_Kanji            = 0xff21
	XK_Zenkaku_Hankaku  = 0xff2a
	XF86XK_AudioMute    = 0x1008ff12
)

var accents = map[rune]uint32{0x300: 0xfe50, 0x301: 0xfe51, 0x302: 0xfe52, 0x303: 0xfe53, 0x304: 0xfe54, 0x306: 0xfe55, 0x307: 0xfe56, 0x308: 0xfe57, 0x30a: 0xfe58, 0x30b: 0xfe59, 0x30c: 0xfe5a, 0x327: 0xfe5b, 0x328: 0xfe5c}

func UCSToKeysym(cp uint32) uint32 {
	r := rune(cp)
	switch {
	case !utf8.ValidRune(r) || unicode.Is(unicode.Co, r):
		return NoSymbol
	case cp >= 32 && cp < 127 || cp >= 160 && cp <= 255 || cp == 0x20ac:
		return cp
	case cp >= 0x410 && cp <= 0x44f:
		// X11 Cyrillic keysyms are in KOI8-R order.
		const order = "юабцдефгхийклмнопярстужвьызшэщчъ"
		for i, c := range []rune(order) {
			if c == unicode.ToLower(r) {
				if unicode.IsUpper(r) {
					return 0x6e0 + uint32(i)
				}
				return 0x6c0 + uint32(i)
			}
		}
	}
	if v := accents[r]; v != 0 {
		return v
	}
	return 1<<24 | cp
}

var functionKeys = map[uint16]uint32{
	3: XK_Break, 8: 0xff08, 9: XK_Tab, 12: 0xff9d, 13: XK_Return, 19: XK_Pause, 20: XK_Caps_Lock, 27: 0xff1b, 32: 32, 44: XK_Print, 91: XK_Super_L, 92: XK_Super_R, 93: XK_Menu, 144: XK_Num_Lock, 145: 0xff14,
	173: XF86XK_AudioMute, 174: 0x1008ff11, 175: 0x1008ff13, 176: 0x1008ff17, 177: 0x1008ff16, 178: 0x1008ff15, 179: 0x1008ff14,
}

func special(v uint16, scan int, l Layout) uint32 {
	ext := scan >= 128
	switch v {
	case VK_RETURN:
		if ext {
			return XK_KP_Enter
		}
	case VK_SNAPSHOT:
		if scan == 0x54 {
			return XK_Sys_Req
		}
	case VK_SHIFT:
		if scan == 54 {
			return XK_Shift_R
		}
		return XK_Shift_L
	case VK_MENU:
		if ext {
			if l.HasAltGr() {
				return XK_ISO_Level3_Shift
			}
			return XK_Alt_R
		}
		return XK_Alt_L
	case VK_CONTROL:
		if ext {
			return XK_Control_R
		}
		return XK_Control_L
	case VK_KANJI:
		if l.PrimaryLang() == 17 {
			return XK_Kanji
		}
	case VK_OEM_AUTO:
		if l.PrimaryLang() == 17 {
			return XK_Zenkaku_Hankaku
		}
	case VK_HANGUL:
		if l.PrimaryLang() == 18 {
			return 0xff31
		}
	}
	switch {
	case v >= 96 && v <= 105:
		return 0xffb0 + uint32(v-96)
	case v >= 106 && v <= 111:
		return 0xffaa + uint32(v-106)
	case v >= 112 && v <= 135:
		return XK_F1 + uint32(v-112)
	case v >= 33 && v <= 40 || v == 45 || v == 46:
		if ext {
			return [14]uint32{0xff55, 0xff56, 0xff57, 0xff50, 0xff51, 0xff52, 0xff53, 0xff54, 12: 0xff63, 13: 0xffff}[v-33]
		}
		return [14]uint32{0xff9a, 0xff9b, 0xff9c, 0xff95, 0xff96, 0xff97, 0xff98, 0xff99, 12: 0xff9e, 13: 0xff9f}[v-33]
	}
	return functionKeys[v]
}
