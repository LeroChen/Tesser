// SPDX-License-Identifier: GPL-2.0-or-later
package win32

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func readDrop(t *testing.T, h uintptr) []string {
	t.Helper()
	query := windows.NewLazySystemDLL("shell32.dll").NewProc("DragQueryFileW")
	count, _, _ := query.Call(h, 0xffffffff, 0, 0)
	if count > 4096 {
		t.Errorf("invalid file count %d", count)
		return nil
	}
	var result []string
	for i := uintptr(0); i < count; i++ {
		b := make([]uint16, 1024)
		n, _, _ := query.Call(h, i, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
		if n == 0 {
			t.Error("invalid DROPFILES")
			return nil
		}
		result = append(result, windows.UTF16ToString(b))
	}
	return result
}

func TestFileDataOnlyOnDemand(t *testing.T) {
	dir := t.TempDir()
	want := []string{filepath.Join(dir, "文稿 #1.txt"), filepath.Join(dir, "照片 💡")}
	calls := 0
	o, err := newFileObject(func() ([]string, error) { calls++; return want, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer o.release()
	var async *fileInterface
	if fileQuery(&o.data, &asyncIID, &async) != 0 || async != &o.async {
		t.Fatal("async interface missing")
	}
	fileRelease(async)
	for _, f := range o.formats {
		if fileCanGet(&o.data, &f) != 0 {
			t.Fatal("advertised format unavailable")
		}
		var m storageMedium
		if f.format == fileDrop {
			f.medium = 4
			if fileGet(&o.data, &f, &m) != badFormat {
				t.Fatal("accepted unsupported medium")
			}
			continue
		}
		if fileGet(&o.data, &f, &m) != 0 {
			t.Fatal("missing metadata")
		}
		if f.format == o.formats[1].format {
			var effect uint32
			p, _, _ := lockGlobal.Call(m.handle)
			copyGlobal.Call(uintptr(unsafe.Pointer(&effect)), p, 4)
			unlockGlobal.Call(m.handle)
			if effect != 1 {
				t.Fatal("expected copy only")
			}
		}
		freeGlobal.Call(m.handle)
	}
	if calls != 0 {
		t.Fatal("format negotiation requested files")
	}
	var m storageMedium
	if fileGet(&o.data, &o.formats[0], &m) != 0 {
		t.Fatal("missing files")
	}
	defer freeGlobal.Call(m.handle)
	if got := readDrop(t, m.handle); !slices.Equal(got, want) || calls != 1 {
		t.Fatal(got, calls)
	}
}

// Marshal the real COM object to a second STA without opening the user's
// clipboard. QueryGetData and format enumeration must stay metadata-only.
func TestDelayedFilesAcrossApartments(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := initOLE.Call(0)
	if int32(hr) < 0 {
		t.Fatalf("OleInitialize %#x", hr)
	}
	defer uninitOLE.Call()
	source, destination := t.TempDir(), t.TempDir()
	input := []string{filepath.Join(source, "test 📄.txt"), filepath.Join(source, "资料")}
	var calls atomic.Int32
	var delay time.Duration
	var block []byte
	if os.Getenv("TESSER_TEST_SLOW_PASTE") == "1" {
		delay = 32 * time.Second
		input = append(input, filepath.Join(source, "large.bin"))
		block = bytes.Repeat([]byte("Tesser01"), 128*1024)
	}
	obj, err := newFileObject(sync.OnceValues(func() ([]string, error) {
		calls.Add(1)
		if err := os.MkdirAll(filepath.Join(input[1], "空目录"), 0700); err != nil {
			return nil, err
		}
		for _, p := range []string{input[0], filepath.Join(input[1], "nested.txt")} {
			if err := os.WriteFile(p, []byte("on demand"), 0600); err != nil {
				return nil, err
			}
		}
		if delay > 0 {
			f, err := os.Create(input[2])
			if err != nil {
				return nil, err
			}
			for n := range 32 {
				time.Sleep(delay / 32)
				block[0] = byte(n)
				if _, err := f.Write(block); err != nil {
					f.Close()
					return nil, err
				}
			}
			if err := f.Close(); err != nil {
				return nil, err
			}
		}
		return input, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer obj.release()
	var stream uintptr
	hr, _, _ = clipboardOLE.NewProc("CoMarshalInterThreadInterfaceInStream").Call(uintptr(unsafe.Pointer(&dataIID)), uintptr(unsafe.Pointer(&obj.data)), uintptr(unsafe.Pointer(&stream)))
	if hr != 0 {
		t.Fatalf("marshal %#x", hr)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		hr, _, _ := initOLE.Call(0)
		if int32(hr) < 0 {
			t.Errorf("client OleInitialize %#x", hr)
			return
		}
		defer uninitOLE.Call()
		var proxy *shellInterface
		hr, _, _ = clipboardOLE.NewProc("CoGetInterfaceAndReleaseStream").Call(stream, uintptr(unsafe.Pointer(&dataIID)), uintptr(unsafe.Pointer(&proxy)))
		if hr != 0 {
			t.Errorf("unmarshal %#x", hr)
			return
		}
		defer proxy.release()
		ptr := uintptr(unsafe.Pointer(proxy))
		var enum *shellInterface
		hr, _, _ = syscall.SyscallN(proxy.methods[8], ptr, 1, uintptr(unsafe.Pointer(&enum)))
		if hr != 0 {
			t.Errorf("EnumFormatEtc %#x", hr)
			return
		}
		enum.release()
		format := formatEtc{format: fileDrop, aspect: contentAspect, index: -1, medium: hGlobal}
		hr, _, _ = syscall.SyscallN(proxy.methods[5], ptr, uintptr(unsafe.Pointer(&format)))
		if hr != 0 || calls.Load() != 0 {
			t.Errorf("QueryGetData %#x requests %d", hr, calls.Load())
			return
		}
		if err := shellCopy(ptr, destination); err != nil {
			t.Error(err)
		}
	}()
	deadline := time.After(delay + 15*time.Second)
	for {
		select {
		case <-done:
			if calls.Load() != 1 {
				t.Fatalf("expected one render, got %d", calls.Load())
			}
			for _, p := range []string{filepath.Base(input[0]), filepath.Join("资料", "nested.txt")} {
				b, err := os.ReadFile(filepath.Join(destination, p))
				if err != nil || string(b) != "on demand" {
					t.Fatal("shell copy", err)
				}
			}
			if st, err := os.Stat(filepath.Join(destination, "资料", "空目录")); err != nil || !st.IsDir() {
				t.Fatal("empty folder", err)
			}
			if delay > 0 {
				f, err := os.Open(filepath.Join(destination, "large.bin"))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				buf := make([]byte, len(block))
				for n := range 32 {
					block[0] = byte(n)
					if _, err := io.ReadFull(f, buf); err != nil || !bytes.Equal(buf, block) {
						t.Fatal("incorrect large file at MiB", n, err)
					}
				}
				if _, err := f.Read(buf); err != io.EOF {
					t.Fatal("unexpected trailing data", err)
				}
			}
			return
		case <-deadline:
			t.Fatal("COM callback timeout")
		default:
		}
		if err := pumpClipboard(20); err != nil {
			t.Fatal(err)
		}
	}
}

// IFileOperation consumes the marshaled IDataObject directly. Its input
// and destination are temporary test folders, never the live clipboard.
func shellCopy(data uintptr, destination string) error {
	itemID, _ := windows.GUIDFromString("{43826d1e-e718-42ee-bc55-a1e261c37bfe}")
	path, err := windows.UTF16PtrFromString(destination)
	if err != nil {
		return err
	}
	var folder *shellInterface
	hr, _, _ := windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateItemFromParsingName").Call(uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&itemID)), uintptr(unsafe.Pointer(&folder)))
	if int32(hr) < 0 {
		return fmt.Errorf("destination HRESULT %#x", hr)
	}
	defer folder.release()
	class, _ := windows.GUIDFromString("{3ad05575-8857-4850-9277-11b85bdb8e09}")
	iid, _ := windows.GUIDFromString("{947aab5f-0a5c-4c13-b4d6-4bf7836fc9f8}")
	var op *struct{ methods *[23]uintptr }
	hr, _, _ = clipboardOLE.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&class)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&op)))
	if int32(hr) < 0 {
		return fmt.Errorf("IFileOperation HRESULT %#x", hr)
	}
	ptr := uintptr(unsafe.Pointer(op))
	defer syscall.SyscallN(op.methods[2], ptr)
	// SetOperationFlags (silent, no confirmation, no error UI), CopyItems,
	// PerformOperations and GetAnyOperationsAborted.
	hr, _, _ = syscall.SyscallN(op.methods[5], ptr, 0x614)
	if int32(hr) < 0 {
		return fmt.Errorf("flags HRESULT %#x", hr)
	}
	hr, _, _ = syscall.SyscallN(op.methods[17], ptr, data, uintptr(unsafe.Pointer(folder)))
	if int32(hr) < 0 {
		return fmt.Errorf("CopyItems HRESULT %#x", hr)
	}
	hr, _, _ = syscall.SyscallN(op.methods[21], ptr)
	if int32(hr) < 0 {
		return fmt.Errorf("PerformOperations HRESULT %#x", hr)
	}
	var aborted int32
	hr, _, _ = syscall.SyscallN(op.methods[22], ptr, uintptr(unsafe.Pointer(&aborted)))
	if int32(hr) < 0 || aborted != 0 {
		return fmt.Errorf("copy aborted %d, HRESULT %#x", aborted, hr)
	}
	return nil
}
