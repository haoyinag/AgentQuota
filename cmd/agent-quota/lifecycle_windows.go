//go:build windows

package main

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	attachParentProcess = ^uintptr(0)  // (DWORD)-1
	stdOutputHandle     = ^uintptr(10) // (DWORD)-11 (STD_OUTPUT_HANDLE)
	fileTypeDisk        = 1
	fileTypePipe        = 3
	cpUTF8              = 65001

	mbOK              = 0x00000000
	mbIconInformation = 0x00000040
	mbTopmost         = 0x00040000
)

var (
	kernel32Lifecycle      = syscall.NewLazyDLL("kernel32.dll")
	user32Lifecycle        = syscall.NewLazyDLL("user32.dll")
	procAttachConsole      = kernel32Lifecycle.NewProc("AttachConsole")
	procFreeConsole        = kernel32Lifecycle.NewProc("FreeConsole")
	procGetConsoleWindow   = kernel32Lifecycle.NewProc("GetConsoleWindow")
	procGetStdHandle       = kernel32Lifecycle.NewProc("GetStdHandle")
	procGetFileType        = kernel32Lifecycle.NewProc("GetFileType")
	procWriteConsoleW      = kernel32Lifecycle.NewProc("WriteConsoleW")
	procGetConsoleOutputCP = kernel32Lifecycle.NewProc("GetConsoleOutputCP")
	procSetConsoleOutputCP = kernel32Lifecycle.NewProc("SetConsoleOutputCP")
	procMessageBoxWLc      = user32Lifecycle.NewProc("MessageBoxW")
)

type cliConsole struct {
	hasConsole   bool
	redirected   bool
	attached     bool
	conOut       *os.File
	prevOutCP    uint32
	changedOutCP bool
}

func (c *cliConsole) Close() {
	if c == nil {
		return
	}
	if c.changedOutCP && c.prevOutCP != 0 {
		procSetConsoleOutputCP.Call(uintptr(c.prevOutCP))
	}
	if c.conOut != nil {
		_ = c.conOut.Close()
		c.conOut = nil
	}
	if c.attached {
		procFreeConsole.Call()
		c.attached = false
	}
}

// Print writes UTF-8 text safely: to os.Stdout when redirected/piped, or via UTF-16 WriteConsoleW
// when attached to a Windows console (preventing GBK/CP936 mojibake).
func (c *cliConsole) Print(text string, addReturnHint bool) {
	if c == nil || c.redirected || c.conOut == nil {
		fmt.Println(text)
		return
	}
	out := "\r\n" + text + "\r\n"
	if addReturnHint && c.attached {
		out += "(已完成，按回车键返回提示符)\r\n"
	}
	u16, err := syscall.UTF16FromString(out)
	if err != nil || len(u16) <= 1 {
		return
	}
	var written uint32
	procWriteConsoleW.Call(
		c.conOut.Fd(),
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(&written)),
		0,
	)
}

func isStdoutRedirected() bool {
	h, _, _ := procGetStdHandle.Call(stdOutputHandle)
	if h == 0 || h == ^uintptr(0) {
		return false
	}
	ft, _, _ := procGetFileType.Call(h)
	return ft == fileTypePipe || ft == fileTypeDisk
}

// attachParentConsole prepares CLI output for a -H=windowsgui binary.
// If stdout is already piped/redirected, it preserves os.Stdout untouched.
// Otherwise it attaches to the parent console, opens CONOUT$, and sets UTF-8 output CP for stdlib fmt calls.
func attachParentConsole() *cliConsole {
	if isStdoutRedirected() {
		return &cliConsole{hasConsole: true, redirected: true}
	}

	c := &cliConsole{}
	if hwnd, _, _ := procGetConsoleWindow.Call(); hwnd != 0 {
		c.hasConsole = true
	} else if ret, _, _ := procAttachConsole.Call(attachParentProcess); ret != 0 {
		c.hasConsole = true
		c.attached = true
	} else {
		return c
	}

	if oldCP, _, _ := procGetConsoleOutputCP.Call(); oldCP != 0 && oldCP != cpUTF8 {
		c.prevOutCP = uint32(oldCP)
		if ret, _, _ := procSetConsoleOutputCP.Call(cpUTF8); ret != 0 {
			c.changedOutCP = true
		}
	}

	if conOut, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		c.conOut = conOut
		os.Stdout = conOut
		os.Stderr = conOut
	}
	return c
}

func notifyLifecycleSummary(title, summary string, hasConsole, silent bool) {
	if hasConsole || silent {
		return
	}
	tPtr, _ := syscall.UTF16PtrFromString(title)
	mPtr, _ := syscall.UTF16PtrFromString(summary)
	procMessageBoxWLc.Call(0, uintptr(unsafe.Pointer(mPtr)), uintptr(unsafe.Pointer(tPtr)), mbOK|mbIconInformation|mbTopmost)
}
