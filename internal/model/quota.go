package model

import (
	"math"
	"time"
)

// WindowType identifies the quota rolling window or metric kind.
type WindowType string

const (
	Window5H      WindowType = "5h"
	WindowWeekly  WindowType = "weekly"
	WindowBalance WindowType = "balance"
	WindowUsed    WindowType = "used"
	WindowTokens  WindowType = "tokens"
)

// MetricKind distinguishes percentage quotas from currency balances and raw token counts.
type MetricKind string

const (
	MetricPercent  MetricKind = "percent"  // Default: RemainingPercent (0..100)
	MetricCurrency MetricKind = "currency" // Balance + Currency (e.g. CNY, USD)
	MetricTokens   MetricKind = "tokens"   // TokenCount (e.g. local Claude Code usage)
)

// Status represents the health/quota level for tray icon coloring.
type Status int

const (
	StatusUnknown Status = iota // Gray: no valid data or error
	StatusOK                    // Green: >= warn threshold (default 50%)
	StatusWarn                  // Yellow: >= crit threshold and < warn threshold (default 20%..49%)
	StatusCrit                  // Red: < crit threshold (default <20%) or zero balance
)

// Bucket represents a single quota window, currency balance, or token counter.
type Bucket struct {
	Window           WindowType `json:"window"`
	Kind             MetricKind `json:"kind,omitempty"`
	Label            string     `json:"label,omitempty"`
	RemainingPercent float64    `json:"remaining_percent,omitempty"` // 0..100 when Kind == "" or MetricPercent
	Balance          float64    `json:"balance,omitempty"`           // Used when Kind == MetricCurrency
	Currency         string     `json:"currency,omitempty"`          // e.g. "CNY", "USD"
	TokenCount       int64      `json:"token_count,omitempty"`       // Used when Kind == MetricTokens
	ResetAt          *time.Time `json:"reset_at,omitempty"`
}

// EffectiveKind returns MetricPercent when Kind is empty.
func (b Bucket) EffectiveKind() MetricKind {
	if b.Kind == "" {
		return MetricPercent
	}
	return b.Kind
}

// Group represents a logical model group inside a provider (e.g., "AGY Gem", "Codex", "DeepSeek").
type Group struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`       // Full display name
	ShortName   string   `json:"short_name"` // Compact name for 127-char tooltip
	Description string   `json:"description,omitempty"`
	Buckets     []Bucket `json:"buckets"`
}

// Snapshot is the latest state collected from a Provider.
type Snapshot struct {
	ProviderID     string    `json:"provider_id"`
	ProviderName   string    `json:"provider_name"`
	ProviderType   string    `json:"provider_type,omitempty"` // Logical platform/vendor type (e.g. "deepseek", "oneapi", "codex")
	SourceTag      string    `json:"source_tag,omitempty"`    // Billing/access badge (e.g. "订阅", "CLI", "API", "中转")
	AccountLabel   string    `json:"account_label,omitempty"` // Disambiguation label (e.g. "公司", "个人", "...8f2a")
	SourceHint     string    `json:"source_hint,omitempty"`   // Sanitized data source hint for detail view (never includes secrets)
	Groups         []Group   `json:"groups"`
	FetchedAt      time.Time `json:"fetched_at"`
	LastActivityAt time.Time `json:"last_activity_at,omitempty"`
	Err            string    `json:"err,omitempty"`
	Stale          bool      `json:"stale"` // True if serving cached data after a fetch error
}

// MinRemaining returns the lowest remaining percentage across all percentage buckets.
// Returns (0, false) if no percentage bucket data is available.
func MinRemaining(snapshots []Snapshot) (float64, bool) {
	minVal := math.MaxFloat64
	found := false
	for _, s := range snapshots {
		for _, g := range s.Groups {
			for _, b := range g.Buckets {
				if b.EffectiveKind() != MetricPercent {
					continue
				}
				if b.RemainingPercent < minVal {
					minVal = b.RemainingPercent
					found = true
				}
			}
		}
	}
	if !found {
		return 0, false
	}
	return minVal, true
}

// ComputeStatus maps snapshots to a tray icon Status using warn/crit thresholds.
func ComputeStatus(snapshots []Snapshot, warnThreshold, critThreshold float64) Status {
	// If any currency balance is depleted (<= 0), treat as critical.
	hasAnyMetric := false
	for _, s := range snapshots {
		for _, g := range s.Groups {
			for _, b := range g.Buckets {
				hasAnyMetric = true
				if b.EffectiveKind() == MetricCurrency && b.Window == WindowBalance && b.Balance <= 0 {
					return StatusCrit
				}
			}
		}
	}

	minVal, ok := MinRemaining(snapshots)
	if !ok {
		if hasAnyMetric {
			return StatusOK
		}
		return StatusUnknown
	}
	if minVal < critThreshold {
		return StatusCrit
	}
	if minVal < warnThreshold {
		return StatusWarn
	}
	return StatusOK
}

// ClampPercent clamps v to [0, 100].
func ClampPercent(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
