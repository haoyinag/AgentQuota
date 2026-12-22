package tray

import (
	"strings"
	"testing"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

func TestBuildMenuEntries_FormatsPercentCurrencyAndErrors(t *testing.T) {
	now := time.Date(2026, 12, 22, 16, 0, 0, 0, time.UTC)
	reset := now.Add(2*time.Hour + 15*time.Minute)

	snaps := []model.Snapshot{
		{
			ProviderID:   "antigravity",
			ProviderName: "Google Antigravity",
			Groups: []model.Group{
				{
					ID:        "gemini",
					Name:      "Gemini Models",
					ShortName: "AGY Gem",
					Buckets: []model.Bucket{
						{Window: model.Window5H, Kind: model.MetricPercent, RemainingPercent: 68, ResetAt: &reset},
					},
				},
			},
		},
		{
			ProviderID:   "deepseek",
			ProviderName: "DeepSeek",
			Err:          "connection timeout",
		},
	}

	entries := BuildMenuEntries(snaps, 50, 20, now)
	if len(entries) < 3 {
		t.Fatalf("expected at least 3 entries (quota + sep + err), got %d: %+v", len(entries), entries)
	}
	if !strings.Contains(entries[0].Title, "🟢") || !strings.Contains(entries[0].Title, "68%") || !strings.Contains(entries[0].Title, "2h15m") {
		t.Fatalf("unexpected quota menu entry: %q", entries[0].Title)
	}
	if !entries[1].IsSeparator {
		t.Fatalf("expected separator before errors, got %+v", entries[1])
	}
	if !strings.Contains(entries[2].Title, "DeepSeek") || !strings.Contains(entries[2].Title, "connection timeout") {
		t.Fatalf("unexpected error menu entry: %q", entries[2].Title)
	}
}
