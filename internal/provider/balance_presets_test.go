package provider

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/model"
)

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) < 0.001
}

func TestOpenRouterFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"total_credits":25.0,"total_usage":6.75}}`))
	}))
	defer srv.Close()

	p := NewOpenRouter("or-key", srv.URL)
	snap, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b := snap.Groups[0].Buckets[0]
	if b.EffectiveKind() != model.MetricCurrency || b.Currency != "USD" || !almostEqual(b.Balance, 18.25) {
		t.Fatalf("unexpected openrouter bucket: %+v", b)
	}
}

func TestMoonshotFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":true,"data":{"available_balance":42.8}}`))
	}))
	defer srv.Close()

	p := NewMoonshot("ms-key", srv.URL)
	snap, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b := snap.Groups[0].Buckets[0]
	if b.Currency != "CNY" || !almostEqual(b.Balance, 42.8) {
		t.Fatalf("unexpected moonshot bucket: %+v", b)
	}
}

func TestSiliconFlowFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"totalBalance":"19.90","balance":"14.00"}}`))
	}))
	defer srv.Close()

	p := NewSiliconFlow("sf-key", srv.URL)
	snap, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b := snap.Groups[0].Buckets[0]
	if b.Currency != "CNY" || !almostEqual(b.Balance, 19.90) {
		t.Fatalf("unexpected siliconflow bucket: %+v", b)
	}
}

func TestOneAPIFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/dashboard/billing/subscription":
			_, _ = w.Write([]byte(`{"hard_limit_usd":50.0}`))
		case "/v1/dashboard/billing/usage":
			_, _ = w.Write([]byte(`{"total_usage":1250.0}`)) // $12.50 in cents
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	p := NewOneAPI(srv.URL, "oa-key", "USD")
	snap, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b := snap.Groups[0].Buckets[0]
	if b.Currency != "USD" || !almostEqual(b.Balance, 37.50) {
		t.Fatalf("unexpected oneapi bucket: %+v", b)
	}
}

func TestNewBalanceAccountDisambiguation(t *testing.T) {
	ds := NewBalanceAccount(config.BalanceAccountConfig{
		Provider: "deepseek",
		Label:    "公司",
		APIKey:   "sk-company-1234",
	})
	if ds == nil || ds.ID() != "deepseek:公司" {
		t.Fatalf("unexpected labeled deepseek provider: %v", ds)
	}

	dsFallback := NewBalanceAccount(config.BalanceAccountConfig{
		Provider: "deepseek",
		APIKey:   "sk-personal-9f2a",
	})
	if dsFallback == nil || dsFallback.ID() != "deepseek:9f2a" {
		t.Fatalf("unexpected fallback deepseek provider ID: %v", dsFallback)
	}

	oa := NewBalanceAccount(config.BalanceAccountConfig{
		Provider: "oneapi",
		APIKey:   "sk-oa-8888",
		Endpoint: "https://relay.example.com/prefix?token=secret",
	})
	if oa == nil || oa.ID() != "oneapi:relay-example-com" {
		t.Fatalf("unexpected oneapi host fallback ID: %v", oa)
	}
	if hint := sanitizeSourceHint("https://relay.example.com/prefix?token=secret"); hint != "https://relay.example.com" {
		t.Fatalf("expected sanitized hint without path/query, got %q", hint)
	}

	disabled := false
	if p := NewBalanceAccount(config.BalanceAccountConfig{
		Provider: "deepseek",
		APIKey:   "sk-disabled",
		Enabled:  &disabled,
	}); p != nil {
		t.Fatalf("disabled account should return nil")
	}
}
