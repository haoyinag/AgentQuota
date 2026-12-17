//go:build windows

package provider

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

func hideCmdWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}
