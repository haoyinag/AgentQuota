//go:build windows

package tray

import (
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32        = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutex = kernel32.NewProc("CreateMutexW")
	procMessageBoxW = user32.NewProc("MessageBoxW")
	singleMutexHnd  uintptr
)

const (
	errorAlreadyExists = 183
	mbOK               = 0x00000000
	mbIconInformation  = 0x00000040
	mbTopmost          = 0x00040000
)

// AcquireSingleInstance ensures only one instance of agent-quota runs per user session.
func AcquireSingleInstance() bool {
	return AcquireSingleInstanceWithOptions(false)
}

// AcquireSingleInstanceWithOptions acquires the per-session mutex.
// When replace is true and another instance is running, it terminates the previous instance and takes over.
// When replace is false and another instance is running, it displays a clear notice instead of exiting silently.
func AcquireSingleInstanceWithOptions(replace bool) bool {
	if tryAcquireWindowsMutex() {
		writeRunningInstanceInfo()
		return true
	}

	prev, hasPrev := readRunningInstanceInfo()
	if replace && hasPrev && prev.PID > 0 && prev.PID != os.Getpid() {
		if proc, err := os.FindProcess(prev.PID); err == nil {
			_ = proc.Kill()
		}
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(150 * time.Millisecond)
			if tryAcquireWindowsMutex() {
				writeRunningInstanceInfo()
				return true
			}
		}
	}

	msg := "检测到已有 Agent Quota 正在后台运行。\n\n如需切换为当前位置的新版本，请先右键系统托盘图标点击「退出」，或使用 --replace 参数启动。"
	if hasPrev && prev.ExePath != "" {
		msg = fmt.Sprintf("检测到已有 Agent Quota 正在后台运行：\n%s (%s)\n\n如需切换为当前位置的新版本，请先右键系统托盘图标点击「退出」，或使用 --replace 参数启动。", prev.ExePath, prev.Version)
	}
	titlePtr, _ := syscall.UTF16PtrFromString("Agent Quota")
	msgPtr, _ := syscall.UTF16PtrFromString(msg)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(msgPtr)), uintptr(unsafe.Pointer(titlePtr)), mbOK|mbIconInformation|mbTopmost)
	return false
}

func tryAcquireWindowsMutex() bool {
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
