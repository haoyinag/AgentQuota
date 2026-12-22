package tray

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/haoyinag/agent-quota/internal/history"
	"github.com/haoyinag/agent-quota/internal/model"
)

func TestBuildMacPopoverStateListAndDetailAndError(t *testing.T) {
	now := time.Date(2026, 12, 22, 18, 30, 0, 0, time.Local)
	reset5h := now.Add(2*time.Hour + 15*time.Minute)
	snaps := []model.Snapshot{
		{
			ProviderID:   "codex",
			ProviderName: "VS Code Codex",
			ProviderType: "codex",
			SourceTag:    "订阅",
			SourceHint:   "~/.codex/sessions",
			FetchedAt:    now,
			Groups: []model.Group{
				{
					ID:   "codex-main",
					Name: "Codex",
					Buckets: []model.Bucket{
						{Window: model.Window5H, Label: "5h", RemainingPercent: 78, ResetAt: &reset5h},
						{Window: model.WindowWeekly, Label: "周", RemainingPercent: 62},
					},
				},
			},
		},
		{
			ProviderID:   "antigravity",
			ProviderName: "Google Antigravity",
			ProviderType: "antigravity",
			Err:          "已检测到 Antigravity 客户端，但未找到 agy CLI。",
		},
	}

	hist := history.Open(filepath.Join(t.TempDir(), "history.jsonl"))
	hist.Record(snaps, now.Add(-2*time.Hour))
	snaps[0].Groups[0].Buckets[0].RemainingPercent = 65
	hist.Record(snaps, now)

	// 1. List view with card + error banner.
	listState := buildMacPopoverState(snaps, popupViewState{kind: viewList}, hist, 30, 15, now, now, "v0.6.2", "/Applications/AgentQuota.app", "/tmp/cfg", "")
	if listState.View != "list" || len(listState.Cards) != 1 || !listState.HasErrors || listState.ErrorCount != 1 {
		t.Fatalf("unexpected list state: %+v", listState)
	}
	if listState.Cards[0].Buckets[0].ResetText != "2h15m" || !listState.Cards[0].Buckets[0].IsPercent {
		t.Fatalf("unexpected bucket formatting: %+v", listState.Cards[0].Buckets[0])
	}

	// 2. Detail view with sparkline and metadata.
	var detailView popupViewState
	detailView.OpenDetail("codex", "codex-main")
	detailState := buildMacPopoverState(snaps, detailView, hist, 30, 15, now, now, "v0.6.2", "/Applications/AgentQuota.app", "/tmp/cfg", "")
	if detailState.View != "detail" || detailState.Detail == nil {
		t.Fatalf("expected detail view, got %+v", detailState)
	}
	if detailState.Detail.Sparkline == nil || !detailState.Detail.Sparkline.HasChart || len(detailState.Detail.Sparkline.Points) < 2 {
		t.Fatalf("expected 24h sparkline chart, got %+v", detailState.Detail.Sparkline)
	}

	// Ensure clean JSON round-trip.
	raw, err := json.Marshal(detailState)
	if err != nil || len(raw) == 0 {
		t.Fatalf("json marshal failed: %v", err)
	}
}
