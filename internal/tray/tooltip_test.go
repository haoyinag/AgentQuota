package tray

import (
	"strings"
	"testing"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

func TestFormatTooltipWithin127Limit(t *testing.T) {
	snaps := []model.Snapshot{
		{
			ProviderID:   "antigravity",
			ProviderName: "Google Antigravity",
			Groups: []model.Group{
				{
					ShortName: "AGY Gem",
					Buckets: []model.Bucket{
						{Window: model.Window5H, RemainingPercent: 80},
						{Window: model.WindowWeekly, RemainingPercent: 87},
					},
				},
				{
					ShortName: "AGY 3P",
					Buckets: []model.Bucket{
						{Window: model.Window5H, RemainingPercent: 100},
						{Window: model.WindowWeekly, RemainingPercent: 36},
					},
				},
			},
		},
		{
			ProviderID:   "codex",
			ProviderName: "VS Code Codex",
			Groups: []model.Group{
				{
					ShortName: "Codex",
					Buckets: []model.Bucket{
						{Window: model.Window5H, RemainingPercent: 91},
						{Window: model.WindowWeekly, RemainingPercent: 65},
					},
				},
			},
		},
	}

	ts := time.Date(2026, 12, 17, 17, 20, 12, 0, time.Local)
	got := FormatTooltip(snaps, ts)
	if utf16Len(got) > MaxTooltipUTF16 {
		t.Fatalf("tooltip exceeds 127 UTF-16 units: len=%d, text=%q", utf16Len(got), got)
	}
	for _, want := range []string{"AGY Gem: 80%(5h) 87%(w)", "AGY 3P: 100%(5h) 36%(w)", "Codex: 91%(5h) 65%(w)", "更新: 17:20:12"} {
		if !strings.Contains(got, want) {
			t.Errorf("expected tooltip to contain %q, got:\n%s", want, got)
		}
	}
}
