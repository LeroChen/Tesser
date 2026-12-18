// Package text translates the string forms used by the control protocol.
package text

import (
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

func prefix(s string) string { value, _, _ := strings.Cut(s, "\x00"); return value }
func ConvertLF(s string) string {
	s = prefix(s)
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}
func ConvertCRLF(s string) string { return strings.ReplaceAll(ConvertLF(s), "\n", "\r\n") }

func UCS4ToUTF8(v uint32) string    { return string(rune(v)) }
func UCS4ToUTF16(v uint32) []uint16 { return utf16.AppendRune(nil, rune(v)) }

func UTF8ToUCS4(s string) (uint32, int) {
	r, n := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError && n == 1 {
		// The protocol consumes an incomplete multibyte sequence as one unit.
		switch {
		case s[0] >= 0xf0 && s[0] < 0xf8:
			n = min(len(s), 4)
		case s[0] >= 0xe0 && s[0] < 0xf0:
			n = min(len(s), 3)
		case s[0] >= 0xc0 && s[0] < 0xe0:
			n = min(len(s), 2)
		}
	}
	return uint32(r), n
}

func UTF16ToUCS4(s []uint16) (uint32, int) {
	if len(s) == 0 {
		return utf8.RuneError, 0
	}
	if !utf16.IsSurrogate(rune(s[0])) {
		return uint32(s[0]), 1
	}
	if len(s) == 1 {
		return utf8.RuneError, 1
	}
	return uint32(utf16.DecodeRune(rune(s[0]), rune(s[1]))), 2
}

func UTF16ToUTF8(v []uint16) string {
	if end := slices.Index(v, 0); end >= 0 {
		v = v[:end]
	}
	return string(utf16.Decode(v))
}
func UTF8ToUTF16(s string) []uint16 {
	return utf16.Encode([]rune(strings.ToValidUTF8(prefix(s), "\uFFFD")))
}
func Latin1ToUTF8(s string) string {
	var out strings.Builder
	s = prefix(s)
	out.Grow(len(s))
	for i := 0; i < len(s); i++ {
		out.WriteRune(rune(s[i]))
	}
	return out.String()
}
func narrow(s string, maxCode rune) string {
	s = strings.ToValidUTF8(prefix(s), "?")
	var out strings.Builder
	out.Grow(len(s))
	for _, r := range s {
		if r > maxCode {
			r = '?'
		}
		out.WriteByte(byte(r))
	}
	return out.String()
}
func UTF8ToLatin1(s string) string { return narrow(s, 255) }
func UTF8ToASCII(s string) string  { return narrow(s, 127) }
func IsValidUTF8(s string) bool    { return utf8.ValidString(s) }
func IsValidASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
func IsValidUTF16(s []uint16) bool {
	for i := 0; i < len(s); i++ {
		if !utf16.IsSurrogate(rune(s[i])) {
			continue
		}
		if i+1 == len(s) || utf16.DecodeRune(rune(s[i]), rune(s[i+1])) == utf8.RuneError {
			return false
		}
		i++
	}
	return true
}
