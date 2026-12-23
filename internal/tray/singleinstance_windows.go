//go:build windows

package tray

import (
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"

	"github.com/haoyinag/agent-quota/internal/config"
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutex              = kernel32.NewProc("CreateMutexW")
	procMessageBoxW              = user32.NewProc("MessageBoxW")
	procFindWindowExW            = user32.NewProc("FindWindowExW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	singleMutexHnd               uintptr
)

const (
	errorAlreadyExists = 183
	mbOK               = 0x00000000
	mbYesNo            = 0x00000004
	mbIconQuestion     = 0x00000020
	mbIconWarning      = 0x00000030
	mbIconInformation  = 0x00000040
	mbTopmost          = 0x00040000
	idYes              = 6
)

const (
	gracefulQuitTimeout = 2 * time.Second
	forceKillTimeout    = 1500 * time.Millisecond
)

// AcquireSingleInstance ensures only one instance of agent-quota runs per user session.
func AcquireSingleInstance() bool {
	return AcquireSingleInstanceWithOptions(false)
}

// AcquireSingleInstanceWithOptions acquires the per-session mutex.
// When replace is true and another instance is running, it gracefully stops the previous instance
// (falling back to Kill after timeout) and takes over.
// When replace is false and another instance is running, it asks the user via an interactive MB_YESNO dialog
// whether to close the older instance and launch the current one.
func AcquireSingleInstanceWithOptions(replace bool) bool {
	if tryAcquireWindowsMutex() {
		writeRunningInstanceInfo()
		return true
	}

	prev, hasPrev := readRunningInstanceInfo()
	if !replace {
		msg := fmt.Sprintf(
			"检测到已有 Agent Quota 正在后台运行。\n\n是否自动关闭旧版本并启动当前版本（%s）？",
			config.Version,
		)
		if hasPrev && prev.ExePath != "" {
			msg = fmt.Sprintf(
				"检测到已有 Agent Quota 正在后台运行：\n%s (%s)\n\n是否自动关闭旧版本并启动当前版本（%s）？",
				prev.ExePath, prev.Version, config.Version,
			)
		}
		if showWindowsMessageBox("Agent Quota", msg, mbYesNo|mbIconQuestion|mbTopmost) != idYes {
			return false
		}
		replace = true
	}

	if replace {
		if stopOtherWindowsInstance(prev, hasPrev, gracefulQuitTimeout, true) {
			writeRunningInstanceInfo()
			return true
		}
	}

	errMsg := "未能自动关闭旧版本 Agent Quota，请先右键系统托盘图标点击「退出」后重试。"
	showWindowsMessageBox("Agent Quota", errMsg, mbOK|mbIconWarning|mbTopmost)
	return false
}

// RequestQuitRunningInstance asks any currently running background instance to exit gracefully
// (so the tray icon is cleanly removed via NIM_DELETE), falling back to process termination after timeout.
// Returns (stopped, found).
func RequestQuitRunningInstance(timeout time.Duration) (bool, bool) {
	if timeout <= 0 {
		timeout = gracefulQuitTimeout
	}
	if !isWindowsInstanceRunning() {
		clearRunningInstanceInfoIfOwned(0)
		return false, false
	}

	prev, hasPrev := readRunningInstanceInfo()
	stopped := stopOtherWindowsInstance(prev, hasPrev, timeout, false)
	if stopped {
		clearRunningInstanceInfoIfOwned(0)
	}
	return stopped, true
}

// ReleaseSingleInstance releases the single-instance mutex and removes the PID file if owned by this process.
func ReleaseSingleInstance() {
	clearRunningInstanceInfoIfOwned(os.Getpid())
	if singleMutexHnd != 0 {
		_ = syscall.CloseHandle(syscall.Handle(singleMutexHnd))
		singleMutexHnd = 0
	}
}

func stopOtherWindowsInstance(prev runningInstanceInfo, hasPrev bool, timeout time.Duration, acquireMutex bool) bool {
	checkDone := func() bool {
		if acquireMutex {
			return tryAcquireWindowsMutex()
		}
		return !isWindowsInstanceRunning()
	}

	// Step 1: Send graceful wmTrayQuit to every other AgentQuotaTrayHostWindow so WinTray runs NIM_DELETE.
	signaled := signalOtherTrayWindows()
	if signaled {
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
			if checkDone() {
				return true
			}
		}
	}

	// Step 2: Fallback to forceful termination if graceful quit timed out or no tray window was found.
	if hasPrev && prev.PID > 0 && prev.PID != os.Getpid() {
		if proc, err := os.FindProcess(prev.PID); err == nil {
			_ = proc.Kill()
		}
		deadline := time.Now().Add(forceKillTimeout)
		for time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
			if checkDone() {
				return true
			}
		}
	}

	return checkDone()
}

func signalOtherTrayWindows() bool {
	className, err := syscall.UTF16PtrFromString("AgentQuotaTrayHostWindow")
	if err != nil {
		return false
	}
	selfPID := uint32(os.Getpid())
	var hwnd uintptr
	signaled := false
	for {
		next, _, _ := procFindWindowExW.Call(0, hwnd, uintptr(unsafe.Pointer(className)), 0)
		if next == 0 {
			break
		}
		hwnd = next
		var pid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != 0 && pid == selfPID {
			continue
		}
		procPostMessageW.Call(hwnd, wmTrayQuit, 0, 0)
		signaled = true
	}
	return signaled
}

func isWindowsInstanceRunning() bool {
	name, _ := syscall.UTF16PtrFromString(`Local\AgentQuotaSingleInstanceMutex`)
	h, _, err := procCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return false
	}
	_ = syscall.CloseHandle(syscall.Handle(h))
	errno, ok := err.(syscall.Errno)
	return ok && errno == errorAlreadyExists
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

func showWindowsMessageBox(title, body string, flags uintptr) uintptr {
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	msgPtr, _ := syscall.UTF16PtrFromString(body)
	ret, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(msgPtr)), uintptr(unsafe.Pointer(titlePtr)), flags)
	return ret
}
