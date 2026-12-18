//go:build !windows

package tray

import (
	"os"
	"path/filepath"
	"syscall"
)

var lockFile *os.File

// AcquireSingleInstance uses a kernel-level non-blocking flock on macOS and Linux.
// The OS automatically releases the lock when the process exits or crashes.
func AcquireSingleInstance() bool {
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
