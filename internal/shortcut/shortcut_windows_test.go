//go:build windows

package shortcut

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureWindowsShortcut_CreatesAndIdempotent(t *testing.T) {
	dir := t.TempDir()
	lnkPath := filepath.Join(dir, "Agent Quota.lnk")
	fakeExe := filepath.Join(dir, "agent-quota.exe")
	if err := os.WriteFile(fakeExe, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := ensureWindowsShortcut(lnkPath, fakeExe); err != nil {
		t.Fatalf("ensureWindowsShortcut failed: %v", err)
	}
	data, err := os.ReadFile(lnkPath)
	if err != nil {
		t.Fatalf("expected shortcut file to exist: %v", err)
	}
	if !bytesContainPath(data, fakeExe) {
		t.Fatalf("expected created .lnk file to contain target path %q", fakeExe)
	}

	// Second call should be a fast no-op.
	if err := ensureWindowsShortcut(lnkPath, fakeExe); err != nil {
		t.Fatalf("second ensureWindowsShortcut failed: %v", err)
	}
}
