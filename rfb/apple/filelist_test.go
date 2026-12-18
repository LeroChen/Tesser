package apple

import (
	"bytes"
	"slices"
	"testing"
)

func TestFinderFileList(t *testing.T) {
	// Array at object zero, one ASCII path and a UTF-16BE path.
	binary := append([]byte("bplist00"), 0xa2, 1, 2, 0x52, '/', 'a', 0x62, 0, '/', 0x56, 0xfe, 8, 11, 14)
	var trailer [32]byte
	trailer[6], trailer[7], trailer[15], trailer[31] = 1, 1, 3, 19
	binary = append(binary, trailer[:]...)
	for _, tc := range []struct {
		format string
		data   []byte
		want   []string
	}{
		{"NSFilenamesPboardType", binary, []string{"/a", "/图"}},
		{"NSFilenamesPboardType", []byte("<plist><array><string>/目录/图 片</string><string>/a</string></array></plist>"), []string{"/目录/图 片", "/a"}},
		{"NSFilenamesPboardType", []byte("<plist><array><string>/a</string><string>../b</string></array></plist>"), nil},
		{"com.apple.pasteboard.promised-file-url", []byte("file:///a%20b"), []string{"/a b"}},
		{"public.file-url", []byte("file://server/share"), nil},
		{"public.file-url", []byte("file:///.file/id=22"), nil},
		{"public.file-url", []byte("/Users/test/文稿"), []string{"/Users/test/文稿"}},
	} {
		msg, e := encodeItem(flavor{textFlavor, []byte("display name")}, flavor{tc.format, tc.data})
		if e != nil {
			t.Fatal(e)
		}
		sel, e := ReadSelection(bytes.NewReader(msg[16:]), int(be.Uint32(msg[8:])), 4096, 0)
		if e != nil || !sel.FileHint || !slices.Equal(sel.Paths, tc.want) || len(sel.Paths) > 0 && sel.Text != "" {
			t.Fatal(tc.format, sel, e)
		}
	}
}
func TestNoPathFromPlainText(t *testing.T) {
	for _, text := range []string{"file:///Users/alex/a", "/Users/alex/a"} {
		msg, e := EncodePackedText(text)
		if e != nil {
			t.Fatal(e)
		}
		sel, e := ReadSelection(bytes.NewReader(msg[16:]), int(be.Uint32(msg[8:])), 4096, 0)
		if e != nil || sel.FileHint || sel.Text != text || len(sel.Paths) > 0 {
			t.Fatal(sel, e)
		}
	}
}

func TestFinderIconWithoutURL(t *testing.T) {
	// Match the flavor order returned by macOS Screen Sharing, with
	// synthetic data instead of a recording of a user's clipboard.
	for _, icon := range []bool{false, true} {
		flavors := []flavor{{"public.utf16-external-plain-text", []byte{0xfe, 0xff, 0, 'A'}}, {"public.utf8-plain-text", []byte("A")}}
		if icon {
			flavors = append(flavors, flavor{"com.apple.icns", make([]byte, 849862)})
		}
		flavors = append(flavors, flavor{"public.utf16-plain-text", []byte{0, 'A'}}, flavor{"com.apple.traditional-mac-plain-text", []byte("A")})
		packet, err := encodeItem(flavors...)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ReadSelection(bytes.NewReader(packet[16:]), int(be.Uint32(packet[8:])), 1<<20, 0)
		if err != nil || got.Text != "A" || got.FinderIcon != icon || len(got.Paths) != 0 {
			t.Fatal(got, err)
		}
	}
}
