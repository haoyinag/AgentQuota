//go:build !windows

package tray

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

var lockFile *os.File

// AcquireSingleInstance uses a kernel-level non-blocking flock on macOS and Linux.
func AcquireSingleInstance() bool {
	return AcquireSingleInstanceWithOptions(false)
}

// AcquireSingleInstanceWithOptions acquires the single-instance lock, optionally replacing an older instance.
func AcquireSingleInstanceWithOptions(replace bool) bool {
	if tryAcquireUnixLock() {
		writeRunningInstanceInfo()
		return true
	}

	prev, hasPrev := readRunningInstanceInfo()
	if replace && hasPrev && prev.PID > 0 && prev.PID != os.Getpid() {
		_ = syscall.Kill(prev.PID, syscall.SIGTERM)
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(150 * time.Millisecond)
			if tryAcquireUnixLock() {
				writeRunningInstanceInfo()
				return true
			}
		}
	}

	if hasPrev && prev.PID > 0 && prev.PID != os.Getpid() {
		// Wake up the already-running instance (e.g. reveal macOS menu-bar popover on relaunch).
		_ = syscall.Kill(prev.PID, syscall.SIGUSR1)
	}
	if hasPrev && prev.ExePath != "" {
		fmt.Fprintf(os.Stderr, "[agent-quota] already running: %s (%s, pid=%d). Stop it or run with --replace.\n", prev.ExePath, prev.Version, prev.PID)
	} else {
		fmt.Fprintln(os.Stderr, "[agent-quota] another instance is already running. Stop it or run with --replace.")
	}
	return false
}

func tryAcquireUnixLock() bool {
	lockPath := filepath.Join(os.TempDir(), "agent-quota.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return false
	}
	lockFile = f
	return true
}
