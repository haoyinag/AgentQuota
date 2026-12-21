package tray

import (
	"testing"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

// Regression test for self-deadlock when handleClick / isInteractivePoint held p.mu
// while calling backBtnRect/helpBtnRect/errBtnRect -> currentDPI() -> p.mu.RLock().
func TestDetailPopupClickAndHoverNoDeadlock(t *testing.T) {
	p := &DetailPopup{
		warnPct: 50,
		critPct: 20,
		snapshots: []model.Snapshot{
			{
				ProviderID:   "deepseek",
				ProviderName: "DeepSeek",
				Stale:        true,
				Err:          "network timeout",
				FetchedAt:    time.Now(),
				Groups: []model.Group{
					{
						ID:   "deepseek",
						Name: "DeepSeek",
						Buckets: []model.Bucket{
							{Window: model.WindowBalance, Kind: model.MetricCurrency, Balance: 10, Currency: "CNY"},
						},
					},
				},
			},
		},
		itemHits: []popupItemHit{
			{providerID: "deepseek", groupID: "deepseek", rc: rect{10, 50, 340, 100}},
		},
	}
	p.dpi.Store(144) // 150% DPI scaling

	done := make(chan struct{})
	go func() {
		defer close(done)

		// Hover & click cached item -> enters viewDetail without deadlocking.
		_ = p.updateHoverItem(40, 70)
		if !p.isInteractivePoint(40, 70) {
			t.Errorf("expected cached item point to be interactive")
		}
		if !p.handleClick(40, 70) {
			t.Errorf("expected click on cached item to open detail")
		}
		if p.view.kind != viewDetail {
			t.Errorf("expected viewDetail, got %v", p.view.kind)
		}
		_ = p.calcHeight()

		// Click back button in detail view.
		back := p.backBtnRect()
		bx, by := (back.Left+back.Right)/2, (back.Top+back.Bottom)/2
		if !p.isInteractivePoint(bx, by) {
			t.Errorf("expected back button to be interactive")
		}
		if !p.handleClick(bx, by) {
			t.Errorf("expected back button click handled")
		}
		if p.view.kind != viewList {
			t.Errorf("expected viewList after back click, got %v", p.view.kind)
		}

		// Click "?" and "!" header buttons: clicking same icon keeps it open; clicking outside box returns to list.
		p.panelBoxRect = rect{24, 78, 500, 260}
		help := p.helpBtnRect()
		hx, hy := (help.Left+help.Right)/2, (help.Top+help.Bottom)/2
		if !p.handleClick(hx, hy) || p.view.kind != viewInfo {
			t.Errorf("expected viewInfo after help click")
		}
		// Clicking "?" again keeps viewInfo open.
		if !p.handleClick(hx, hy) || p.view.kind != viewInfo {
			t.Errorf("expected viewInfo to remain open when clicking ? again")
		}
		// Clicking inside content box keeps viewInfo open.
		if p.handleClick(100, 120) || p.view.kind != viewInfo {
			t.Errorf("expected clicking inside info content box to keep viewInfo")
		}
		// Clicking outside content box (and not on ?/!) returns to viewList.
		if !p.handleClick(100, 320) || p.view.kind != viewList {
			t.Errorf("expected clicking outside content box to return to viewList, got %v", p.view.kind)
		}

		// Same behavior for "!" error panel.
		errBtn := p.errBtnRect()
		ex, ey := (errBtn.Left+errBtn.Right)/2, (errBtn.Top+errBtn.Bottom)/2
		if !p.handleClick(ex, ey) || p.view.kind != viewError {
			t.Errorf("expected viewError after error click")
		}
		if !p.handleClick(ex, ey) || p.view.kind != viewError {
			t.Errorf("expected viewError to remain open when clicking ! again")
		}
		if !p.handleClick(100, 320) || p.view.kind != viewList {
			t.Errorf("expected clicking outside error box to return to viewList")
		}
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock detected in DetailPopup click/hover handling")
	}
}
