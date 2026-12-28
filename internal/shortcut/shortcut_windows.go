//go:build windows

package shortcut

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
)

const (
	coInitApartmentThreaded = 0x2
	clsctxInprocServer      = 0x1
	sOK                     = 0x00000000
	sFalse                  = 0x00000001
	rpcEChangedMode         = 0x80010106
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidShellLink = guid{0x00021401, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIShellLinkW = guid{0x000214F9, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIPersistFil = guid{0x0000010B, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
)

type comObject struct {
	vtbl *[24]uintptr
}

// ShortcutPath returns the per-user Windows Start Menu Programs shortcut path.
func ShortcutPath() (string, error) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		dir, err := os.UserConfigDir()
		if err != nil || dir == "" {
			return "", errors.New("cannot resolve APPDATA directory")
		}
		appData = dir
	}
	return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", DisplayName+".lnk"), nil
}

// Ensure creates or updates the per-user Start Menu shortcut so Windows Start Menu
// and Win Search can find "Agent Quota" even for standalone portable .exe downloads.
func Ensure() error {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return err
	}
	exe, _ = filepath.Abs(exe)
	if isScoopManagedPath(exe) {
		return nil
	}
	lnkPath, err := ShortcutPath()
	if err != nil {
		return err
	}
	return ensureWindowsShortcut(lnkPath, exe)
}

// ensureWindowsShortcut writes a Windows .lnk shortcut via native COM IShellLinkW + IPersistFile
// (zero subprocesses, zero PowerShell/WScript.Shell invocation, zero Defender false positives).
func ensureWindowsShortcut(lnkPath, exePath string) error {
	if data, err := os.ReadFile(lnkPath); err == nil && bytesContainPath(data, exePath) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(lnkPath), 0o755); err != nil {
		return err
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coInitApartmentThreaded)
	hr32 := uint32(hr)
	if hr32 == sOK || hr32 == sFalse {
		defer procCoUninitialize.Call()
	} else if hr32 != rpcEChangedMode {
		return fmt.Errorf("CoInitializeEx failed: 0x%08x", hr32)
	}

	var shellLink *comObject
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIShellLinkW)),
		uintptr(unsafe.Pointer(&shellLink)),
	)
	if int32(hr) < 0 || shellLink == nil {
		return fmt.Errorf("CoCreateInstance(IShellLinkW) failed: 0x%08x", uint32(hr))
	}
	defer syscall.SyscallN(shellLink.vtbl[2], uintptr(unsafe.Pointer(shellLink)))

	exePtr, err := syscall.UTF16PtrFromString(exePath)
	if err != nil {
		return err
	}
	if hr, _, _ := syscall.SyscallN(shellLink.vtbl[20], uintptr(unsafe.Pointer(shellLink)), uintptr(unsafe.Pointer(exePtr))); int32(hr) < 0 {
		return fmt.Errorf("IShellLinkW.SetPath failed: 0x%08x", uint32(hr))
	}

	workDirPtr, err := syscall.UTF16PtrFromString(filepath.Dir(exePath))
	if err == nil {
		_, _, _ = syscall.SyscallN(shellLink.vtbl[9], uintptr(unsafe.Pointer(shellLink)), uintptr(unsafe.Pointer(workDirPtr)))
	}
	descPtr, err := syscall.UTF16PtrFromString("Agent Quota - AI Coding Agent Quota Monitor")
	if err == nil {
		_, _, _ = syscall.SyscallN(shellLink.vtbl[7], uintptr(unsafe.Pointer(shellLink)), uintptr(unsafe.Pointer(descPtr)))
	}

	var persistFile *comObject
	hr, _, _ = syscall.SyscallN(
		shellLink.vtbl[0],
		uintptr(unsafe.Pointer(shellLink)),
		uintptr(unsafe.Pointer(&iidIPersistFil)),
		uintptr(unsafe.Pointer(&persistFile)),
	)
	if int32(hr) < 0 || persistFile == nil {
		return fmt.Errorf("QueryInterface(IPersistFile) failed: 0x%08x", uint32(hr))
	}
	defer syscall.SyscallN(persistFile.vtbl[2], uintptr(unsafe.Pointer(persistFile)))

	lnkPtr, err := syscall.UTF16PtrFromString(lnkPath)
	if err != nil {
		return err
	}
	if hr, _, _ := syscall.SyscallN(persistFile.vtbl[6], uintptr(unsafe.Pointer(persistFile)), uintptr(unsafe.Pointer(lnkPtr)), 1); int32(hr) < 0 {
		return fmt.Errorf("IPersistFile.Save failed: 0x%08x", uint32(hr))
	}
	return nil
}

// Remove deletes the per-user Start Menu shortcut if present.
func Remove() (bool, error) {
	lnkPath, err := ShortcutPath()
	if err != nil {
		return false, err
	}
	if err := os.Remove(lnkPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
