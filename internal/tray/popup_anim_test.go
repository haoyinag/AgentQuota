package tray

import (
	"testing"
	"time"
)

func TestPopupAnimator_ShowHideAndInterruptibleReverse(t *testing.T) {
	var anim popupAnimator
	t0 := time.Date(2026, 12, 21, 19, 0, 0, 0, time.UTC)

	// Start showing from hidden.
	anim.StartShow(t0)
	if !anim.IsAnimating() {
		t.Fatal("expected animating after StartShow")
	}

	alphaMid, offMid, done := anim.Step(t0.Add(70 * time.Millisecond))
	if done || alphaMid == 0 || alphaMid == 255 || offMid <= 0 || offMid >= int32(popupAnimShowOffsetPx) {
		t.Fatalf("expected mid-show frame, got alpha=%d off=%d done=%v", alphaMid, offMid, done)
	}

	// Complete show.
	alphaEnd, offEnd, done := anim.Step(t0.Add(200 * time.Millisecond))
	if done || alphaEnd != 255 || offEnd != 0 || anim.IsAnimating() {
		t.Fatalf("expected visible end frame, got alpha=%d off=%d done=%v animating=%v", alphaEnd, offEnd, done, anim.IsAnimating())
	}

	// Start hiding, then interrupt halfway with StartShow (simulates re-hover during fade-out).
	tHide := t0.Add(300 * time.Millisecond)
	anim.StartHide(tHide)
	alphaHideMid, _, done := anim.Step(tHide.Add(55 * time.Millisecond))
	if done || alphaHideMid == 0 || alphaHideMid == 255 {
		t.Fatalf("expected mid-hide frame, got alpha=%d done=%v", alphaHideMid, done)
	}

	// Interrupt & reverse cleanly without jumping back to 0.
	tRev := tHide.Add(55 * time.Millisecond)
	anim.StartShow(tRev)
	alphaRev, _, done := anim.Step(tRev.Add(16 * time.Millisecond))
	if done || alphaRev <= alphaHideMid {
		t.Fatalf("expected smooth reversal above %d, got alpha=%d", alphaHideMid, alphaRev)
	}

	// Complete a full hide.
	tHide2 := tRev.Add(200 * time.Millisecond)
	anim.StartHide(tHide2)
	alphaZero, _, done := anim.Step(tHide2.Add(150 * time.Millisecond))
	if !done || alphaZero != 0 || anim.IsAnimating() {
		t.Fatalf("expected completed hide, got alpha=%d done=%v animating=%v", alphaZero, done, anim.IsAnimating())
	}
}
