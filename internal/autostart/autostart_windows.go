package autostart

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// IsEnabled checks whether the app is registered in HKCU Run.
func IsEnabled(appName string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetStringValue(appName)
	return err == nil && val != ""
}

// SetEnabled enables or disables HKCU Run autostart for the current executable.
func SetEnabled(appName string, enabled bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	if !enabled {
		err := k.DeleteValue(appName)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.Abs(exe)
	return k.SetStringValue(appName, `"`+exe+`"`)
}

// SyncPathIfEnabled updates the registered HKCU Run path when the binary moved to a new location.
func SyncPathIfEnabled(appName string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	val, _, err := k.GetStringValue(appName)
	_ = k.Close()
	if err != nil || strings.TrimSpace(val) == "" {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.Abs(exe)
	registered := strings.Trim(strings.TrimSpace(val), `"`)
	if strings.EqualFold(filepath.Clean(registered), filepath.Clean(exe)) {
		return nil
	}
	return SetEnabled(appName, true)
}
