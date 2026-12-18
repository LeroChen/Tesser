package win32

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Indices in IShellLinkW and IPersistFile, including inherited COM methods.
const (
	queryInterface          = 0
	releaseInterface        = 2
	linkSetDescription      = 7
	linkSetWorkingDirectory = 9
	linkSetArguments        = 11
	linkSetIconLocation     = 17
	linkSetPath             = 20
	persistSave             = 6
	propertySetValue        = 6
	propertyCommit          = 7
)

type shellInterface struct{ methods *[21]uintptr }

func (obj *shellInterface) release() {
	syscall.SyscallN(obj.methods[releaseInterface], uintptr(unsafe.Pointer(obj)))
}
func shellResult(result uintptr) error {
	if int32(result) < 0 {
		return fmt.Errorf("Shell Link HRESULT 0x%08x", uint32(result))
	}
	return nil
}
func (obj *shellInterface) set(method int, text string) error {
	value, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	code, _, _ := syscall.SyscallN(obj.methods[method], uintptr(unsafe.Pointer(obj)), uintptr(unsafe.Pointer(value)))
	return shellResult(code)
}

type ShortcutLocation int

const (
	Desktop ShortcutLocation = iota
	StartMenu
)

// Use the current user's known folders, including redirected desktops.
// Supplying the application ID keeps distinct Mac entries in Start even
// though all the shortcuts run the same executable.
func (loc ShortcutLocation) destination(id string) (*windows.KNOWNFOLDERID, string, error) {
	if _, err := hex.DecodeString(id); err != nil || len(id) != 32 {
		return nil, "", os.ErrInvalid
	}
	switch loc {
	case Desktop:
		return windows.FOLDERID_Desktop, "", nil
	case StartMenu:
		return windows.FOLDERID_Programs, "Tesser.Remote.Mac." + id, nil
	default:
		return nil, "", os.ErrInvalid
	}
}

// CreateShortcut runs on a worker thread away from the UI COM apartment.
func CreateShortcut(loc ShortcutLocation, name, exe, id, icon string) (string, error) {
	known, appID, err := loc.destination(id)
	if err != nil {
		return "", err
	}
	folder, err := windows.KnownFolderPath(known, windows.KF_FLAG_CREATE)
	if err != nil {
		return "", err
	}
	err = shellLink(folder, name, exe, "--connect "+id, appID, icon)
	return filepath.Join(folder, name), err
}

func (obj *shellInterface) query(iid string) (*shellInterface, error) {
	guid, err := windows.GUIDFromString(iid)
	if err != nil {
		return nil, err
	}
	var result *shellInterface
	code, _, _ := syscall.SyscallN(obj.methods[queryInterface], uintptr(unsafe.Pointer(obj)), uintptr(unsafe.Pointer(&guid)), uintptr(unsafe.Pointer(&result)))
	return result, shellResult(code)
}

// PKEY_AppUserModel_ID is a VT_LPWSTR in the shortcut's property store.
func (obj *shellInterface) setAppID(id string) error {
	store, err := obj.query("{886D8EEB-8CF2-4446-8D02-CDBA1DBDCF99}")
	if err != nil {
		return err
	}
	defer store.release()
	guid, err := windows.GUIDFromString("{9F4C2855-9F79-4B39-A8D0-E1D42DE1D5F3}")
	if err != nil {
		return err
	}
	key := struct {
		format windows.GUID
		pid    uint32
	}{guid, 5}
	str, err := windows.UTF16PtrFromString(id)
	if err != nil {
		return err
	}
	value := struct {
		kind     uint16
		reserved [3]uint16
		text     *uint16
		padding  uintptr
	}{kind: 31, text: str}
	code, _, _ := syscall.SyscallN(store.methods[propertySetValue], uintptr(unsafe.Pointer(store)), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&value)))
	runtime.KeepAlive(str)
	if err := shellResult(code); err != nil {
		return err
	}
	code, _, _ = syscall.SyscallN(store.methods[propertyCommit], uintptr(unsafe.Pointer(store)))
	return shellResult(code)
}

func shellLink(folder, name, exe, arguments, appID, icon string) error {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || filepath.Ext(name) != ".lnk" || !filepath.IsAbs(exe) || !filepath.IsAbs(icon) {
		return os.ErrInvalid
	}
	target := filepath.Join(folder, name)
	if _, err := os.Lstat(target); err == nil {
		return os.ErrExist
	} else if !os.IsNotExist(err) {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return err
	}
	defer windows.CoUninitialize()

	class, _ := windows.GUIDFromString("{00021401-0000-0000-C000-000000000046}")
	iid, _ := windows.GUIDFromString("{000214F9-0000-0000-C000-000000000046}")
	var link *shellInterface
	create := windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	code, _, _ := create.Call(uintptr(unsafe.Pointer(&class)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&link)))
	if err := shellResult(code); err != nil {
		return err
	}
	defer link.release()
	for _, prop := range []struct {
		method int
		value  string
	}{
		{linkSetPath, exe}, {linkSetArguments, arguments}, {linkSetWorkingDirectory, filepath.Dir(exe)}, {linkSetDescription, "使用 Tesser 连接这台 Mac"},
	} {
		if err := link.set(prop.method, prop.value); err != nil {
			return err
		}
	}
	// IShellLinkW::SetIconLocation takes a path and an icon index.
	iconPath, err := windows.UTF16PtrFromString(icon)
	if err != nil {
		return err
	}
	code, _, _ = syscall.SyscallN(link.methods[linkSetIconLocation], uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(iconPath)), 0)
	runtime.KeepAlive(iconPath)
	if err := shellResult(code); err != nil {
		return err
	}
	if appID != "" {
		if err := link.setAppID(appID); err != nil {
			return err
		}
	}
	file, err := link.query("{0000010B-0000-0000-C000-000000000046}")
	if err != nil {
		return err
	}
	defer file.release()

	// Publish a complete link without replacing existing items,
	// including a link created by another instance while COM was starting.
	tmp, err := os.MkdirTemp(folder, ".tesser-link-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	staged := filepath.Join(tmp, "Tesser.lnk")
	defer os.Remove(staged)
	src, err := windows.UTF16PtrFromString(staged)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	code, _, _ = syscall.SyscallN(file.methods[persistSave], uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(src)), 1)
	if err := shellResult(code); err != nil {
		return err
	}
	return windows.MoveFile(src, dst)
}
