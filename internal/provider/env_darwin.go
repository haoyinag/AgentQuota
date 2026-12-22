//go:build darwin

package provider

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var macPathOnce sync.Once

func init() {
	EnrichMacOSPath()
}

// EnrichMacOSPath appends common Homebrew, Antigravity.app, and user CLI directories to PATH
// so Finder-launched .app bundles reliably discover `agy` and custom scripts before BuildFromConfig runs.
func EnrichMacOSPath() {
	macPathOnce.Do(func() {
		home, _ := os.UserHomeDir()
		extra := []string{
			"/opt/homebrew/bin",
			"/opt/homebrew/sbin",
			"/usr/local/bin",
			"/Applications/Antigravity.app/Contents/Resources/app/bin",
		}
		if home != "" {
			extra = append(extra,
				filepath.Join(home, "Applications", "Antigravity.app", "Contents", "Resources", "app", "bin"),
				filepath.Join(home, ".antigravity", "antigravity", "bin"),
				filepath.Join(home, ".antigravity", "bin"),
				filepath.Join(home, ".gemini", "antigravity", "bin"),
				filepath.Join(home, ".local", "bin"),
				filepath.Join(home, "bin"),
				filepath.Join(home, ".volta", "bin"),
				filepath.Join(home, ".npm-global", "bin"),
			)
		}
		appendToPATH(extra)

		// Fallback: if `agy` is still not found (e.g. installed via nvm/fnm/asdf/custom shell profile),
		// run a bounded login-shell probe once to discover its directory.
		if _, err := exec.LookPath("agy"); err != nil {
			if dir := probeCommandDirViaLoginShell("agy"); dir != "" {
				appendToPATH([]string{dir})
			}
		}
	})
}

func appendToPATH(dirs []string) {
	cur := os.Getenv("PATH")
	parts := strings.Split(cur, ":")
	seen := make(map[string]bool, len(parts)+len(dirs))
	cleaned := make([]string, 0, len(parts)+len(dirs))
	for _, p := range parts {
		if p != "" && !seen[p] {
			seen[p] = true
			cleaned = append(cleaned, p)
		}
	}
	for _, d := range dirs {
		if d != "" && !seen[d] {
			seen[d] = true
			cleaned = append(cleaned, d)
		}
	}
	_ = os.Setenv("PATH", strings.Join(cleaned, ":"))
}

func probeCommandDirViaLoginShell(cmdName string) string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, shell, "-lc", "command -v "+cmdName).Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		p := strings.TrimSpace(line)
		if p != "" && filepath.IsAbs(p) {
			if info, statErr := os.Stat(p); statErr == nil && !info.IsDir() {
				return filepath.Dir(p)
			}
		}
	}
	return ""
}
