package tray

import (
	"testing"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

func makePercentSnap(id, pType string, pct float64, lastAct time.Time) model.Snapshot {
	return model.Snapshot{
		ProviderID:     id,
		ProviderName:   id,
		ProviderType:   pType,
		LastActivityAt: lastAct,
		Groups: []model.Group{
			{
				ID: id,
				Buckets: []model.Bucket{
					{Window: model.Window5H, Kind: model.MetricPercent, RemainingPercent: pct},
				},
			},
		},
	}
}

func TestActivityTracker_ActiveBindingViaDelta(t *testing.T) {
	tr := NewActivityTracker()
	t0 := time.Date(2026, 12, 21, 17, 0, 0, 0, time.UTC)

	// Initial snapshot: neither has recent activity, should cycle.
	s0 := []model.Snapshot{
		makePercentSnap("antigravity", "antigravity", 80, time.Time{}),
		makePercentSnap("codex", "codex", 70, time.Time{}),
	}
	tr.Update(s0, t0)

	got0 := tr.SelectTarget(s0, 50, 20, "active", t0, 0)
	got1 := tr.SelectTarget(s0, 50, 20, "active", t0, 1)
	if got0.ProviderID != "antigravity" || got1.ProviderID != "codex" {
		t.Fatalf("expected idle cycle antigravity -> codex, got %q -> %q", got0.ProviderID, got1.ProviderID)
	}

	// Codex drops from 70% to 65% at t0+1m -> codex becomes active and pinned.
	t1 := t0.Add(time.Minute)
	s1 := []model.Snapshot{
		makePercentSnap("antigravity", "antigravity", 80, time.Time{}),
		makePercentSnap("codex", "codex", 65, time.Time{}),
	}
	tr.Update(s1, t1)

	for cycle := 0; cycle < 3; cycle++ {
		got := tr.SelectTarget(s1, 50, 20, "active", t1.Add(time.Minute), cycle)
		if got.ProviderID != "codex" || !got.Active || got.Badge != 'C' || got.Percent != 65 {
			t.Fatalf("cycle %d: expected active codex 65%%, got %+v", cycle, got)
		}
	}

	// After 20 minutes (> 15m window), active binding expires and returns to cycle.
	tLater := t1.Add(20 * time.Minute)
	gotAfter := tr.SelectTarget(s1, 50, 20, "active", tLater, 0)
	if gotAfter.ProviderID != "antigravity" || gotAfter.Active {
		t.Fatalf("expected expired active binding to cycle back to antigravity, got %+v", gotAfter)
	}
}

func TestActivityTracker_ActiveOverridesStaleCritical(t *testing.T) {
	tr := NewActivityTracker()
	t0 := time.Date(2026, 12, 21, 17, 0, 0, 0, time.UTC)

	snaps := []model.Snapshot{
		makePercentSnap("antigravity", "antigravity", 12, time.Time{}), // Idle critical
		makePercentSnap("codex", "codex", 80, t0),                       // Active right now
	}
	tr.Update(snaps, t0)

	// Active agent should stay bound rather than being permanently frozen on an idle 0%/12% agent.
	got := tr.SelectTarget(snaps, 50, 20, "active", t0, 1)
	if got.ProviderID != "codex" || !got.Active {
		t.Fatalf("expected active codex to be shown, got %+v", got)
	}

	// In cycle mode, both providers rotate smoothly.
	c0 := tr.SelectTarget(snaps, 50, 20, "cycle", t0, 0)
	c1 := tr.SelectTarget(snaps, 50, 20, "cycle", t0, 1)
	if c0.ProviderID != "antigravity" || c1.ProviderID != "codex" {
		t.Fatalf("expected cycle antigravity -> codex, got %q -> %q", c0.ProviderID, c1.ProviderID)
	}
}

func TestActivityTracker_WorstModeAndZeroBalance(t *testing.T) {
	tr := NewActivityTracker()
	t0 := time.Date(2026, 12, 21, 17, 0, 0, 0, time.UTC)

	snaps := []model.Snapshot{
		makePercentSnap("antigravity", "antigravity", 85, t0),
		{
			ProviderID:   "deepseek",
			ProviderName: "DeepSeek",
			ProviderType: "deepseek",
			Groups: []model.Group{
				{
					ID: "deepseek",
					Buckets: []model.Bucket{
						{Window: model.WindowBalance, Kind: model.MetricCurrency, Balance: 0, Currency: "CNY"},
					},
				},
			},
		},
	}
	tr.Update(snaps, t0)

	got := tr.SelectTarget(snaps, 50, 20, "worst", t0, 0)
	if got.ProviderID != "deepseek" || got.Status != model.StatusCrit || got.Percent != 0 || got.Badge != 'D' {
		t.Fatalf("expected depleted deepseek crit 0%%, got %+v", got)
	}
}
