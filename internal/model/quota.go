package model

import (
	"math"
	"time"
)

// WindowType identifies the quota rolling window.
type WindowType string

const (
	Window5H     WindowType = "5h"
	WindowWeekly WindowType = "weekly"
)

// Status represents the health/quota level for tray icon coloring.
type Status int

const (
	StatusUnknown Status = iota // Gray: no valid data or error
	StatusOK                    // Green: >= warn threshold (default 50%)
	StatusWarn                  // Yellow: >= crit threshold and < warn threshold (default 20%..49%)
	StatusCrit                  // Red: < crit threshold (default <20%)
)

// Bucket represents a single quota window (e.g., 5h or weekly).
type Bucket struct {
	Window           WindowType `json:"window"`
	RemainingPercent float64    `json:"remaining_percent"` // 0..100
	ResetAt          *time.Time `json:"reset_at,omitempty"`
}

// Group represents a logical model group inside a provider (e.g., "AGY Gem", "AGY 3P", "Codex").
type Group struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`       // Full display name
	ShortName   string   `json:"short_name"` // Compact name for 127-char tooltip
	Description string   `json:"description,omitempty"`
	Buckets     []Bucket `json:"buckets"`
}

// Snapshot is the latest state collected from a Provider.
type Snapshot struct {
	ProviderID   string    `json:"provider_id"`
	ProviderName string    `json:"provider_name"`
	Groups       []Group   `json:"groups"`
	FetchedAt    time.Time `json:"fetched_at"`
	Err          string    `json:"err,omitempty"`
	Stale        bool      `json:"stale"` // True if serving cached data after a fetch error
}

// MinRemaining returns the lowest remaining percentage across all valid snapshots.
// Returns (0, false) if no bucket data is available.
func MinRemaining(snapshots []Snapshot) (float64, bool) {
	minVal := math.MaxFloat64
	found := false
	for _, s := range snapshots {
		for _, g := range s.Groups {
			for _, b := range g.Buckets {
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
	minVal, ok := MinRemaining(snapshots)
	if !ok {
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
