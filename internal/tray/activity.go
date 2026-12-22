package tray

import (
	"math"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/haoyinag/agent-quota/internal/model"
)

const defaultActiveWindow = 15 * time.Minute

// IconTarget describes the single agent quota currently represented by the dynamic tray icon.
type IconTarget struct {
	ProviderID string
	Badge      rune
	Percent    float64
	Status     model.Status
	Active     bool
}

type providerMetricState struct {
	hasPercent bool
	minPercent float64
	hasBalance bool
	balance    float64
	tokens     int64
}

// ActivityTracker detects which agent is currently active (via quota consumption deltas
// or provider-reported local event timestamps) and selects the best IconTarget to display.
type ActivityTracker struct {
	mu           sync.RWMutex
	activeWindow time.Duration
	prev         map[string]providerMetricState
	lastActive   map[string]time.Time
}

// NewActivityTracker returns a tracker with the default 15-minute active binding window.
func NewActivityTracker() *ActivityTracker {
	return &ActivityTracker{
		activeWindow: defaultActiveWindow,
		prev:         make(map[string]providerMetricState),
		lastActive:   make(map[string]time.Time),
	}
}

// Reset clears recorded history (used on config reload).
func (t *ActivityTracker) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.prev = make(map[string]providerMetricState)
	t.lastActive = make(map[string]time.Time)
}

// Update ingests the latest snapshots, detecting quota consumption deltas and local activity timestamps.
func (t *ActivityTracker) Update(snapshots []model.Snapshot, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()

	for _, s := range snapshots {
		if len(s.Groups) == 0 {
			continue
		}
		cur := extractMetricState(s)

		if !s.LastActivityAt.IsZero() && s.LastActivityAt.After(t.lastActive[s.ProviderID]) {
			t.lastActive[s.ProviderID] = s.LastActivityAt
		}

		if old, ok := t.prev[s.ProviderID]; ok {
			consumed := false
			if cur.hasPercent && old.hasPercent && cur.minPercent < old.minPercent-0.01 {
				consumed = true
			}
			if cur.hasBalance && old.hasBalance && cur.balance < old.balance-0.0001 {
				consumed = true
			}
			if cur.tokens > old.tokens {
				consumed = true
			}
			if consumed {
				t.lastActive[s.ProviderID] = now
			}
		}
		t.prev[s.ProviderID] = cur
	}
}

// SelectTarget picks which agent quota should be rendered in the tray icon right now.
// Modes:
//   - "active" (default): most recently active within activeWindow -> gentle cycle across all valid agents
//   - "cycle": always cycle across all valid agents
//   - "worst": always show the most severe / lowest-percentage agent
func (t *ActivityTracker) SelectTarget(
	snapshots []model.Snapshot,
	warnThreshold, critThreshold float64,
	mode string,
	now time.Time,
	cycleIndex int,
) IconTarget {
	candidates := buildIconCandidates(snapshots, warnThreshold, critThreshold)
	if len(candidates) == 0 {
		return IconTarget{Status: model.StatusUnknown, Percent: 0}
	}

	// Worst mode: always pick highest severity, lowest percentage.
	if mode == "worst" {
		return pickMostSevere(candidates)
	}

	if mode != "cycle" {
		t.mu.RLock()
		window := t.activeWindow
		var bestIdx = -1
		var bestTS time.Time
		for i, c := range candidates {
			ts, ok := t.lastActive[c.ProviderID]
			if !ok || ts.IsZero() {
				continue
			}
			if now.Sub(ts) <= window && (bestIdx == -1 || ts.After(bestTS)) {
				bestIdx = i
				bestTS = ts
			}
		}
		t.mu.RUnlock()

		if bestIdx >= 0 {
			res := candidates[bestIdx]
			res.Active = true
			return res
		}
	}

	if cycleIndex < 0 {
		cycleIndex = 0
	}
	return candidates[cycleIndex%len(candidates)]
}

