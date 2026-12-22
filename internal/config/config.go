package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

const AppName = "agent-quota"

// Version is the semantic version string, overridable via -ldflags "-X github.com/haoyinag/agent-quota/internal/config.Version=...".
var Version = "v0.6.1"

// BalanceAccountConfig defines an additional balance-platform account or gateway instance.
// It enables monitoring multiple accounts/endpoints of the same provider side by side.
type BalanceAccountConfig struct {
	Provider string `json:"provider"`           // "deepseek" | "openrouter" | "moonshot" | "siliconflow" | "oneapi"
	Label    string `json:"label,omitempty"`    // Optional display alias (e.g. "公司", "个人", "A站")
	APIKey   string `json:"api_key,omitempty"`
	Endpoint string `json:"endpoint,omitempty"` // Full API URL; for "oneapi", base URL
	Currency string `json:"currency,omitempty"` // Only used by "oneapi" (default "USD")
	Enabled  *bool  `json:"enabled,omitempty"`  // Defaults to true when omitted
}

// IsEnabled returns true when Enabled is nil or true.
func (c BalanceAccountConfig) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// CustomProviderConfig defines an external command that outputs a model.Snapshot JSON.
type CustomProviderConfig struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Command        string   `json:"command"`
	Args           []string `json:"args,omitempty"`
	Kind           string   `json:"kind,omitempty"` // "local" or "remote" (default "remote")
	TimeoutSeconds int      `json:"timeout_seconds,omitempty"`
	Enabled        bool     `json:"enabled"`
}

// Config holds user-configurable runtime settings.
type Config struct {
	LocalRefreshSeconds  int     `json:"local_refresh_seconds"`
	RemoteRefreshSeconds int     `json:"remote_refresh_seconds"`
	WarnThresholdPercent float64 `json:"warn_threshold_percent"`
	CritThresholdPercent float64 `json:"crit_threshold_percent"`
	EnableNotifications  *bool   `json:"enable_notifications,omitempty"`
	PopupTrigger         string  `json:"popup_trigger,omitempty"`           // "hover" (default) or "click"
	PopupAutoHideSeconds int     `json:"popup_auto_hide_seconds,omitempty"` // 0 = manual close; >0 = auto-hide after idle seconds when cursor is outside
	TrayIconStyle        string  `json:"tray_icon_style,omitempty"`         // "liquid" (default), "static", or "dot"
	TrayIconMode         string  `json:"tray_icon_mode,omitempty"`          // "active" (default), "cycle", or "worst"

	EnableAntigravity bool   `json:"enable_antigravity"`
	AgyCommand        string `json:"agy_command"`
	AgyTimeoutSeconds int    `json:"agy_timeout_seconds"`
	AgyRetries        int    `json:"agy_retries"`

	EnableCodex       bool   `json:"enable_codex"`
	CodexSessionsDir  string `json:"codex_sessions_dir,omitempty"`
	CodexMaxScanFiles int    `json:"codex_max_scan_files"`

	EnableClaudeCode       bool   `json:"enable_claude_code"`
	ClaudeProjectsDir      string `json:"claude_projects_dir,omitempty"`
	ClaudeCodeMaxScanFiles int    `json:"claude_code_max_scan_files"`

	EnableDeepSeek   bool   `json:"enable_deepseek"`
	DeepSeekAPIKey   string `json:"deepseek_api_key,omitempty"`
	DeepSeekEndpoint string `json:"deepseek_endpoint,omitempty"`

	EnableOpenRouter   bool   `json:"enable_openrouter"`
	OpenRouterAPIKey   string `json:"openrouter_api_key,omitempty"`
	OpenRouterEndpoint string `json:"openrouter_endpoint,omitempty"`

	EnableMoonshot   bool   `json:"enable_moonshot"`
	MoonshotAPIKey   string `json:"moonshot_api_key,omitempty"`
	MoonshotEndpoint string `json:"moonshot_endpoint,omitempty"`

	EnableSiliconFlow   bool   `json:"enable_siliconflow"`
	SiliconFlowAPIKey   string `json:"siliconflow_api_key,omitempty"`
	SiliconFlowEndpoint string `json:"siliconflow_endpoint,omitempty"`

	EnableOneAPI   bool   `json:"enable_oneapi"`
	OneAPIBaseURL  string `json:"oneapi_base_url,omitempty"`
	OneAPIKey      string `json:"oneapi_api_key,omitempty"`
	OneAPICurrency string `json:"oneapi_currency,omitempty"`

	BalanceAccounts []BalanceAccountConfig `json:"balance_accounts,omitempty"`
	CustomProviders []CustomProviderConfig `json:"custom_providers,omitempty"`
}

// NotificationsEnabled returns true unless explicitly disabled in config.json.
func (c Config) NotificationsEnabled() bool {
	return c.EnableNotifications == nil || *c.EnableNotifications
}

