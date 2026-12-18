package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDeviceShortcutLabels(t *testing.T) {
	for input, want := range map[string]string{"Studio-mini": "Studio-mini.lnk", "书房 Mac": "书房 Mac.lnk", "MacBook Air.LNK": "MacBook Air.lnk", "CON": "Mac - CON.lnk", "Tesser": "Mac - Tesser.lnk", " ... ": "Mac.lnk"} {
		if got := shortcutName(input); got != want {
			t.Errorf("%q: %q want %q", input, got, want)
		}
	}
	cfg := sample()
	cfg.Servers = append(cfg.Servers, "third.local")
	for i, h := range cfg.Servers {
		c := cfg.Computers[h]
		c.Alias = "工作室"
		if i == 2 {
			c.Alias = "工作室 (1)"
		}
		cfg.Computers[h] = c
	}
	d := newDesk("", cfg)
	a, b := cfg.Servers[0], cfg.Servers[1]
	first, second := d.linkName(a), d.linkName(b)
	got := []string{first, second}
	slices.Sort(got)
	if !slices.Equal(got, []string{"工作室 (2).lnk", "工作室 (3).lnk"}) {
		t.Fatal(got)
	}
	slices.Reverse(d.cfg.Servers)
	if first != d.linkName(a) || second != d.linkName(b) {
		t.Fatal("recent-use order changed shortcut names")
	}
}

func TestDeviceIconFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Icons")
	for _, tc := range []struct{ hostname, alias, kind string }{
		{"Studio-mini", "书房", "mini"}, {"MacBook Pro", "旅行", "book"}, {"iMac", "studio", "desktop"}, {"", "访客", "desktop"}, {"", "Mac mini", "mini"},
	} {
		kind := deviceKind(tc.hostname, tc.alias)
		if kind != tc.kind {
			t.Fatal(tc, kind)
		}
		path, err := installIcon(dir, kind)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sizes := []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}
		if len(data) < 6+16*len(sizes) || !bytes.Equal(data[:6], []byte{0, 0, 1, 0, 10, 0}) {
			t.Fatal("invalid icon header")
		}
		for i, n := range sizes {
			p := data[6+i*16:]
			count, off := int(binary.LittleEndian.Uint32(p[8:])), int(binary.LittleEndian.Uint32(p[12:]))
			if p[0] != byte(n) || p[1] != byte(n) || p[6] != 32 || off+count > len(data) {
				t.Fatal("invalid icon entry", n)
			}
			im, err := png.Decode(bytes.NewReader(data[off : off+count]))
			if err != nil || im.Bounds().Dx() != n || im.Bounds().Dy() != n {
				t.Fatal(n, err)
			}
			_, _, _, corner := im.At(0, 0).RGBA()
			_, _, _, center := im.At(n/2, n/2).RGBA()
			if corner != 0 || center != 65535 {
				t.Fatal("bad transparency", kind, n)
			}
		}
		if err = os.WriteFile(path, []byte("invalid"), 0600); err != nil {
			t.Fatal(err)
		}
		if p, e := installIcon(dir, kind); p != path || e != nil {
			t.Fatal("icon repair", p, e)
		}
		if fresh, e := os.ReadFile(path); e != nil || !bytes.Equal(fresh, data) {
			t.Fatal("invalid replacement")
		}
	}
}
