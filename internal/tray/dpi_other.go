//go:build !windows

package tray

// InitDPIAwareness is a no-op on non-Windows platforms.
func InitDPIAwareness() {}
