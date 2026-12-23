package provider

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

func TestParseAntigravityJSON(t *testing.T) {
	raw := []byte(`{
		"status": "SUCCESS",
		"command": {
			"name": "usage",
			"data": {
				"groups": [
					{
						"name": "Gemini Models",
						"buckets": [
							{"window": "weekly", "remaining_fraction": 0.8488, "reset_time": "2026-12-21T03:04:23Z"},
							{"window": "5h", "remaining_fraction": 0.9237, "reset_time": "2026-12-17T14:08:55Z"}
						]
					},
					{
						"name": "Claude and GPT models",
						"buckets": [
							{"window": "weekly", "remaining_fraction": 0.3571, "reset_time": "2026-12-21T07:13:08Z"},
							{"window": "5h", "remaining_fraction": 1}
						]
					}
				]
			}
		}
	}`)

	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	snap, err := ParseAntigravityJSON(raw, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snap.Groups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(snap.Groups))
	}
	if snap.Groups[0].ShortName != "AGY Gem" {
		t.Errorf("expected AGY Gem, got %s", snap.Groups[0].ShortName)
	}
	if snap.Groups[0].Buckets[0].Window != model.Window5H {
		t.Errorf("expected 5h bucket first, got %s", snap.Groups[0].Buckets[0].Window)
	}
	if snap.Groups[1].ShortName != "AGY 3P" {
		t.Errorf("expected AGY 3P, got %s", snap.Groups[1].ShortName)
	}
	if snap.Groups[1].Buckets[0].ResetAt != nil {
		t.Errorf("expected nil ResetAt for full 3p-5h bucket")
	}
}

func TestAntigravityRetry(t *testing.T) {
	calls := 0
	p := NewAntigravity("agy", 5*time.Second, 1)
	p.ExecFunc = func(ctx context.Context, cmd string, args ...string) ([]byte, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("EOF")
		}
		return []byte(`{"status":"SUCCESS","command":{"data":{"groups":[{"name":"Gemini Models","buckets":[{"window":"5h","remaining_fraction":0.8}]}]}}}`), nil
	}

	snap, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected 2 calls, got %d", calls)
	}
	if len(snap.Groups) != 1 || snap.Groups[0].Buckets[0].RemainingPercent != 80 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
}

func TestCodexFetchAndResetHandling(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "2026", "12", "17")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	now := time.Unix(1797500000, 0).UTC()
	// Primary resets in the past -> should clamp to 100%.
	// Secondary resets in the future -> 100 - 40 = 60%.
	content := `{"type":"event_msg","payload":{"type":"other"}}` + "\n" +
		`{"type":"event_msg","payload":{"type":"token_count","rate_limits":{"plan_type":"plus","primary":{"used_percent":35.0,"window_minutes":300,"resets_at":1797490000},"secondary":{"used_percent":40.0,"window_minutes":10080,"resets_at":1797985832}}}}` + "\n"

	file := filepath.Join(sub, "session.jsonl")
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	p := NewCodex(dir, 10)
	p.DisableLiveFetch = true
	p.NowFunc = func() time.Time { return now }

	snap, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snap.Groups) != 1 || len(snap.Groups[0].Buckets) != 2 {
		t.Fatalf("unexpected groups: %+v", snap.Groups)
	}
	if snap.Groups[0].Buckets[0].RemainingPercent != 100 {
		t.Errorf("expected expired primary to reset to 100%%, got %.1f", snap.Groups[0].Buckets[0].RemainingPercent)
	}
	if snap.Groups[0].Buckets[1].RemainingPercent != 60 {
		t.Errorf("expected secondary to be 60%%, got %.1f", snap.Groups[0].Buckets[1].RemainingPercent)
	}
}
