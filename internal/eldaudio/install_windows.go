// SPDX-License-Identifier: GPL-2.0-or-later
package eldaudio

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/klauspost/compress/zstd"
)

const (
	packageURL    = "https://repo.msys2.org/mingw/ucrt64/mingw-w64-ucrt-x86_64-fdk-aac-2.0.3-1-any.pkg.tar.zst"
	packageDigest = "e08846148086d898d4affa0303a3fcccd0dc97017487017e4cb18dab95a10150"
	maxPayload    = 8 << 20
)

// InstallRuntime is only called by setup. Ignore archive paths except the
// pinned regular file and verify both layers before touching the installation.
func InstallRuntime() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	if validRuntime(dir) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, packageURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Request.URL.Scheme != "https" {
		return errors.New("audio package unavailable")
	}
	return installPackage(dir, resp.Body)
}

func validRuntime(dir string) bool {
	f, err := os.Open(filepath.Join(dir, library))
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = verified(f, digest)
	return err == nil
}

func verified(r io.Reader, want string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxPayload+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPayload || fmt.Sprintf("%x", sha256.Sum256(data)) != want {
		return nil, errors.New("invalid audio runtime digest")
	}
	return data, nil
}

func installPackage(dir string, src io.Reader) error {
	pkg, err := verified(src, packageDigest)
	if err != nil {
		return err
	}
	z, err := zstd.NewReader(bytes.NewReader(pkg), zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
	if err != nil {
		return err
	}
	defer z.Close()
	tr := tar.NewReader(z)
	for {
		h, err := tr.Next()
		if err != nil {
			return err
		}
		if h.Name != "ucrt64/bin/"+library || h.Typeflag != tar.TypeReg {
			continue
		}
		dll, err := verified(tr, digest)
		if err != nil {
			return err
		}
		tmp, err := os.CreateTemp(dir, ".audio-*.tmp")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.Write(dll)
		closeErr := tmp.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		return os.Rename(tmp.Name(), filepath.Join(dir, library))
	}
}
