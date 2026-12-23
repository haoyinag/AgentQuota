//go:build !windows

package tray

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/haoyinag/agent-quota/internal/config"
)

var lockFile *os.File

const (
	gracefulQuitTimeout = 2 * time.Second
	forceKillTimeout    = 1500 * time.Millisecond
)

// unixLockPath returns a per-user lock file path inside config.Dir() to avoid multi-user /tmp permission conflicts.
func unixLockPath() string {
	return filepath.Join(config.Dir(), "agent-quota.lock")
}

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
		if stopOtherUnixInstance(prev.PID, gracefulQuitTimeout, true) {
			writeRunningInstanceInfo()
			return true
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

// RequestQuitRunningInstance sends SIGTERM to a running background instance and waits for the lock to release,
// falling back to SIGKILL after timeout. Returns (stopped, found).
func RequestQuitRunningInstance(timeout time.Duration) (bool, bool) {
	if timeout <= 0 {
		timeout = gracefulQuitTimeout
	}
	if !isUnixInstanceRunning() {
		clearRunningInstanceInfoIfOwned(0)
		return false, false
	}

	prev, hasPrev := readRunningInstanceInfo()
	if !hasPrev || prev.PID <= 0 || prev.PID == os.Getpid() {
		return false, true
	}

	stopped := stopOtherUnixInstance(prev.PID, timeout, false)
	if stopped {
		clearRunningInstanceInfoIfOwned(0)
	}
	return stopped, true
}

// ReleaseSingleInstance releases the per-user lock file and clears the PID file if owned by this process.
func ReleaseSingleInstance() {
	clearRunningInstanceInfoIfOwned(os.Getpid())
	if lockFile != nil {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		_ = lockFile.Close()
		lockFile = nil
	}
}

func stopOtherUnixInstance(pid int, timeout time.Duration, acquireLock bool) bool {
	checkDone := func() bool {
		if acquireLock {
			return tryAcquireUnixLock()
		}
		return !isUnixInstanceRunning()
	}

	_ = syscall.Kill(pid, syscall.SIGTERM)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		if checkDone() {
			return true
		}
	}

	_ = syscall.Kill(pid, syscall.SIGKILL)
	deadline = time.Now().Add(forceKillTimeout)
	for time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		if checkDone() {
			return true
		}
	}
	return checkDone()
}

func isUnixInstanceRunning() bool {
	lockPath := unixLockPath()
	f, err := os.OpenFile(lockPath, os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return true
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

func tryAcquireUnixLock() bool {
	lockPath := unixLockPath()
	_ = os.MkdirAll(filepath.Dir(lockPath), 0o755)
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
