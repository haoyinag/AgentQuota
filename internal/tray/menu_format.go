package tray

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

// MenuEntry represents a single display row in a native menu-bar dropdown (e.g. macOS NSMenu).
type MenuEntry struct {
	Title       string
	IsSeparator bool
	IsHeader    bool
}

// BuildMenuEntries formats current snapshots into concise, glanceable menu rows for native menu bars.
func BuildMenuEntries(snapshots []model.Snapshot, warnThreshold, critThreshold float64, now time.Time) []MenuEntry {
	var out []MenuEntry
	hasAny := false

	for _, s := range snapshots {
		if len(s.Groups) == 0 {
			continue
		}
		for _, g := range s.Groups {
			hasAny = true
			heading := formatGroupHeadingWithContext(snapshots, s, g)
			summary := formatCompactBuckets(g.Buckets, now)
			icon := statusGlyph(groupStatus(g, warnThreshold, critThreshold))
			title := fmt.Sprintf("%s  %s — %s", icon, heading, summary)
			if s.Stale {
				title += " (缓存)"
			}
			out = append(out, MenuEntry{Title: title})
		}
	}

	if !hasAny {
		out = append(out, MenuEntry{Title: "⚪  暂未检测到活跃 AI 配额数据源", IsHeader: true})
	}

	var errLines []string
	for _, s := range snapshots {
		if s.Err != "" {
			name := s.ProviderName
			if name == "" {
				name = s.ProviderID
			}
			errMsg := strings.TrimSpace(s.Err)
			if len(errMsg) > 72 {
				errMsg = errMsg[:72] + "..."
			}
			errLines = append(errLines, fmt.Sprintf("⚠  %s: %s", name, errMsg))
		}
	}
	if len(errLines) > 0 {
		out = append(out, MenuEntry{IsSeparator: true})
		for _, line := range errLines {
			out = append(out, MenuEntry{Title: line, IsHeader: true})
		}
	}

	return out
}

func groupStatus(g model.Group, warnThreshold, critThreshold float64) model.Status {
	minPct := math.MaxFloat64
	hasPct := false
	hasAny := false
	for _, b := range g.Buckets {
		hasAny = true
		switch b.EffectiveKind() {
		case model.MetricCurrency:
			if b.Window == model.WindowBalance && b.Balance <= 0 {
				return model.StatusCrit
			}
		case model.MetricPercent:
			hasPct = true
			if b.RemainingPercent < minPct {
				minPct = b.RemainingPercent
			}
		}
	}
	if !hasAny {
		return model.StatusUnknown
	}
	if !hasPct {
		return model.StatusOK
	}
	if minPct < critThreshold {
		return model.StatusCrit
	}
	if minPct < warnThreshold {
		return model.StatusWarn
	}
	return model.StatusOK
}

func statusGlyph(st model.Status) string {
	switch st {
	case model.StatusOK:
		return "🟢"
	case model.StatusWarn:
		return "🟡"
	case model.StatusCrit:
		return "🔴"
	default:
		return "⚪"
	}
}

func formatCompactBuckets(buckets []model.Bucket, now time.Time) string {
	parts := make([]string, 0, len(buckets))
	for _, b := range buckets {
		switch b.EffectiveKind() {
		case model.MetricCurrency:
			lbl := b.Label
			if lbl == "" {
				lbl = string(b.Window)
			}
			parts = append(parts, fmt.Sprintf("%s %s%.2f", lbl, currencySymbol(b.Currency), b.Balance))
		case model.MetricTokens:
			lbl := b.Label
			if lbl == "" {
				lbl = string(b.Window)
			}
			parts = append(parts, fmt.Sprintf("%s %s", lbl, formatTokensShort(b.TokenCount)))
		default:
			lbl := b.Label
			if lbl == "" {
				lbl = string(b.Window)
			}
			seg := fmt.Sprintf("%s %.0f%%", lbl, clampPercent(b.RemainingPercent))
			if b.ResetAt != nil && b.ResetAt.After(now) {
				seg += " (" + formatShortDuration(b.ResetAt.Sub(now)) + ")"
			}
			parts = append(parts, seg)
		}
	}
	if len(parts) == 0 {
		return "无数据"
	}
	return strings.Join(parts, " · ")
}

func currencySymbol(cur string) string {
	switch strings.ToUpper(strings.TrimSpace(cur)) {
	case "CNY", "RMB":
		return "¥"
	case "USD":
		return "$"
	case "EUR":
		return "€"
	case "":
		return ""
	default:
		return strings.ToUpper(cur) + " "
	}
}

func formatTokensShort(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000.0)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1_000.0)
	default:
		return fmt.Sprintf("%d", n)
	}
}

func formatShortDuration(d time.Duration) string {
	if d < time.Minute {
		return "<1m"
	}
	totalMin := int(d.Minutes())
	days := totalMin / (24 * 60)
	hours := (totalMin % (24 * 60)) / 60
	mins := totalMin % 60
	if days > 0 {
		return fmt.Sprintf("%dd%dh", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh%dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}
