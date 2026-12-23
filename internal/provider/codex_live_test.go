package provider

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

func TestParseCodexAppServerRateLimits(t *testing.T) {
	now := time.Unix(1798025000, 0).UTC()

	// Non-matching notification or id=1 line should be ignored (matched=false).
	if _, matched, err := ParseCodexAppServerRateLimits([]byte(`{"id":1,"result":{"userAgent":"test"}}`), now); matched || err != nil {
		t.Fatalf("expected id=1 to be ignored, got matched=%v err=%v", matched, err)
	}

	// Real account/rateLimits/read payload.
	line := []byte(`{"id":2,"result":{"rateLimits":{"limitId":"codex","primary":{"usedPercent":15,"windowDurationMins":300,"resetsAt":1798031826},"secondary":{"usedPercent":33,"windowDurationMins":10080,"resetsAt":1798419411},"planType":"plus"}}}`)
	snap, matched, err := ParseCodexAppServerRateLimits(line, now)
	if !matched || err != nil {
		t.Fatalf("expected matched=true err=nil, got matched=%v err=%v", matched, err)
	}
	if len(snap.Groups) != 1 || len(snap.Groups[0].Buckets) != 2 {
		t.Fatalf("unexpected groups: %+v", snap.Groups)
	}
	if snap.Groups[0].Buckets[0].RemainingPercent != 85 {
		t.Errorf("expected 5h remaining 85%%, got %.1f", snap.Groups[0].Buckets[0].RemainingPercent)
	}
	if snap.Groups[0].Buckets[1].RemainingPercent != 67 {
		t.Errorf("expected weekly remaining 67%%, got %.1f", snap.Groups[0].Buckets[1].RemainingPercent)
	}
	if snap.Groups[0].Description != "Plan: plus" {
		t.Errorf("expected Plan: plus, got %q", snap.Groups[0].Description)
	}

	// RPC error response.
	if _, matched, err := ParseCodexAppServerRateLimits([]byte(`{"id":2,"error":{"code":-32000,"message":"unauthenticated"}}`), now); !matched || err == nil {
		t.Fatalf("expected matched=true and non-nil error for RPC error")
	}
}

func TestCodexFetch_LiveOverridesStaleLocalJSONL(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1798025000, 0).UTC()
	// Stale local log whose resets_at is in the past (would show 100% if used alone).
	staleLine := `{"timestamp":"2026-12-20T01:00:00Z","type":"event_msg","payload":{"type":"token_count","rate_limits":{"plan_type":"plus","primary":{"used_percent":40,"window_minutes":300,"resets_at":1797700000},"secondary":{"used_percent":50,"window_minutes":10080,"resets_at":1797800000}}}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "old.jsonl"), []byte(staleLine), 0o644); err != nil {
		t.Fatal(err)
	}

	calls := 0
	p := NewCodex(dir, 10)
	p.NowFunc = func() time.Time { return now }
	p.LiveFetcher = func(ctx context.Context, ts time.Time) (model.Snapshot, error) {
		calls++
		snap, _, err := ParseCodexAppServerRateLimits(
			[]byte(`{"id":2,"result":{"rateLimits":{"primary":{"usedPercent":15,"windowDurationMins":300,"resetsAt":1798031826},"secondary":{"usedPercent":33,"windowDurationMins":10080,"resetsAt":1798419411},"planType":"plus"}}}`),
			ts,
		)
		return snap, err
	}

	snap, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if snap.Groups[0].Buckets[0].RemainingPercent != 85 {
		t.Fatalf("expected live 85%% overriding stale local 100%%, got %.1f%%", snap.Groups[0].Buckets[0].RemainingPercent)
	}

	// Second normal fetch within TTL should reuse cached live result without invoking LiveFetcher again.
	if _, err := p.Fetch(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 live call within TTL, got %d", calls)
	}

	// Force refresh (manual click) must bypass TTL.
	if _, err := p.Fetch(WithForceRefresh(context.Background())); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected 2 live calls after WithForceRefresh, got %d", calls)
	}
}

func TestCodexFetch_FallbackMarksStaleLocalLog(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1798025000, 0).UTC()
	staleLine := `{"timestamp":"2026-12-20T01:00:00Z","type":"event_msg","payload":{"type":"token_count","rate_limits":{"plan_type":"plus","primary":{"used_percent":40,"window_minutes":300,"resets_at":1797700000},"secondary":{"used_percent":50,"window_minutes":10080,"resets_at":1797800000}}}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "old.jsonl"), []byte(staleLine), 0o644); err != nil {
		t.Fatal(err)
	}

	p := NewCodex(dir, 10)
	p.NowFunc = func() time.Time { return now }
	p.LiveFetcher = func(ctx context.Context, ts time.Time) (model.Snapshot, error) {
		return model.Snapshot{}, errors.New("offline")
	}

	snap, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("expected fallback to local JSONL, got error: %v", err)
	}
	if !strings.Contains(snap.Groups[0].Description, "本地旧日志") {
		t.Fatalf("expected stale local log annotation, got %q", snap.Groups[0].Description)
	}
}

func TestCodexFetch_LiveWorksWithoutSessionsDir(t *testing.T) {
	now := time.Unix(1798025000, 0).UTC()
	p := NewCodex(filepath.Join(t.TempDir(), "nonexistent"), 10)
	p.NowFunc = func() time.Time { return now }
	p.LiveFetcher = func(ctx context.Context, ts time.Time) (model.Snapshot, error) {
		snap, _, err := ParseCodexAppServerRateLimits(
			[]byte(`{"id":2,"result":{"rateLimits":{"primary":{"usedPercent":15,"windowDurationMins":300,"resetsAt":1798031826},"planType":"plus"}}}`),
			ts,
		)
		return snap, err
	}

	snap, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("expected live fetch to succeed without sessions dir, got: %v", err)
	}
	if snap.Groups[0].Buckets[0].RemainingPercent != 85 {
		t.Fatalf("expected 85%%, got %.1f%%", snap.Groups[0].Buckets[0].RemainingPercent)
	}
}
