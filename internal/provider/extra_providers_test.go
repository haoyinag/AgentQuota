package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

func TestClaudeCodeFetch(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "my-app")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	// Line 1: within 5h (1500 tokens)
	// Line 2: 2 days ago (3000 tokens -> counted in 7d only)
	// Line 3: 10 days ago (ignored)
	content := `{"timestamp":"2026-12-17T10:30:00Z","message":{"usage":{"input_tokens":1000,"output_tokens":500}}}` + "\n" +
		`{"timestamp":"2026-12-15T10:00:00Z","message":{"usage":{"input_tokens":2000,"output_tokens":1000}}}` + "\n" +
		`{"timestamp":"2026-12-01T10:00:00Z","message":{"usage":{"input_tokens":9999,"output_tokens":9999}}}` + "\n"

	file := filepath.Join(proj, "session.jsonl")
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	p := NewClaudeCode(dir, 10)
	p.NowFunc = func() time.Time { return now }

	if !p.Available() {
		t.Fatalf("expected ClaudeCodeProvider to be available")
	}
	snap, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snap.Groups) != 1 || len(snap.Groups[0].Buckets) != 2 {
		t.Fatalf("unexpected groups: %+v", snap.Groups)
	}
	if snap.Groups[0].Buckets[0].TokenCount != 1500 {
		t.Errorf("expected 5h tokens=1500, got %d", snap.Groups[0].Buckets[0].TokenCount)
	}
	if snap.Groups[0].Buckets[1].TokenCount != 4500 {
		t.Errorf("expected 7d tokens=4500, got %d", snap.Groups[0].Buckets[1].TokenCount)
	}
}

func TestDeepSeekFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"is_available":true,"balance_infos":[{"currency":"CNY","total_balance":"12.50"}]}`))
	}))
	defer srv.Close()

	p := NewDeepSeek("test-key", srv.URL)
	if !p.Available() {
		t.Fatalf("expected DeepSeekProvider to be available")
	}
	snap, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snap.Groups) != 1 || len(snap.Groups[0].Buckets) != 1 {
		t.Fatalf("unexpected groups: %+v", snap.Groups)
	}
	b := snap.Groups[0].Buckets[0]
	if b.EffectiveKind() != model.MetricCurrency || b.Currency != "CNY" || b.Balance != 12.50 {
		t.Errorf("unexpected balance bucket: %+v", b)
	}
}
