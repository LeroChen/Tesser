// SPDX-License-Identifier: GPL-2.0-or-later
package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:generate go run artgen.go
//go:generate go run shortcut_art.go
//go:embed devices/*.ico
var deviceArt embed.FS

func deviceKind(names ...string) string {
	for _, name := range names {
		lower := strings.ToLower(name)
		switch {
		case strings.Contains(lower, "book"):
			return "book"
		case strings.Contains(lower, "mini"):
			return "mini"
		case strings.Contains(lower, "imac"), strings.Contains(lower, "studio"), strings.Contains(lower, "mac pro"):
			return "desktop"
		}
	}
	return "desktop"
}

func deviceIconPath(kind string) (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return installIcon(filepath.Join(root, "Tesser", "Icons"), kind)
}

// Keep a stable, local file for Explorer even when Tesser isn't running.
// New art uses a new path, avoiding stale images in the shell icon cache.
func installIcon(dir, kind string) (string, error) {
	data, err := deviceArt.ReadFile("devices/" + kind + ".ico")
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	path := filepath.Join(dir, fmt.Sprintf("%s-%x.ico", kind, sum[:6]))
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return path, nil
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(dir, ".icon-")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	if err = os.Rename(file.Name(), path); err != nil {
		if old, readErr := os.ReadFile(path); readErr != nil || !bytes.Equal(old, data) {
			return "", err
		}
	}
	return path, nil
}
