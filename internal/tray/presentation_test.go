package tray

import (
	"strings"
	"testing"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

func TestFormatGroupHeadingWithContext(t *testing.T) {
	single := []model.Snapshot{
		{
			ProviderID:   "deepseek",
			ProviderName: "DeepSeek",
			ProviderType: "deepseek",
			SourceTag:    "API",
			Groups:       []model.Group{{ID: "deepseek", Name: "DeepSeek"}},
		},
	}
	if got := formatGroupHeadingWithContext(single, single[0], single[0].Groups[0]); got != "DeepSeek" {
		t.Fatalf("single instance should stay minimal, got %q", got)
	}

	multi := []model.Snapshot{
		{
			ProviderID:   "deepseek",
			ProviderName: "DeepSeek",
			ProviderType: "deepseek",
			SourceTag:    "API",
			Groups:       []model.Group{{ID: "deepseek", Name: "DeepSeek"}},
		},
		{
			ProviderID:   "deepseek:work",
			ProviderName: "DeepSeek",
			ProviderType: "deepseek",
			SourceTag:    "API",
			AccountLabel: "公司",
			Groups:       []model.Group{{ID: "deepseek:work", Name: "DeepSeek"}},
		},
	}
	if got := formatGroupHeadingWithContext(multi, multi[0], multi[0].Groups[0]); got != "DeepSeek · API#1" {
		t.Fatalf("unlabeled duplicate should auto-disambiguate, got %q", got)
	}
	if got := formatGroupHeadingWithContext(multi, multi[1], multi[1].Groups[0]); got != "DeepSeek · 公司" {
		t.Fatalf("labeled instance should display label, got %q", got)
	}
}

func TestPopupViewStateTransitions(t *testing.T) {
	snaps := []model.Snapshot{
		{
			ProviderID:   "deepseek",
			ProviderName: "DeepSeek",
			Groups:       []model.Group{{ID: "deepseek", Name: "DeepSeek"}},
			Err:          "timeout",
		},
	}

	var st popupViewState
	st.OpenDetail("deepseek", "deepseek")
	if st.kind != viewDetail || st.detailProviderID != "deepseek" {
		t.Fatalf("expected viewDetail, got %+v", st)
	}

	// Mutually exclusive switch to header error view clears detail target.
	st.ToggleHeader(viewError)
	if st.kind != viewError || st.detailProviderID != "" {
		t.Fatalf("expected viewError without detail target, got %+v", st)
	}
	// Toggling same header button returns to list.
	st.ToggleHeader(viewError)
	if st.kind != viewList {
		t.Fatalf("expected viewList after second toggle, got %+v", st)
	}

	// Reconcile keeps detail alive when item still exists.
	st.OpenDetail("deepseek", "deepseek")
	st.ReconcileSnapshots(snaps)
	if st.kind != viewDetail {
		t.Fatalf("expected detail view preserved, got %+v", st)
	}

	// Reconcile falls back safely when item is removed.
	st.ReconcileSnapshots(nil)
	if st.kind != viewList || st.detailProviderID != "" {
		t.Fatalf("expected fallback to viewList, got %+v", st)
	}
}

func TestBuildDetailMetaLines(t *testing.T) {
	now := time.Date(2026, 12, 18, 18, 0, 0, 0, time.Local)
	reset := time.Date(2026, 12, 18, 22, 30, 0, 0, time.Local)
	s := model.Snapshot{
		ProviderID:   "antigravity",
		ProviderName: "Antigravity",
		SourceHint:   "agy usage --json",
		FetchedAt:    now,
		Stale:        true,
	}
	g := model.Group{
		ID:          "gem",
		Name:        "Gemini Models",
		Description: "Models within this group: Gemini 3 Pro",
		Buckets: []model.Bucket{
			{Window: model.Window5H, Label: "5h", RemainingPercent: 80, ResetAt: &reset},
		},
	}

	lines := buildDetailMetaLines(s, g, now)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "5h 重置时间：今天 22:30") {
		t.Fatalf("missing exact reset time in %q", joined)
	}
	if !strings.Contains(joined, "包含模型： Gemini 3 Pro") && !strings.Contains(joined, "包含模型：Gemini 3 Pro") {
		t.Fatalf("missing localized description in %q", joined)
	}
	if !strings.Contains(joined, "数据来源：agy usage --json") {
		t.Fatalf("missing source hint in %q", joined)
	}
	if !strings.Contains(joined, "缓存回退") {
		t.Fatalf("missing stale status in %q", joined)
	}
}

func TestShouldAutoHidePinned(t *testing.T) {
	t0 := time.Date(2026, 12, 21, 15, 0, 0, 0, time.UTC)

	// Disabled (0) -> never auto-hides.
	if hide, _ := shouldAutoHidePinned(0, viewList, false, t0, t0.Add(30*time.Second)); hide {
		t.Fatalf("expected no auto-hide when autoHideSeconds=0")
	}

	// Cursor inside popup -> pauses countdown (resetIdle=true).
	if hide, reset := shouldAutoHidePinned(5, viewList, true, t0, t0.Add(10*time.Second)); hide || !reset {
		t.Fatalf("expected pause when cursor inside, got hide=%v reset=%v", hide, reset)
	}

	// Viewing detail/?/! sub-panel -> pauses countdown even if cursor outside.
	if hide, reset := shouldAutoHidePinned(5, viewDetail, false, t0, t0.Add(10*time.Second)); hide || !reset {
		t.Fatalf("expected pause in detail view, got hide=%v reset=%v", hide, reset)
	}

	// Cursor outside in list view before deadline -> stays visible.
	if hide, reset := shouldAutoHidePinned(5, viewList, false, t0, t0.Add(3*time.Second)); hide || reset {
		t.Fatalf("expected stay visible before deadline, got hide=%v reset=%v", hide, reset)
	}

	// Cursor outside in list view after deadline -> auto-hides.
	if hide, _ := shouldAutoHidePinned(5, viewList, false, t0, t0.Add(6*time.Second)); !hide {
		t.Fatalf("expected auto-hide after idle timeout")
	}
}
