//go:build !windows

package autostart

import "errors"

// IsEnabled returns false on non-Windows platforms until LaunchAgent/XDG autostart is wired.
func IsEnabled(appName string) bool {
	return false
}

// SetEnabled is not yet implemented on non-Windows platforms.
func SetEnabled(appName string, enabled bool) error {
	return errors.New("autostart is currently only implemented on Windows")
}
