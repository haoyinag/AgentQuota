package tray

import (
	"fmt"
	"strings"
	"time"

	"github.com/haoyinag/agent-quota/internal/history"
	"github.com/haoyinag/agent-quota/internal/model"
)

// macPopoverState is the JSON-serializable view model rendered by the native macOS NSPopover.
type macPopoverState struct {
	View         string            `json:"view"` // "list" | "detail" | "info" | "error"
	Title        string            `json:"title"`
	Version      string            `json:"version"`
	UpdatedAt    string            `json:"updated_at"`
	HasErrors    bool              `json:"has_errors"`
	ErrorCount   int               `json:"error_count"`
	CopyFeedback string            `json:"copy_feedback,omitempty"`
	Cards        []macPopoverCard  `json:"cards,omitempty"`
	Errors       []macPopoverError `json:"errors,omitempty"`
	Detail       *macPopoverDetail `json:"detail,omitempty"`
	Info         *macPopoverInfo   `json:"info,omitempty"`
}

type macPopoverCard struct {
	ProviderID  string             `json:"provider_id"`
	GroupID     string             `json:"group_id"`
	Heading     string             `json:"heading"`
	SourceBadge string             `json:"source_badge,omitempty"`
	Status      string             `json:"status"` // "ok" | "warn" | "crit" | "unknown"
	Stale       bool               `json:"stale"`
	Buckets     []macPopoverBucket `json:"buckets"`
}

type macPopoverBucket struct {
	Label     string  `json:"label"`
	ValueText string  `json:"value_text"`
	ResetText string  `json:"reset_text,omitempty"`
	Percent   float64 `json:"percent"`
	IsPercent bool    `json:"is_percent"`
	Status    string  `json:"status"` // "ok" | "warn" | "crit" | "unknown"
}

type macPopoverError struct {
	ProviderName string `json:"provider_name"`
	ShortMessage string `json:"short_message"`
	Message      string `json:"message"`
}

type macPopoverDetail struct {
	Heading     string               `json:"heading"`
	SourceBadge string               `json:"source_badge,omitempty"`
	Status      string               `json:"status"`
	Stale       bool                 `json:"stale"`
	Buckets     []macPopoverBucket   `json:"buckets"`
	MetaLines   []string             `json:"meta_lines"`
	Sparkline   *macPopoverSparkline `json:"sparkline,omitempty"`
}

type macPopoverSparkline struct {
	HasChart    bool      `json:"has_chart"`
	Points      []float64 `json:"points,omitempty"`
	MinVal      float64   `json:"min_val"`
	MaxVal      float64   `json:"max_val"`
	MinLabel    string    `json:"min_label,omitempty"`
	MaxLabel    string    `json:"max_label,omitempty"`
	StartLabel  string    `json:"start_label,omitempty"`
	EndLabel    string    `json:"end_label,omitempty"`
	DeltaLabel  string    `json:"delta_label,omitempty"`
	SummaryText string    `json:"summary_text"`
}

type macPopoverInfo struct {
	Version   string   `json:"version"`
	ExePath   string   `json:"exe_path"`
	ConfigDir string   `json:"config_dir"`
	Lines     []string `json:"lines"`
}

