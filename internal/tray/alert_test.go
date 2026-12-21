package tray

import (
	"strings"
	"testing"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

func TestAlertTrackerCooldownAndHysteresis(t *testing.T) {
	tracker := NewAlertTracker()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	reset1 := now.Add(2 * time.Hour)
	reset2 := now.Add(7 * time.Hour)

	makePct := func(pct float64, reset *time.Time) []model.Snapshot {
		return []model.Snapshot{{
			ProviderID:   "codex",
			ProviderName: "VS Code Codex",
			FetchedAt:    now,
			Groups: []model.Group{{
				ID:   "codex",
				Name: "VS Code Codex",
				Buckets: []model.Bucket{{
					Window:           model.Window5H,
					Kind:             model.MetricPercent,
					Label:            "5h",
					RemainingPercent: pct,
					ResetAt:          reset,
				}},
			}},
		}}
	}

	// Healthy -> no alert.
	if ev := tracker.Evaluate(makePct(50, &reset1), 20); ev != nil {
		t.Fatalf("unexpected alert for healthy quota: %+v", ev)
	}
	// First drop below 20% -> triggers once.
	ev := tracker.Evaluate(makePct(15, &reset1), 20)
	if ev == nil || !strings.Contains(ev.Message, "15%") {
		t.Fatalf("expected critical alert, got %+v", ev)
	}
	// Staying below 20% in same reset window -> suppressed.
	if ev := tracker.Evaluate(makePct(10, &reset1), 20); ev != nil {
		t.Fatalf("expected duplicate alert suppressed, got %+v", ev)
	}
	// Small bounce to 22% (within 5% hysteresis) then drop -> still suppressed.
	if ev := tracker.Evaluate(makePct(22, &reset1), 20); ev != nil {
		t.Fatalf("unexpected alert at 22%%: %+v", ev)
	}
	if ev := tracker.Evaluate(makePct(18, &reset1), 20); ev != nil {
		t.Fatalf("expected hysteresis suppression, got %+v", ev)
	}
	// New reset window -> triggers again when dropping below 20%.
	if ev := tracker.Evaluate(makePct(12, &reset2), 20); ev == nil {
		t.Fatalf("expected alert in new reset window")
	}
}

func TestAlertTrackerBalanceDepletion(t *testing.T) {
	tracker := NewAlertTracker()
	now := time.Now()
	makeBal := func(val float64) []model.Snapshot {
		return []model.Snapshot{{
			ProviderID:   "deepseek",
			ProviderName: "DeepSeek",
			FetchedAt:    now,
			Groups: []model.Group{{
				ID:   "deepseek",
				Name: "DeepSeek",
				Buckets: []model.Bucket{{
					Window:   model.WindowBalance,
					Kind:     model.MetricCurrency,
					Label:    "余额",
					Balance:  val,
					Currency: "CNY",
				}},
			}},
		}}
	}

	if ev := tracker.Evaluate(makeBal(0), 20); ev == nil || !strings.Contains(ev.Message, "余额已耗尽") {
		t.Fatalf("expected zero balance alert, got %+v", ev)
	}
	if ev := tracker.Evaluate(makeBal(0), 20); ev != nil {
		t.Fatalf("expected repeat zero balance alert suppressed")
	}
	// Top-up clears cooldown; next depletion alerts again.
	if ev := tracker.Evaluate(makeBal(50), 20); ev != nil {
		t.Fatalf("unexpected alert after top-up")
	}
	if ev := tracker.Evaluate(makeBal(0), 20); ev == nil {
		t.Fatalf("expected alert after balance depleted again")
	}
}
