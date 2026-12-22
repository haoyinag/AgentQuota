package tray

import (
	"math"
	"time"
)

const (
	popupAnimShowDuration = 140 * time.Millisecond
	popupAnimHideDuration = 110 * time.Millisecond
	popupAnimShowOffsetPx = 8.0
	popupAnimHideOffsetPx = 6.0
)

type popupAnimState uint8

const (
	popupAnimHidden popupAnimState = iota
	popupAnimShowing
	popupAnimVisible
	popupAnimHiding
)

// popupAnimator is a cross-platform, interruptible show/hide animation state machine.
// It outputs a normalized alpha (0..255) and vertical pixel offset (at 96 DPI) for native window layers.
type popupAnimator struct {
	state    popupAnimState
	progress float64 // 0.0 (fully hidden) .. 1.0 (fully visible)
	lastTick time.Time
}

// StartShow begins (or smoothly reverses into) a show animation from the current progress.
func (a *popupAnimator) StartShow(now time.Time) {
	if a.state == popupAnimVisible {
		a.progress = 1.0
		return
	}
	if a.state == popupAnimHidden {
		a.progress = 0.0
	}
	a.state = popupAnimShowing
	a.lastTick = now
}

// StartHide begins (or smoothly reverses into) a hide animation from the current progress.
func (a *popupAnimator) StartHide(now time.Time) {
	if a.state == popupAnimHidden {
		a.progress = 0.0
		return
	}
	if a.state == popupAnimVisible {
		a.progress = 1.0
	}
	a.state = popupAnimHiding
	a.lastTick = now
}

// SnapVisible immediately jumps to fully visible (used when system animations are disabled).
func (a *popupAnimator) SnapVisible() {
	a.state = popupAnimVisible
	a.progress = 1.0
}

// SnapHidden immediately jumps to fully hidden (used for context menu, shutdown, or disabled animations).
func (a *popupAnimator) SnapHidden() {
	a.state = popupAnimHidden
	a.progress = 0.0
}

// IsAnimating reports whether a show or hide transition is currently in progress.
func (a *popupAnimator) IsAnimating() bool {
	return a.state == popupAnimShowing || a.state == popupAnimHiding
}

// Step advances the animation to `now`.
// Returns (alpha 0..255, offsetY at 96 DPI, doneHiding).
func (a *popupAnimator) Step(now time.Time) (alpha uint8, offsetY int32, doneHiding bool) {
	dt := now.Sub(a.lastTick)
	if dt < 0 {
		dt = 0
	}
	a.lastTick = now

	switch a.state {
	case popupAnimShowing:
		a.progress += float64(dt) / float64(popupAnimShowDuration)
		if a.progress >= 1.0 {
			a.progress = 1.0
			a.state = popupAnimVisible
		}
		eased := easeOutCubic(a.progress)
		return clampByte(eased * 255.0), int32(math.Round((1.0 - eased) * popupAnimShowOffsetPx)), false

	case popupAnimHiding:
		a.progress -= float64(dt) / float64(popupAnimHideDuration)
		if a.progress <= 0.0 {
			a.progress = 0.0
			a.state = popupAnimHidden
			return 0, int32(popupAnimHideOffsetPx), true
		}
		// Ease out of visibility smoothly (alpha drops via quadratic curve for snappy dismissal).
		easedVis := 1.0 - easeInQuad(1.0-a.progress)
		return clampByte(easedVis * 255.0), int32(math.Round((1.0 - easedVis) * popupAnimHideOffsetPx)), false

	case popupAnimVisible:
		return 255, 0, false

	default:
		return 0, int32(popupAnimHideOffsetPx), false
	}
}

func easeOutCubic(t float64) float64 {
	t = clampFloat(t, 0, 1)
	u := 1.0 - t
	return 1.0 - u*u*u
}

func easeInQuad(t float64) float64 {
	t = clampFloat(t, 0, 1)
	return t * t
}
