package apple

import (
	"bytes"
	"encoding/xml"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/LeroChen/Tesser/internal/bplist"
)

const maxFileList = 4 << 20

func fileListType(kind string) bool {
	switch kind {
	case "NSFilenamesPboardType", "NSFilenamesPboardType-1", "com.apple.pasteboard.filenames":
		return true
	}
	return false
}
func fileMarker(kind string) bool {
	switch kind {
	case "public.file-url", "com.apple.pasteboard.promised-file-url", "com.apple.pasteboard.promised-file-content-type", "NSFilesPromisePboardType", "NSPromiseContentsPboardType":
		return true
	}
	return fileListType(kind)
}

// Never infer a source from ordinary text or from a file name alone.
// The pasteboard type must identify a local file or an explicit path list.
func cleanSource(p string) (string, bool) {
	p = strings.TrimSuffix(p, "/")
	return p, len(p) <= 4095 && path.IsAbs(p) && p != "/" && path.Clean(p) == p && utf8.ValidString(p) && !strings.ContainsRune(p, 0) && !strings.HasPrefix(p, "/.file/")
}
func fileList(data []byte) []string {
	values := plistStrings(data)
	if len(values) == 0 || len(values) > 4096 {
		return nil
	}
	for i, raw := range values {
		p, ok := cleanSource(raw)
		if !ok {
			p, ok = localURL(raw)
		}
		if !ok {
			return nil
		}
		values[i] = p
	}
	return values
}
func plistStrings(data []byte) []string {
	if len(data) == 0 || len(data) > maxFileList {
		return nil
	}
	if !bytes.HasPrefix(data, []byte("bplist00")) {
		var p struct {
			XMLName xml.Name `xml:"plist"`
			Paths   []string `xml:"array>string"`
		}
		if xml.Unmarshal(data, &p) != nil {
			return nil
		}
		return p.Paths
	}
	table, root, err := bplist.Open(data)
	if err != nil {
		return nil
	}
	kind, refs, err := table.Lookup(root)
	width := table.RefSize()
	if err != nil || kind != 10 || len(refs)/width > 4096 {
		return nil
	}
	paths := make([]string, 0, len(refs)/width)
	budget := maxFileList
	for len(refs) > 0 {
		tag, body, e := table.Lookup(bplist.Uint(refs[:width]))
		refs = refs[width:]
		budget -= len(body)
		if e != nil || budget < 0 || len(body) > 16384 {
			return nil
		}
		switch tag {
		case 5, 7:
			paths = append(paths, string(body))
		case 6:
			paths = append(paths, decodeString("public.utf16-external-plain-text", body))
		default:
			return nil
		}
	}
	return paths
}
func fileReference(kind string, data []byte) (string, bool) {
	if bytes.HasPrefix(data, []byte("bplist00")) || bytes.HasPrefix(data, []byte("<?xml")) {
		values := plistStrings(data)
		if len(values) == 0 {
			return "", false
		}
		return localURL(values[0])
	}
	value := strings.TrimSuffix(string(data), "\x00")
	if kind == "public.file-url" && strings.HasPrefix(value, "/") {
		return cleanSource(value)
	}
	return localURL(value)
}