func extractMetricState(s model.Snapshot) providerMetricState {
	st := providerMetricState{minPercent: math.MaxFloat64}
	for _, g := range s.Groups {
		for _, b := range g.Buckets {
			switch b.EffectiveKind() {
			case model.MetricPercent:
				if !st.hasPercent || b.RemainingPercent < st.minPercent {
					st.minPercent = b.RemainingPercent
					st.hasPercent = true
				}
			case model.MetricCurrency:
				if b.Window == model.WindowBalance {
					st.balance = b.Balance
					st.hasBalance = true
				}
			case model.MetricTokens:
				if b.TokenCount > st.tokens {
					st.tokens = b.TokenCount
				}
			}
		}
	}
	if !st.hasPercent {
		st.minPercent = 0
	}
	return st
}

func buildIconCandidates(snapshots []model.Snapshot, warnThreshold, critThreshold float64) []IconTarget {
	var out []IconTarget
	for _, s := range snapshots {
		if len(s.Groups) == 0 {
			continue
		}
		pct, status, ok := summarizeSnapshotForIcon(s, warnThreshold, critThreshold)
		if !ok {
			continue
		}
		out = append(out, IconTarget{
			ProviderID: s.ProviderID,
			Badge:      providerBadgeRune(s),
			Percent:    pct,
			Status:     status,
		})
	}
	return out
}

func summarizeSnapshotForIcon(s model.Snapshot, warnThreshold, critThreshold float64) (float64, model.Status, bool) {
	hasPercent := false
	min5h := math.MaxFloat64
	has5h := false
	minAny := math.MaxFloat64

	hasBalance := false
	balanceDepleted := false
	hasTokens := false

	for _, g := range s.Groups {
		for _, b := range g.Buckets {
			switch b.EffectiveKind() {
			case model.MetricPercent:
				v := clampPercent(b.RemainingPercent)
				if !hasPercent || v < minAny {
					minAny = v
					hasPercent = true
				}
				if b.Window == model.Window5H && (!has5h || v < min5h) {
					min5h = v
					has5h = true
				}
			case model.MetricCurrency:
				if b.Window == model.WindowBalance {
					hasBalance = true
					if b.Balance <= 0 {
						balanceDepleted = true
					}
				}
			case model.MetricTokens:
				hasTokens = true
			}
		}
	}

	if balanceDepleted {
		return 0, model.StatusCrit, true
	}
	if hasPercent {
		// Prefer the lowest overall percentage if it's below warn, otherwise show 5h window when available.
		val := minAny
		if has5h && minAny >= warnThreshold {
			val = min5h
		}
		st := model.StatusOK
		if val < critThreshold {
			st = model.StatusCrit
		} else if val < warnThreshold {
			st = model.StatusWarn
		}
		return val, st, true
	}
	if hasBalance {
		// Positive currency balance without a fixed cap: show a healthy 65% level.
		return 65, model.StatusOK, true
	}
	if hasTokens {
		// Token-counter-only local provider (e.g. Claude Code): show a steady 65% level.
		return 65, model.StatusOK, true
	}
	return 0, model.StatusUnknown, false
}

func providerBadgeRune(s model.Snapshot) rune {
	key := strings.ToLower(strings.TrimSpace(s.ProviderType))
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(s.ProviderID))
	}
	switch {
	case strings.Contains(key, "antigravity") || strings.Contains(key, "agy"):
		return 'A'
	case strings.Contains(key, "codex"):
		return 'C'
	case strings.Contains(key, "claude"):
		return 'L'
	case strings.Contains(key, "deepseek"):
		return 'D'
	case strings.Contains(key, "openrouter"):
		return 'R'
	case strings.Contains(key, "moonshot") || strings.Contains(key, "kimi"):
		return 'K'
	case strings.Contains(key, "silicon"):
		return 'S'
	case strings.Contains(key, "oneapi"):
		return '1'
	}
	for _, r := range s.ProviderName {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToUpper(r)
		}
	}
	for _, r := range s.ProviderID {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToUpper(r)
		}
	}
	return 0
}

func pickMostSevere(candidates []IconTarget) IconTarget {
	best := candidates[0]
	for _, c := range candidates[1:] {
		if c.Status > best.Status || (c.Status == best.Status && c.Percent < best.Percent) {
			best = c
		}
	}
	return best
}

func clampPercent(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
