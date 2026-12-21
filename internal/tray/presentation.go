package tray

import (
	"fmt"
	"strings"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

type popupViewKind int

const (
	viewList popupViewKind = iota
	viewInfo
	viewError
	viewDetail
)

// popupViewState manages mutually-exclusive popup views so list, info (?), error (!),
// and item detail drill-down never overlap or get stuck on stale items.
type popupViewState struct {
	kind             popupViewKind
	detailProviderID string
	detailGroupID    string
}

func (st *popupViewState) ToggleHeader(target popupViewKind) {
	if target != viewInfo && target != viewError {
		return
	}
	if st.kind == target {
		st.kind = viewList
		st.detailProviderID = ""
		st.detailGroupID = ""
		return
	}
	st.kind = target
	st.detailProviderID = ""
	st.detailGroupID = ""
}

// OpenHeader switches to (or stays on) viewInfo / viewError without toggling back to list.
func (st *popupViewState) OpenHeader(target popupViewKind) {
	if target != viewInfo && target != viewError {
		return
	}
	st.kind = target
	st.detailProviderID = ""
	st.detailGroupID = ""
}

func (st *popupViewState) OpenDetail(providerID, groupID string) {
	if providerID == "" || groupID == "" {
		return
	}
	st.kind = viewDetail
	st.detailProviderID = providerID
	st.detailGroupID = groupID
}

func (st *popupViewState) BackToList() {
	st.kind = viewList
	st.detailProviderID = ""
	st.detailGroupID = ""
}

func (st *popupViewState) Reset() {
	st.BackToList()
}

// ReconcileSnapshots keeps detail view alive across background refreshes when the target
// still exists, and falls back safely to viewList if the item disappeared.
func (st *popupViewState) ReconcileSnapshots(snaps []model.Snapshot) {
	if st.kind == viewError {
		hasErr := false
		for _, s := range snaps {
			if s.Err != "" {
				hasErr = true
				break
			}
		}
		if !hasErr {
			st.BackToList()
		}
		return
	}
	if st.kind != viewDetail {
		return
	}
	if _, _, ok := findSnapshotGroup(snaps, st.detailProviderID, st.detailGroupID); !ok {
		st.BackToList()
	}
}

func findSnapshotGroup(snaps []model.Snapshot, providerID, groupID string) (model.Snapshot, model.Group, bool) {
	for _, s := range snaps {
		if s.ProviderID != providerID {
			continue
		}
		for _, g := range s.Groups {
			if g.ID == groupID {
				return s, g, true
			}
		}
	}
	return model.Snapshot{}, model.Group{}, false
}

func effectiveProviderType(s model.Snapshot) string {
	if t := strings.TrimSpace(s.ProviderType); t != "" {
		return strings.ToLower(t)
	}
	if idx := strings.IndexByte(s.ProviderID, ':'); idx > 0 {
		return strings.ToLower(s.ProviderID[:idx])
	}
	return strings.ToLower(strings.TrimSpace(s.ProviderID))
}

func formatBaseGroupHeading(s model.Snapshot, g model.Group) string {
	switch effectiveProviderType(s) {
	case "antigravity":
		name := g.Name
		if strings.EqualFold(name, "Claude and GPT models") {
			name = "Claude & GPT"
		}
		return "Antigravity · " + name
	case "codex":
		return "VS Code Codex"
	case "claude-code":
		return g.Name
	default:
		if strings.EqualFold(s.ProviderName, g.Name) {
			return g.Name
		}
		return s.ProviderName + " · " + g.Name
	}
}

// formatGroupHeadingWithContext builds a clean heading that stays minimal for single instances
// and automatically disambiguates multiple accounts/sources of the same provider type.
func formatGroupHeadingWithContext(snaps []model.Snapshot, s model.Snapshot, g model.Group) string {
	base := formatBaseGroupHeading(s, g)
	pType := effectiveProviderType(s)

	sameTypeCount := 0
	ordinal := 0
	for _, item := range snaps {
		if effectiveProviderType(item) == pType {
			sameTypeCount++
			if item.ProviderID == s.ProviderID && ordinal == 0 {
				ordinal = sameTypeCount
			}
		}
	}

	label := strings.TrimSpace(s.AccountLabel)
	if label != "" {
		return base + " · " + label
	}
	if sameTypeCount > 1 {
		if tag := strings.TrimSpace(s.SourceTag); tag != "" {
			return fmt.Sprintf("%s · %s#%d", base, tag, ordinal)
		}
		return fmt.Sprintf("%s · #%d", base, ordinal)
	}
	return base
}

func resolveSourceBadge(s model.Snapshot) string {
	if tag := strings.TrimSpace(s.SourceTag); tag != "" {
		return tag
	}
	switch effectiveProviderType(s) {
	case "antigravity", "codex":
		return "订阅"
	case "claude-code":
		return "CLI"
	case "oneapi":
		return "中转"
	case "deepseek", "openrouter", "moonshot", "siliconflow":
		return "API"
	default:
		return ""
	}
}

func formatInfoDescription(desc string) string {
	d := strings.TrimSpace(desc)
	d = strings.Replace(d, "Models within this group:", "包含模型：", 1)
	d = strings.Replace(d, "Plan:", "订阅方案：", 1)
	return d
}

func formatExactResetTime(resetAt *time.Time, now time.Time) string {
	if resetAt == nil {
		return ""
	}
	localReset := resetAt.Local()
	localNow := now.Local()
	if localReset.Year() == localNow.Year() && localReset.YearDay() == localNow.YearDay() {
		return "今天 " + localReset.Format("15:04")
	}
	tomorrow := localNow.AddDate(0, 0, 1)
	if localReset.Year() == tomorrow.Year() && localReset.YearDay() == tomorrow.YearDay() {
		return "明天 " + localReset.Format("15:04")
	}
	return localReset.Format("01-02 15:04")
}

// buildDetailMetaLines builds structured detail lines for the in-place item detail view.
func buildDetailMetaLines(s model.Snapshot, g model.Group, now time.Time) []string {
	var lines []string

	// Exact reset timestamps for buckets that have one.
	for _, b := range g.Buckets {
		if b.ResetAt == nil {
			continue
		}
		lbl := b.Label
		if lbl == "" {
			lbl = string(b.Window)
			if b.Window == model.WindowWeekly {
				lbl = "周"
			}
		}
		if exact := formatExactResetTime(b.ResetAt, now); exact != "" {
			lines = append(lines, fmt.Sprintf("%s 重置时间：%s", lbl, exact))
		}
	}

	if desc := formatInfoDescription(g.Description); desc != "" {
		lines = append(lines, desc)
	}
	if hint := strings.TrimSpace(s.SourceHint); hint != "" {
		lines = append(lines, "数据来源："+hint)
	}
	if !s.FetchedAt.IsZero() {
		status := "实时"
		if s.Stale {
			status = "缓存回退"
		}
		lines = append(lines, fmt.Sprintf("采集时间：%s（%s）", s.FetchedAt.Local().Format("15:04:05"), status))
	}
	if errText := strings.TrimSpace(s.Err); errText != "" {
		lines = append(lines, "最近错误："+errText)
	}
	if len(lines) == 0 {
		lines = append(lines, "暂无更多详情，点击左上角返回总览。")
	}
	return lines
}

// shouldAutoHidePinned implements non-intrusive auto-hide for click/button mode:
// countdown pauses while the cursor is inside the popup or while viewing a sub-panel (detail/?/!).
func shouldAutoHidePinned(autoHideSeconds int, viewKind popupViewKind, cursorInside bool, idleSince, now time.Time) (hide bool, resetIdle bool) {
	if autoHideSeconds <= 0 {
		return false, false
	}
	if cursorInside || viewKind != viewList {
		return false, true
	}
	if idleSince.IsZero() {
		return false, true
	}
	if now.Sub(idleSince) >= time.Duration(autoHideSeconds)*time.Second {
		return true, false
	}
	return false, false
}

func formatTrendValue(val float64, kind model.MetricKind, currency string) string {
	if kind == model.MetricCurrency {
		return formatCurrency(currency, val)
	}
	return fmt.Sprintf("%.0f%%", val)
}

func formatTrendDelta(delta float64, kind model.MetricKind, currency string) string {
	sign := ""
	if delta > 0.05 {
		sign = "+"
	} else if delta < -0.05 {
		sign = "-"
		delta = -delta
	} else {
		if kind == model.MetricCurrency {
			return "Δ 持平"
		}
		return "Δ 0%"
	}
	if kind == model.MetricCurrency {
		return "Δ " + sign + formatCurrency(currency, delta)
	}
	return fmt.Sprintf("Δ %s%.1f%%", sign, delta)
}

func formatTrendTimeLabel(ts, now time.Time) string {
	if ts.IsZero() {
		return ""
	}
	lt := ts.Local()
	ln := now.Local()
	if lt.Year() == ln.Year() && lt.YearDay() == ln.YearDay() {
		return lt.Format("15:04")
	}
	return lt.Format("01-02 15:04")
}
