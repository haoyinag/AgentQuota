//go:build !windows && !linux

package shortcut

// Ensure is a no-op on macOS because Spotlight and Launchpad index /Applications/AgentQuota.app natively.
func Ensure() error {
	return nil
}

// Remove is a no-op on macOS because no separate Start Menu shortcut is created.
func Remove() (bool, error) {
	return false, nil
}
