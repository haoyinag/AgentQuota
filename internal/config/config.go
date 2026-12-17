package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const AppName = "agent-quota-tray"

// Config holds user-configurable runtime settings.
type Config struct {
	LocalRefreshSeconds  int     `json:"local_refresh_seconds"`
	RemoteRefreshSeconds int     `json:"remote_refresh_seconds"`
	WarnThresholdPercent float64 `json:"warn_threshold_percent"`
	CritThresholdPercent float64 `json:"crit_threshold_percent"`

	EnableAntigravity bool   `json:"enable_antigravity"`
	AgyCommand        string `json:"agy_command"`
	AgyTimeoutSeconds int    `json:"agy_timeout_seconds"`
	AgyRetries        int    `json:"agy_retries"`

	EnableCodex       bool   `json:"enable_codex"`
	CodexSessionsDir  string `json:"codex_sessions_dir"`
	CodexMaxScanFiles int    `json:"codex_max_scan_files"`
}

// Default returns a Config populated with safe defaults.
func Default() Config {
	home, _ := os.UserHomeDir()
	return Config{
		LocalRefreshSeconds:  12,
		RemoteRefreshSeconds: 60,
		WarnThresholdPercent: 50,
		CritThresholdPercent: 20,

		EnableAntigravity: true,
		AgyCommand:        "agy",
		AgyTimeoutSeconds: 30,
		AgyRetries:        2,

		EnableCodex:       true,
		CodexSessionsDir:  filepath.Join(home, ".codex", "sessions"),
		CodexMaxScanFiles: 20,
	}
}

// Dir returns %APPDATA%\agent-quota-tray (or fallback under user home).
func Dir() string {
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, AppName)
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "."+AppName)
}

// Path returns the full path to config.json.
func Path() string {
	return filepath.Join(Dir(), "config.json")
}

// Load reads config.json if present, otherwise creates it with defaults.
func Load() (Config, error) {
	cfg := Default()
	p := Path()
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			_ = Save(cfg)
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), err
	}
	cfg.normalize()
	return cfg, nil
}

// Save writes cfg to %APPDATA%\agent-quota-tray\config.json.
func Save(cfg Config) error {
	cfg.normalize()
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(Path(), data, 0o644)
}

func (c *Config) normalize() {
	def := Default()
	if c.LocalRefreshSeconds < 5 {
		c.LocalRefreshSeconds = def.LocalRefreshSeconds
	}
	if c.RemoteRefreshSeconds < 15 {
		c.RemoteRefreshSeconds = def.RemoteRefreshSeconds
	}
	if c.WarnThresholdPercent <= 0 || c.WarnThresholdPercent > 100 {
		c.WarnThresholdPercent = def.WarnThresholdPercent
	}
	if c.CritThresholdPercent <= 0 || c.CritThresholdPercent >= c.WarnThresholdPercent {
		c.CritThresholdPercent = def.CritThresholdPercent
	}
	if c.AgyCommand == "" {
		c.AgyCommand = def.AgyCommand
	}
	if c.AgyTimeoutSeconds < 5 {
		c.AgyTimeoutSeconds = def.AgyTimeoutSeconds
	}
	if c.AgyRetries < 0 {
		c.AgyRetries = 0
	}
	if c.CodexSessionsDir == "" {
		c.CodexSessionsDir = def.CodexSessionsDir
	}
	if c.CodexMaxScanFiles <= 0 {
		c.CodexMaxScanFiles = def.CodexMaxScanFiles
	}
}
