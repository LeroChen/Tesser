// SPDX-License-Identifier: GPL-2.0-or-later
package eldaudio

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallerRejectsCorruptAudio(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, library)
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := installPackage(dir, bytes.NewReader([]byte("invalid package"))); err == nil {
		t.Fatal("accepted corrupt package")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "old" || validRuntime(dir) {
		t.Fatal("unexpected runtime after failed verification")
	}
}

func TestInstallAudioArchive(t *testing.T) {
	path := os.Getenv("TESSER_TEST_AUDIO_ARCHIVE")
	if path == "" {
		t.Skip("set TESSER_TEST_AUDIO_ARCHIVE to the pinned MSYS2 package")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dir := t.TempDir()
	if err = installPackage(dir, f); err != nil {
		t.Fatal(err)
	}
	if !validRuntime(dir) {
		t.Fatal("installed runtime failed verification")
	}
}
