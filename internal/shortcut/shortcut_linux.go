//go:build linux

package shortcut

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/haoyinag/agent-quota/internal/config"
)

// ShortcutPath returns the per-user XDG desktop entry path for Linux app launchers.
func ShortcutPath() (string, error) {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "applications", config.AppName+".desktop"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errors.New("cannot resolve user home directory")
	}
	return filepath.Join(home, ".local", "share", "applications", config.AppName+".desktop"), nil
}

// Ensure creates or updates the per-user XDG desktop entry so desktop launchers can find Agent Quota.
func Ensure() error {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return err
	}
	exe, _ = filepath.Abs(exe)
	p, err := ShortcutPath()
	if err != nil {
		return err
	}
	if data, err := os.ReadFile(p); err == nil && strings.Contains(string(data), "Exec="+exe+"\n") {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	content := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=%s
Comment=Lightweight multi-AI Coding Agent quota and balance monitor
Exec=%s
Terminal=false
Categories=Development;Utility;
`, DisplayName, exe)
	return os.WriteFile(p, []byte(content), 0o644)
}

// Remove deletes the per-user XDG desktop entry if present.
func Remove() (bool, error) {
	p, err := ShortcutPath()
	if err != nil {
		return false, err
	}
	if err := os.Remove(p); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
