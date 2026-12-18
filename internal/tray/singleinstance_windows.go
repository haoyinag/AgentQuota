//go:build windows

package tray

import (
	"syscall"
	"unsafe"
)

var (
	kernel32        = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutex = kernel32.NewProc("CreateMutexW")
	singleMutexHnd  uintptr
)

const errorAlreadyExists = 183

// AcquireSingleInstance ensures only one instance of agent-quota runs per user session.
// Returns false if another instance is already running.
func AcquireSingleInstance() bool {
	name, _ := syscall.UTF16PtrFromString(`Local\AgentQuotaSingleInstanceMutex`)
	h, _, err := procCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return true
	}
	if errno, ok := err.(syscall.Errno); ok && errno == errorAlreadyExists {
		_ = syscall.CloseHandle(syscall.Handle(h))
		return false
	}
	singleMutexHnd = h
	return true
}
