//go:build !windows

package autostart

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func autostartFilePath(appName string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errors.New("cannot resolve user home directory")
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "LaunchAgents", fmt.Sprintf("com.%s.plist", appName)), nil
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "autostart", appName+".desktop"), nil
	}
	return filepath.Join(home, ".config", "autostart", appName+".desktop"), nil
}

// IsEnabled checks whether a macOS LaunchAgent plist or Linux XDG desktop entry exists.
func IsEnabled(appName string) bool {
	p, err := autostartFilePath(appName)
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

// SetEnabled creates or removes the macOS LaunchAgent plist or Linux XDG autostart desktop file.
func SetEnabled(appName string, enabled bool) error {
	p, err := autostartFilePath(appName)
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}

	var content string
	if runtime.GOOS == "darwin" {
		esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;")
		content = fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
</dict>
</plist>
`, esc.Replace(appName), esc.Replace(exe))
	} else {
		content = fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=%s
Exec=%s
X-GNOME-Autostart-enabled=true
`, appName, exe)
	}
	return os.WriteFile(p, []byte(content), 0o644)
}

// SyncPathIfEnabled updates the LaunchAgent plist / XDG desktop entry if the binary moved.
func SyncPathIfEnabled(appName string) error {
	p, err := autostartFilePath(appName)
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if strings.Contains(string(data), exe) {
		return nil
	}
	return SetEnabled(appName, true)
}