func buildMacPopoverState(
	snaps []model.Snapshot,
	view popupViewState,
	hist *history.Store,
	warnThreshold, critThreshold float64,
	updatedAt, now time.Time,
	version, exePath, configDir, copyFeedback string,
) macPopoverState {
	view.ReconcileSnapshots(snaps)

	state := macPopoverState{
		View:         macViewName(view.kind),
		Title:        "Agent Quota",
		Version:      version,
		CopyFeedback: copyFeedback,
	}
	if !updatedAt.IsZero() {
		state.UpdatedAt = "更新于 " + updatedAt.Local().Format("15:04:05")
	} else {
		state.UpdatedAt = "正在读取配额..."
	}

	for _, s := range snaps {
		if errMsg := strings.TrimSpace(s.Err); errMsg != "" {
			name := s.ProviderName
			if name == "" {
				name = s.ProviderID
			}
			state.Errors = append(state.Errors, macPopoverError{
				ProviderName: name,
				ShortMessage: truncateRunes(errMsg, 36),
				Message:      errMsg,
			})
		}
		for _, g := range s.Groups {
			state.Cards = append(state.Cards, macPopoverCard{
				ProviderID:  s.ProviderID,
				GroupID:     g.ID,
				Heading:     formatGroupHeadingWithContext(snaps, s, g),
				SourceBadge: resolveSourceBadge(s),
				Status:      statusName(groupStatus(g, warnThreshold, critThreshold)),
				Stale:       s.Stale,
				Buckets:     buildMacBuckets(g.Buckets, warnThreshold, critThreshold, now),
			})
		}
	}
	state.ErrorCount = len(state.Errors)
	state.HasErrors = state.ErrorCount > 0

	switch view.kind {
	case viewDetail:
		if s, g, ok := findSnapshotGroup(snaps, view.detailProviderID, view.detailGroupID); ok {
			d := &macPopoverDetail{
				Heading:     formatGroupHeadingWithContext(snaps, s, g),
				SourceBadge: resolveSourceBadge(s),
				Status:      statusName(groupStatus(g, warnThreshold, critThreshold)),
				Stale:       s.Stale,
				Buckets:     buildMacBuckets(g.Buckets, warnThreshold, critThreshold, now),
				MetaLines:   buildDetailMetaLines(s, g, now),
			}
			if hist != nil {
				samples := hist.Query(s.ProviderID, g.ID, 24*time.Hour, now)
				trend := history.Analyze(samples, now)
				sp := &macPopoverSparkline{
					HasChart:    trend.HasChart,
					Points:      trend.Points,
					MinVal:      trend.MinVal,
					MaxVal:      trend.MaxVal,
					SummaryText: trend.SummaryText,
				}
				if trend.HasChart {
					sp.MinLabel = formatTrendValue(trend.MinVal, trend.Kind, trend.Currency)
					sp.MaxLabel = formatTrendValue(trend.MaxVal, trend.Kind, trend.Currency)
					sp.StartLabel = formatTrendTimeLabel(trend.StartTime, now)
					sp.EndLabel = formatTrendTimeLabel(trend.EndTime, now)
					sp.DeltaLabel = formatTrendDelta(trend.DeltaVal, trend.Kind, trend.Currency)
				}
				d.Sparkline = sp
			}
			state.Detail = d
		} else {
			state.View = "list"
		}
	case viewInfo:
		state.Info = &macPopoverInfo{
			Version:   version,
			ExePath:   exePath,
			ConfigDir: configDir,
			Lines: []string{
				"• 纯本地运行，零遥测、不消耗任何模型 Token。",
				"• 点击任意 Agent 卡片可原地查看详情、重置时间与 24h 消耗趋势。",
				"• 右键菜单栏水缸图标（或点右下角 ⋯）可刷新、重载配置或设置开机自启。",
				"• 想接入更多 AI Agent / API 余额？点下方「复制接入提示词」发给任意 AI 即可自动配置。",
			},
		}
	}

	return state
}

func buildMacBuckets(buckets []model.Bucket, warnThreshold, critThreshold float64, now time.Time) []macPopoverBucket {
	out := make([]macPopoverBucket, 0, len(buckets))
	for _, b := range buckets {
		lbl := strings.TrimSpace(b.Label)
		if lbl == "" {
			switch b.Window {
			case model.Window5H:
				lbl = "5h"
			case model.WindowWeekly:
				lbl = "周"
			case model.WindowBalance:
				lbl = "余额"
			default:
				lbl = string(b.Window)
			}
		}

		item := macPopoverBucket{
			Label:  lbl,
			Status: "ok",
		}
		switch b.EffectiveKind() {
		case model.MetricCurrency:
			item.ValueText = fmt.Sprintf("%s%.2f", currencySymbol(b.Currency), b.Balance)
			if b.Window == model.WindowBalance && b.Balance <= 0 {
				item.Status = "crit"
			}
		case model.MetricTokens:
			item.ValueText = formatTokensShort(b.TokenCount)
		default:
			pct := clampPercent(b.RemainingPercent)
			item.IsPercent = true
			item.Percent = pct
			item.ValueText = fmt.Sprintf("%.0f%%", pct)
			if b.ResetAt != nil && b.ResetAt.After(now) {
				item.ResetText = formatShortDuration(b.ResetAt.Sub(now))
			}
			if pct < critThreshold {
				item.Status = "crit"
			} else if pct < warnThreshold {
				item.Status = "warn"
			}
		}
		out = append(out, item)
	}
	return out
}

func macViewName(kind popupViewKind) string {
	switch kind {
	case viewDetail:
		return "detail"
	case viewInfo:
		return "info"
	case viewError:
		return "error"
	default:
		return "list"
	}
}

func statusName(st model.Status) string {
	switch st {
	case model.StatusOK:
		return "ok"
	case model.StatusWarn:
		return "warn"
	case model.StatusCrit:
		return "crit"
	default:
		return "unknown"
	}
}

func truncateRunes(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}
