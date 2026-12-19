package main

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"github.com/LeroChen/Tesser/rfb/apple"
)

func TestFinderSingleFileDisplayName(t *testing.T) {
	for _, tc := range []struct {
		name, source             string
		fresh, interrupted, want bool
	}{
		{"周报", "/Users/demo/周报.pdf", true, false, true},
		{"周报", "/Users/demo/周报.pdf", false, false, false},
		{"周报", "/Users/demo/周报.pdf", true, true, false},
		{"周报.pdf", "/Users/demo/周报.pdf.exe", true, false, false},
		{"周报", "/Users/demo/周报 2.pdf", true, false, false},
		{"Résumé.txt", "/Users/demo/Re\u0301sume\u0301.txt", true, false, true},
		{"文稿.txt", "/Users/demo/文稿.txt", false, false, true},
		{"文稿.txt", "/Users/demo/文稿.pdf", true, false, false},
	} {
		f := finderIntent{expected: tc.name, announced: tc.fresh, interrupted: tc.interrupted}
		if got := f.matches(7, finderPaths(tc.source)); got != tc.want {
			t.Errorf("%q vs %q: got %v, want %v", tc.name, tc.source, got, tc.want)
		}
	}
}

func TestFinderShortcutDelayedPath(t *testing.T) {
	now := time.Now()
	var l clipboardLink
	const seq = 42
	l.arm(now, seq, true)
	icon := apple.Selection{Text: "周报", FinderIcon: true}
	l.announced = true
	if !l.finderItem(icon) {
		t.Fatal("missing Finder metadata")
	}
	l.expected = icon.Text
	l.pathnames, l.announced = true, false
	l.claimPathnames(now, seq, 1, 2, icon)
	if l.retryFinderShortcut() {
		t.Fatal("stale name triggered another key press")
	}
	l.claimPathnames(now, seq, 2, 2, icon)
	if !l.retryFinderShortcut() {
		t.Fatal("same icon should allow one retry")
	}
	l.announced = true
	if l.retryFinderShortcut() {
		t.Fatal("sent a second chord over a fresh clipboard")
	}
	const path = "/Users/demo/周报.pdf"
	packet, err := apple.EncodePackedText(path)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := apple.ReadSelection(bytes.NewReader(packet[16:]), int(binary.BigEndian.Uint32(packet[8:])), clipboardTextLimit, 0)
	if err != nil {
		t.Fatal(err)
	}
	late := now.Add(2800 * time.Millisecond)
	if l.claimPathnames(late, seq+1, 2, 2, reply) != nil || l.claimPathnames(late, seq, 0, 2, reply) != nil {
		t.Fatal("unrelated clipboard accepted")
	}
	if got := l.claimPathnames(late, seq, 2, 2, reply); !slices.Equal(got, []string{path}) {
		t.Fatal("late path not recovered", got)
	}
	if l.claimPathnames(late, seq, 2, 2, reply) != nil {
		t.Fatal("selection claimed twice")
	}
}

func TestFinderTypedPathsDuringLookup(t *testing.T) {
	now := time.Now()
	var l clipboardLink
	l.arm(now, 31, true)
	l.expected, l.pathnames = "文稿.txt", true
	l.announced = true
	if got := l.claimPathnames(now, 31, 8, 8, apple.Selection{Paths: []string{"/tmp/其他.txt"}}); got != nil || l.reply != finderDifferentFile {
		t.Fatal("typed URL bypassed selection check")
	}
	want := []string{"/tmp/文稿.txt"}
	if got := l.claimPathnames(now, 31, 8, 8, apple.Selection{Paths: want}); !slices.Equal(got, want) {
		t.Fatal("valid typed URL rejected")
	}
}

func TestFinderRequiresExplicitGesture(t *testing.T) {
	now := time.Now()
	var l clipboardLink
	icon := apple.Selection{Text: "目录", FinderIcon: true}
	l.arm(now, 42, false)
	l.announced = true
	if l.finderItem(icon) {
		t.Fatal("automatic sync authorized lookup")
	}
	l.arm(now, 42, true)
	if l.finderItem(icon) {
		t.Fatal("missing fresh announcement")
	}
	l.announced = true
	if !l.finderItem(icon) {
		t.Fatal("expected Finder selection")
	}
	l.interrupted = true
	if l.finderItem(icon) {
		t.Fatal("interrupted request")
	}
	l.interrupted = false
	for _, s := range []apple.Selection{
		{Text: "目录"},
		{Text: "/Users/a/目录", FinderIcon: true},
		{Text: "../目录", FinderIcon: true},
		{Text: "目录", FinderIcon: true, HTML: "<h1>目录</h1>"},
		{Text: "目录", FinderIcon: true, PNG: []byte{1}},
	} {
		if l.finderItem(s) {
			t.Fatal("not a Finder item", s)
		}
	}
	l.pathnames = true
	if l.finderItem(icon) {
		t.Fatal("recursive lookup")
	}
	l.expected = "目录\n文稿.txt"
	if !l.matches(12, finderPaths("/Users/a/目录\r\n/Users/a/文稿.txt")) || l.matches(12, finderPaths("/Users/a/目录")) || l.matches(12, finderPaths("/Users/a/目录\n/Users/a/文稿.txt\n/Users/a/extra")) {
		t.Fatal("selection mismatch")
	}
}
func TestFinderPathRequiresConfirmedSelection(t *testing.T) {
	var f finderIntent
	paths := finderPaths("/tmp/test.txt")
	if f.matches(1, paths) {
		t.Fatal("stale path")
	}
	f.announced = true
	if f.matches(1, paths) {
		t.Fatal("unrequested pathname")
	}
}
