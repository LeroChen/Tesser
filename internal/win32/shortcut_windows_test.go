package win32

import (
	"bytes"
	"encoding/binary"
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"
)

func TestShellLink(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name, args := "测试 Mac.lnk", "--connect 00112233445566778899aabbccddeeff"
	if err := shellLink(dir, name, exe, args, "", exe); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, utf16.Encode([]rune(args)))
	if len(raw) < 76 || raw[0] != 76 || !bytes.Contains(raw, b.Bytes()) {
		t.Fatal("not a Unicode Shell Link with the expected arguments")
	}
	if err := shellLink(dir, name, exe, "changed", "", exe); !errors.Is(err, os.ErrExist) {
		t.Fatal("replaced an existing link", err)
	}
	if err := shellLink(dir, "../escape.lnk", exe, args, "", exe); err == nil {
		t.Fatal("path escaped desktop")
	}
}

func TestStartMenuLink(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	programs, appID, err := StartMenu.destination(id)
	if err != nil || programs != windows.FOLDERID_Programs || appID != "Tesser.Remote.Mac."+id {
		t.Fatal(programs, appID, err)
	}
	_, other, _ := StartMenu.destination("1123456789abcdef0123456789abcdef")
	if other == appID {
		t.Fatal("shared application ID")
	}
	desktop, tag, err := Desktop.destination(id)
	if err != nil || desktop != windows.FOLDERID_Desktop || tag != "" {
		t.Fatal("invalid desktop destination")
	}
	if _, _, err := StartMenu.destination("not a device"); err == nil {
		t.Fatal("accepted invalid device")
	}
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "工作室.lnk"
	icon := filepath.Join(dir, "设备.ico")
	if err := shellLink(dir, name, exe, "--connect "+id, appID, icon); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{appID, "--connect " + id, icon} {
		var b bytes.Buffer
		binary.Write(&b, binary.LittleEndian, utf16.Encode([]rune(value)))
		if !bytes.Contains(raw, b.Bytes()) {
			t.Fatal("missing property", value)
		}
	}
}