// EffectivePopupTrigger returns "click" or "hover" (default).
func (c Config) EffectivePopupTrigger() string {
	if c.PopupTrigger == "click" || c.PopupTrigger == "button" {
		return "click"
	}
	return "hover"
}

// EffectiveTrayIconStyle returns "liquid" (default), "static", or "dot".
func (c Config) EffectiveTrayIconStyle() string {
	switch c.TrayIconStyle {
	case "static", "dot":
		return c.TrayIconStyle
	default:
		return "liquid"
	}
}

// EffectiveTrayIconMode returns "active" (default), "cycle", or "worst".
func (c Config) EffectiveTrayIconMode() string {
	switch c.TrayIconMode {
	case "cycle", "worst":
		return c.TrayIconMode
	default:
		return "active"
	}
}

// EffectiveCodexSessionsDir resolves CodexSessionsDir or defaults dynamically to ~/.codex/sessions.
func (c Config) EffectiveCodexSessionsDir() string {
	if c.CodexSessionsDir != "" {
		return c.CodexSessionsDir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".codex", "sessions")
}

// EffectiveClaudeProjectsDir resolves ClaudeProjectsDir or defaults dynamically to ~/.claude/projects.
func (c Config) EffectiveClaudeProjectsDir() string {
	if c.ClaudeProjectsDir != "" {
		return c.ClaudeProjectsDir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude", "projects")
}

// ScriptsDir returns the standard directory for user custom_provider scripts (decoupled from binary location).
func ScriptsDir() string {
	return filepath.Join(Dir(), "scripts")
}

// Default returns a Config populated with safe defaults.
// OS-specific user home paths are intentionally omitted so config.json stays portable across OSes.
func Default() Config {
	return Config{
		LocalRefreshSeconds:  12,
		RemoteRefreshSeconds: 60,
		WarnThresholdPercent: 50,
		CritThresholdPercent: 20,
		PopupTrigger:         "hover",
		PopupAutoHideSeconds: 0,
		TrayIconStyle:        "liquid",
		TrayIconMode:         "active",

		EnableAntigravity: true,
		AgyCommand:        "agy",
		AgyTimeoutSeconds: 30,
		AgyRetries:        2,

		EnableCodex:       true,
		CodexMaxScanFiles: 20,

		EnableClaudeCode:       true,
		ClaudeCodeMaxScanFiles: 30,

		EnableDeepSeek:   true,
		DeepSeekEndpoint: "https://api.deepseek.com/user/balance",

		EnableOpenRouter:   true,
		OpenRouterEndpoint: "https://openrouter.ai/api/v1/credits",

		EnableMoonshot:   true,
		MoonshotEndpoint: "https://api.moonshot.cn/v1/users/me/balance",

		EnableSiliconFlow:   true,
		SiliconFlowEndpoint: "https://api.siliconflow.cn/v1/user/info",

		EnableOneAPI:   true,
		OneAPICurrency: "USD",
	}
}

// Dir returns the OS-standard config directory for agent-quota.
func Dir() string {
	switch runtime.GOOS {
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, AppName)
		}
	case "darwin":
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Library", "Application Support", AppName)
		}
	default:
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			return filepath.Join(xdg, AppName)
		}
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, ".config", AppName)
		}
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
	return LoadFrom(Path())
}

// LoadFrom reads a config JSON file (stripping UTF-8 BOM if present).
func LoadFrom(p string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			_ = SaveTo(p, cfg)
			return cfg, nil
		}
		return cfg, err
	}
	// Strip UTF-8 BOM if present (common when edited by Windows Notepad / PowerShell 5.1).
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), err
	}
	cfg.normalize()
	return cfg, nil
}

// Save writes cfg to config.json while preserving any unknown fields from newer versions.
func Save(cfg Config) error {
	return SaveTo(Path(), cfg)
}

// SaveTo merges cfg into an existing JSON file (if valid) so unknown/future keys are never dropped.
func SaveTo(p string, cfg Config) error {
	cfg.normalize()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}

	rawCfg, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var updated map[string]any
	if err := json.Unmarshal(rawCfg, &updated); err != nil {
		return err
	}

	merged := make(map[string]any, len(updated))
	if existingData, err := os.ReadFile(p); err == nil {
		existingData = bytes.TrimPrefix(existingData, []byte{0xEF, 0xBB, 0xBF})
		_ = json.Unmarshal(existingData, &merged)
	}
	for k, v := range updated {
		merged[k] = v
	}

	data, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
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
	if c.CodexMaxScanFiles <= 0 {
		c.CodexMaxScanFiles = def.CodexMaxScanFiles
	}
	if c.ClaudeCodeMaxScanFiles <= 0 {
		c.ClaudeCodeMaxScanFiles = def.ClaudeCodeMaxScanFiles
	}
	if c.DeepSeekEndpoint == "" {
		c.DeepSeekEndpoint = def.DeepSeekEndpoint
	}
}
