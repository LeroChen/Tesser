package main

import (
	"github.com/LeroChen/Tesser/rfb/apple"
	"testing"
	"time"
)

func TestFinderLateIcon(t *testing.T) {
	now := time.Now()
	var l clipboardLink
	l.arm(now, 20, true)
	if !l.pull(now.Add(240*time.Millisecond), 20, true) {
		t.Fatal("first poll")
	}
	version := l.textVersion
	name := apple.Selection{Text: "Tesser-test.txt"}
	if l.finderItem(name) {
		t.Fatal("plain name triggered Finder shortcut")
	}
	l.recheck = true
	if !l.changed(now.Add(550*time.Millisecond), 20, true) || !l.announced || l.recheck || version == l.textVersion {
		t.Fatal("the name timer must be superseded by a fresh request")
	}
	name.FinderIcon = true
	if !l.finderItem(name) {
		t.Fatal("file icon ignored")
	}
	l.expected = name.Text
	if l.matches(0, finderPaths("/tmp/Tesser-test.txt")) {
		t.Fatal("untagged lookup")
	}
	if l.matches(12, finderPaths("Tesser-test.txt")) || l.matches(12, finderPaths("/tmp/something-else.txt")) || !l.matches(12, finderPaths("/tmp/Tesser-test.txt")) {
		t.Fatal("unsafe path recovery")
	}
	if l.changed(now.Add(time.Second), 21, true) || l.changed(now.Add(8*time.Second), 20, true) {
		t.Fatal("expired copy was revived")
	}
}

func TestFinderMenuGuard(t *testing.T) {
	now := time.Now()
	var l clipboardLink
	icon := apple.Selection{Text: "目录", FinderIcon: true}
	l.arm(now, 42, false)
	if l.finderItem(icon) {
		t.Fatal("unrelated click")
	}
	l.contextMenu(now)
	l.arm(now, 42, false)
	if !l.changed(now, 42, true) || !l.finderItem(icon) {
		t.Fatal("menu copy")
	}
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
func TestManualFinderPathRequiresChange(t *testing.T) {
	var f finderIntent
	paths := finderPaths("/tmp/test.txt")
	if f.matches(1, paths) {
		t.Fatal("stale path")
	}
	f.announced = true
	if !f.matches(1, paths) {
		t.Fatal("fresh pathname")
	}
}
