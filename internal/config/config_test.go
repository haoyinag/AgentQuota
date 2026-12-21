package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadFromStripsUTF8BOM(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"popup_trigger":"click","warn_threshold_percent":40}`)...)
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	cfg, err := LoadFrom(p)
	if err != nil {
		t.Fatalf("LoadFrom failed on BOM file: %v", err)
	}
	if cfg.EffectivePopupTrigger() != "click" || cfg.WarnThresholdPercent != 40 {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
}

func TestSaveToPreservesUnknownFieldsAndOmitsDefaultHomePaths(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	initial := `{"future_feature_flag": true, "custom_note": "keep-me", "popup_trigger": "hover"}`
	if err := os.WriteFile(p, []byte(initial), 0o644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	cfg, err := LoadFrom(p)
	if err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	cfg.PopupTrigger = "click"
	if err := SaveTo(p, cfg); err != nil {
		t.Fatalf("SaveTo failed: %v", err)
	}

	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read back failed: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unmarshal saved json failed: %v", err)
	}
	if raw["future_feature_flag"] != true || raw["custom_note"] != "keep-me" {
		t.Fatalf("unknown fields were lost on SaveTo: %+v", raw)
	}
	if raw["popup_trigger"] != "click" {
		t.Fatalf("updated field not persisted: %+v", raw)
	}
	if _, hasCodex := raw["codex_sessions_dir"]; hasCodex {
		t.Fatalf("default codex_sessions_dir should be omitted for cross-OS portability")
	}
	if _, hasClaude := raw["claude_projects_dir"]; hasClaude {
		t.Fatalf("default claude_projects_dir should be omitted for cross-OS portability")
	}
	if !strings.Contains(cfg.EffectiveCodexSessionsDir(), ".codex") {
		t.Fatalf("EffectiveCodexSessionsDir should resolve home path, got %q", cfg.EffectiveCodexSessionsDir())
	}
	if !strings.Contains(cfg.EffectiveClaudeProjectsDir(), ".claude") {
		t.Fatalf("EffectiveClaudeProjectsDir should resolve home path, got %q", cfg.EffectiveClaudeProjectsDir())
	}
}
