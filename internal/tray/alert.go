package tray

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/haoyinag/agent-quota/internal/model"
)

// AlertEvent represents a coalesced user-facing low-quota notification.
type AlertEvent struct {
	Title   string
	Message string
}

type alertRecord struct {
	active   bool
	resetKey string
}

// AlertTracker fires low-quota notifications at most once per reset window / depletion cycle
// with hysteresis to prevent notification spam.
type AlertTracker struct {
	mu      sync.Mutex
	records map[string]alertRecord
}

func NewAlertTracker() *AlertTracker {
	return &AlertTracker{
		records: make(map[string]alertRecord),
	}
}

// Reset clears cooldown state (e.g. after reloading configuration).
func (t *AlertTracker) Reset() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.records = make(map[string]alertRecord)
	t.mu.Unlock()
}

// Evaluate inspects snapshots and returns a single coalesced AlertEvent if one or more
// items newly crossed into critical low-quota or zero-balance state.
func (t *AlertTracker) Evaluate(snaps []model.Snapshot, critThreshold float64) *AlertEvent {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	var triggered []string
	for _, s := range snaps {
		if s.Stale || s.FetchedAt.IsZero() {
			continue
		}
		for _, g := range s.Groups {
			heading := formatGroupHeadingWithContext(snaps, s, g)
			for _, b := range g.Buckets {
				key := s.ProviderID + "\x00" + g.ID + "\x00" + string(b.Window)
				rec := t.records[key]

				switch b.EffectiveKind() {
				case model.MetricCurrency:
					if b.Window != model.WindowBalance {
						continue
					}
					if b.Balance <= 0 {
						if !rec.active {
							t.records[key] = alertRecord{active: true, resetKey: "depleted"}
							triggered = append(triggered, fmt.Sprintf("%s 余额已耗尽 (%s)", heading, formatCurrency(b.Currency, b.Balance)))
						}
					} else if rec.active {
						delete(t.records, key)
					}

				case model.MetricPercent:
					resetKey := ""
					if b.ResetAt != nil {
						// Round to 5 minutes to ignore minor clock/parse jitter.
						resetKey = fmt.Sprintf("%d", b.ResetAt.Unix()/300)
					}
					pct := model.ClampPercent(b.RemainingPercent)
					if pct < critThreshold {
						if !rec.active || (resetKey != "" && rec.resetKey != resetKey) {
							t.records[key] = alertRecord{active: true, resetKey: resetKey}
							lbl := b.Label
							if lbl == "" {
								lbl = string(b.Window)
							}
							triggered = append(triggered, fmt.Sprintf("%s (%s) 仅剩 %.0f%%", heading, lbl, math.Round(pct)))
						}
					} else if rec.active && (pct >= critThreshold+5 || (resetKey != "" && rec.resetKey != resetKey)) {
						delete(t.records, key)
					}
				}
			}
		}
	}

	if len(triggered) == 0 {
		return nil
	}
	return &AlertEvent{
		Title:   "Agent Quota 低余量提醒",
		Message: strings.Join(triggered, "\n"),
	}
}
