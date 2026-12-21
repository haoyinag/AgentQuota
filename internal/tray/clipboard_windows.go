package tray

import (
	"syscall"
	"unsafe"
)

var (
	procOpenClipboard = user32.NewProc("OpenClipboard")
	procCloseClip     = user32.NewProc("CloseClipboard")
	procEmptyClip     = user32.NewProc("EmptyClipboard")
	procSetClipData   = user32.NewProc("SetClipboardData")
	procGlobalAlloc   = kernel32.NewProc("GlobalAlloc")
	procGlobalLock    = kernel32.NewProc("GlobalLock")
	procGlobalUnlock  = kernel32.NewProc("GlobalUnlock")
	procGlobalFree    = kernel32.NewProc("GlobalFree")
	procRtlMoveMemory = kernel32.NewProc("RtlMoveMemory")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

// copyTextToClipboard writes UTF-16 text to the Windows clipboard using pure Win32 APIs.
func copyTextToClipboard(text string) bool {
	u16, err := syscall.UTF16FromString(text)
	if err != nil || len(u16) == 0 {
		return false
	}

	r, _, _ := procOpenClipboard.Call(0)
	if r == 0 {
		return false
	}
	defer procCloseClip.Call()

	procEmptyClip.Call()

	byteLen := uintptr(len(u16) * 2)
	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return false
	}

	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return false
	}

	procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&u16[0])), byteLen)
	procGlobalUnlock.Call(hMem)

	res, _, _ := procSetClipData.Call(cfUnicodeText, hMem)
	if res == 0 {
		procGlobalFree.Call(hMem)
		return false
	}
	return true
}
