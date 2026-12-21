package history

import (
	"fmt"
	"math"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

// TrendSummary carries sparkline points, axis bounds, time span, and burn-rate / ETA text.
type TrendSummary struct {
	Points      []float64
	Kind        model.MetricKind
	Currency    string
	SampleCount int
	StartTime   time.Time
	EndTime     time.Time
	MinVal      float64
	MaxVal      float64
	LatestVal   float64
	DeltaVal    float64 // LatestVal - first point value
	BurnPerHour float64
	ETA         *time.Duration
	SummaryText string
	HasChart    bool
}

// Analyze computes sparkline points and estimated time-to-depletion from chronological samples.
// It ignores upward reset jumps when estimating burn rate so quota resets never produce bogus ETAs.
func Analyze(samples []Sample, now time.Time) TrendSummary {
	if len(samples) < 2 {
		return TrendSummary{
			SampleCount: len(samples),
			SummaryText: "历史趋势采集中（数值变化或 15 分钟后生成）",
			HasChart:    false,
		}
	}

	first := samples[0]
	last := samples[len(samples)-1]
	pts := make([]float64, len(samples))
	minV, maxV := first.Value, first.Value
	for i, s := range samples {
		pts[i] = s.Value
		if s.Value < minV {
			minV = s.Value
		}
		if s.Value > maxV {
			maxV = s.Value
		}
	}

	res := TrendSummary{
		Points:      pts,
		Kind:        last.Kind,
		Currency:    last.Currency,
		SampleCount: len(samples),
		StartTime:   time.Unix(first.TS, 0),
		EndTime:     time.Unix(last.TS, 0),
		MinVal:      minV,
		MaxVal:      maxV,
		LatestVal:   last.Value,
		DeltaVal:    last.Value - first.Value,
		HasChart:    true,
	}

	if last.Value <= 0 {
		res.SummaryText = "当前额度已耗尽"
		return res
	}

	// Walk backward from the latest sample over the most recent non-increasing segment (up to 6h).
	minTS := last.TS - int64((6 * time.Hour).Seconds())
	startIdx := len(samples) - 1
	for i := len(samples) - 2; i >= 0; i-- {
		if samples[i].TS < minTS {
			break
		}
		// Stop before an upward jump (quota reset or balance top-up).
		if samples[i].Value < samples[i+1].Value-0.05 {
			break
		}
		startIdx = i
	}

	start := samples[startIdx]
	elapsedSec := last.TS - start.TS
	delta := start.Value - last.Value
	if elapsedSec < 300 || delta <= 0.05 {
		res.SummaryText = "近期消耗平稳"
		return res
	}

	hours := float64(elapsedSec) / 3600.0
	burnPerHour := delta / hours
	res.BurnPerHour = burnPerHour

	etaHours := last.Value / burnPerHour
	eta := time.Duration(math.Round(etaHours * float64(time.Hour)))
	res.ETA = &eta

	rateStr := formatBurnRate(burnPerHour, last.Kind, last.Currency)
	res.SummaryText = fmt.Sprintf("近1h约耗 %s · 预计可用 %s", rateStr, formatETA(eta))
	return res
}

func formatBurnRate(rate float64, kind model.MetricKind, currency string) string {
	if kind == model.MetricCurrency {
		sym := currency + " "
		switch currency {
		case "CNY", "RMB":
			sym = "¥"
		case "USD":
			sym = "$"
		}
		return fmt.Sprintf("%s%.2f", sym, rate)
	}
	return fmt.Sprintf("%.1f%%", rate)
}

func formatETA(d time.Duration) string {
	if d <= 0 {
		return "<1m"
	}
	if d > 7*24*time.Hour {
		return ">7d"
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("~%dd %dh", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("~%dh %dm", hours, mins)
	}
	return fmt.Sprintf("~%dm", mins)
}
