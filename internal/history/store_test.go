package history

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

func TestStoreRecordDedupeAndPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	store := Open(path)

	t0 := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	makeSnap := func(pct float64, ts time.Time) []model.Snapshot {
		return []model.Snapshot{{
			ProviderID: "codex",
			FetchedAt:  ts,
			Groups: []model.Group{{
				ID:   "codex",
				Name: "Codex",
				Buckets: []model.Bucket{{
					Window:           model.Window5H,
					Kind:             model.MetricPercent,
					RemainingPercent: pct,
				}},
			}},
		}}
	}

	store.Record(makeSnap(80, t0), t0)
	// Same value within 15m should be skipped.
	store.Record(makeSnap(80, t0.Add(5*time.Minute)), t0.Add(5*time.Minute))
	// Changed value should be recorded immediately.
	store.Record(makeSnap(70, t0.Add(10*time.Minute)), t0.Add(10*time.Minute))
	// Heartbeat after 15m should be recorded even if unchanged.
	store.Record(makeSnap(70, t0.Add(30*time.Minute)), t0.Add(30*time.Minute))

	got := store.Query("codex", "codex", 24*time.Hour, t0.Add(31*time.Minute))
	if len(got) != 3 {
		t.Fatalf("expected 3 samples, got %d: %+v", len(got), got)
	}

	// Re-open from disk and confirm persistence.
	reopened := Open(path)
	got2 := reopened.Query("codex", "codex", 24*time.Hour, t0.Add(31*time.Minute))
	if len(got2) != 3 {
		t.Fatalf("expected 3 persisted samples, got %d", len(got2))
	}
}

func TestAnalyzeBurnRateAndResetJump(t *testing.T) {
	t0 := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

	// Fewer than 2 samples should not render chart.
	empty := Analyze([]Sample{{TS: t0.Unix(), Kind: model.MetricPercent, Value: 90}}, t0)
	if empty.HasChart {
		t.Fatalf("expected HasChart=false for <2 samples")
	}

	// Includes a reset jump (20 -> 100) followed by 20%/hr burn (100 -> 80 over 1h).
	samples := []Sample{
		{TS: t0.Unix(), Kind: model.MetricPercent, Value: 20},
		{TS: t0.Add(30 * time.Minute).Unix(), Kind: model.MetricPercent, Value: 100},
		{TS: t0.Add(90 * time.Minute).Unix(), Kind: model.MetricPercent, Value: 80},
	}
	res := Analyze(samples, t0.Add(90*time.Minute))
	if !res.HasChart || res.ETA == nil {
		t.Fatalf("expected chart and ETA, got %+v", res)
	}
	// Remaining 80% at 20%/hr -> ~4h.
	if *res.ETA < 3*time.Hour+50*time.Minute || *res.ETA > 4*time.Hour+10*time.Minute {
		t.Fatalf("unexpected ETA after reset jump: %v", *res.ETA)
	}
	if !strings.Contains(res.SummaryText, "20.0%") || !strings.Contains(res.SummaryText, "~4h") {
		t.Fatalf("unexpected summary text: %q", res.SummaryText)
	}
}
