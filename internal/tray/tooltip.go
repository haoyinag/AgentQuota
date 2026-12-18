package tray

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/haoyinag/agent-quota/internal/model"
)

const MaxTooltipUTF16 = 127

// FormatTooltip formats snapshots into a compact string guaranteed to be <= 127 UTF-16 code units.
func FormatTooltip(snapshots []model.Snapshot, updatedAt time.Time) string {
	var lines []string
	for _, s := range snapshots {
		if len(s.Groups) == 0 {
			if s.Err != "" {
				lines = append(lines, fmt.Sprintf("%s: ERR", shortProviderLabel(s)))
			} else {
				lines = append(lines, fmt.Sprintf("%s: ...", shortProviderLabel(s)))
			}
			continue
		}
		for _, g := range s.Groups {
			line := formatGroupLine(g, s.Stale)
			lines = append(lines, line)
		}
	}

	if len(lines) == 0 {
		lines = append(lines, "Agent Quota: 加载中...")
	}

	footer := fmt.Sprintf("更新: %s", updatedAt.Local().Format("15:04:05"))
	full := strings.Join(append(lines, footer), "\n")
	if utf16Len(full) <= MaxTooltipUTF16 {
		return full
	}

	// Fallback: drop spaces in footer and compact lines.
	footer = updatedAt.Local().Format("15:04:05")
	full = strings.Join(append(lines, footer), "\n")
	if utf16Len(full) <= MaxTooltipUTF16 {
		return full
	}

	// Hard truncate safely by runes to fit 127 UTF-16 code units.
	return truncateUTF16(full, MaxTooltipUTF16)
}

func formatGroupLine(g model.Group, stale bool) string {
	name := g.ShortName
	if name == "" {
		name = g.Name
	}
	var parts []string
	for _, b := range g.Buckets {
		switch b.EffectiveKind() {
		case model.MetricCurrency:
			parts = append(parts, formatCurrency(b.Currency, b.Balance))
		case model.MetricTokens:
			lbl := string(b.Window)
			if b.Label != "" {
				lbl = b.Label
			}
			parts = append(parts, fmt.Sprintf("%s(%s)", formatTokenCount(b.TokenCount), lbl))
		default:
			pct := int(math.Round(b.RemainingPercent))
			switch b.Window {
			case model.Window5H:
				parts = append(parts, fmt.Sprintf("%d%%(5h)", pct))
			case model.WindowWeekly:
				parts = append(parts, fmt.Sprintf("%d%%(w)", pct))
			default:
				parts = append(parts, fmt.Sprintf("%d%%(%s)", pct, b.Window))
			}
		}
	}
	suffix := ""
	if stale {
		suffix = "*"
	}
	if len(parts) == 0 {
		return fmt.Sprintf("%s: --%s", name, suffix)
	}
	return fmt.Sprintf("%s: %s%s", name, strings.Join(parts, " "), suffix)
}

func shortProviderLabel(s model.Snapshot) string {
	switch s.ProviderID {
	case "antigravity":
		return "AGY"
	case "codex":
		return "Codex"
	default:
		if len(s.ProviderName) <= 8 {
			return s.ProviderName
		}
		return s.ProviderName[:8]
	}
}

func utf16Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}

func formatCurrency(currency string, amount float64) string {
	switch strings.ToUpper(currency) {
	case "CNY", "RMB":
		return fmt.Sprintf("¥%.2f", amount)
	case "USD":
		return fmt.Sprintf("$%.2f", amount)
	default:
		if currency == "" {
			return fmt.Sprintf("%.2f", amount)
		}
		return fmt.Sprintf("%.2f %s", amount, currency)
	}
}

func formatTokenCount(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM tok", float64(n)/1_000_000.0)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK tok", float64(n)/1_000.0)
	default:
		return fmt.Sprintf("%d tok", n)
	}
}

func truncateUTF16(s string, maxUnits int) string {
	if maxUnits <= 3 {
		return ""
	}
	var b strings.Builder
	units := 0
	for _, r := range s {
		n := len(utf16.Encode([]rune{r}))
		if units+n > maxUnits-1 {
			b.WriteRune('…')
			break
		}
		b.WriteRune(r)
		units += n
	}
	return b.String()
}
