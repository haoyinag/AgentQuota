package tray

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/history"
	"github.com/haoyinag/agent-quota/internal/model"
)

var (
	user32  = syscall.NewLazyDLL("user32.dll")
	gdi32   = syscall.NewLazyDLL("gdi32.dll")
	shell32 = syscall.NewLazyDLL("shell32.dll")

	procRegisterClassExW      = user32.NewProc("RegisterClassExW")
	procCreateWindowExW       = user32.NewProc("CreateWindowExW")
	procShowWindow            = user32.NewProc("ShowWindow")
	procUpdateWindow          = user32.NewProc("UpdateWindow")
	procSetForegroundWnd      = user32.NewProc("SetForegroundWindow")
	procSetWindowPos          = user32.NewProc("SetWindowPos")
	procGetWindowRect         = user32.NewProc("GetWindowRect")
	procGetCursorPos          = user32.NewProc("GetCursorPos")
	procLoadCursorW           = user32.NewProc("LoadCursorW")
	procSetCursor             = user32.NewProc("SetCursor")
	procScreenToClient        = user32.NewProc("ScreenToClient")
	procGetMessageW           = user32.NewProc("GetMessageW")
	procTranslateMessage      = user32.NewProc("TranslateMessage")
	procDispatchMessageW      = user32.NewProc("DispatchMessageW")
	procPostMessageW          = user32.NewProc("PostMessageW")
	procPostQuitMessage       = user32.NewProc("PostQuitMessage")
	procDefWindowProcW        = user32.NewProc("DefWindowProcW")
	procBeginPaint            = user32.NewProc("BeginPaint")
	procEndPaint              = user32.NewProc("EndPaint")
	procInvalidateRect        = user32.NewProc("InvalidateRect")
	procSystemParametersW     = user32.NewProc("SystemParametersInfoW")
	procFillRect              = user32.NewProc("FillRect")
	procDrawTextW             = user32.NewProc("DrawTextW")
	procIsWindowVisible       = user32.NewProc("IsWindowVisible")
	procDestroyWindow         = user32.NewProc("DestroyWindow")
	procSetTimer              = user32.NewProc("SetTimer")
	procKillTimer             = user32.NewProc("KillTimer")
	procSetLayeredWindowAttrs = user32.NewProc("SetLayeredWindowAttributes")

	procCreateSolidBrush    = gdi32.NewProc("CreateSolidBrush")
	procCreatePen           = gdi32.NewProc("CreatePen")
	procSelectObject        = gdi32.NewProc("SelectObject")
	procDeleteObject        = gdi32.NewProc("DeleteObject")
	procSetBkMode           = gdi32.NewProc("SetBkMode")
	procSetTextColor        = gdi32.NewProc("SetTextColor")
	procCreateFontW         = gdi32.NewProc("CreateFontW")
	procRoundRect           = gdi32.NewProc("RoundRect")
	procMoveToEx            = gdi32.NewProc("MoveToEx")
	procLineTo              = gdi32.NewProc("LineTo")
	procCreateCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBmp = gdi32.NewProc("CreateCompatibleBitmap")
	procDeleteDC            = gdi32.NewProc("DeleteDC")
	procBitBlt              = gdi32.NewProc("BitBlt")
)

const (
	wsPopup              = 0x80000000
	wsExTopmost          = 0x00000008
	wsExToolWin          = 0x00000080
	wsExLayered          = 0x00080000
	wsExNoActivate       = 0x08000000
	lwaAlpha             = 0x00000002
	spiGetClientAreaAnim = 0x1042
	swHide               = 0
	swShowNA             = 8
	wmPaint              = 0x000F
	wmEraseBkgnd         = 0x0014
	wmActivate           = 0x0006
	srccopy              = 0x00CC0020
	wmKeyDown            = 0x0100
	wmLButtonDown        = 0x0201
	wmSetCursor          = 0x0020
	wmTimer              = 0x0113
	wmUserToggle         = 0x0400 + 1
	wmUserRefresh        = 0x0400 + 2
	wmUserQuit           = 0x0400 + 3
	wmUserHoverShow      = 0x0400 + 4
	wmUserHide           = 0x0400 + 5
	wmUserShowPinned     = 0x0400 + 6
	vkEscape             = 0x1B
	idcArrow             = 32512
	idcHand              = 32649
	spiGetWorkArea       = 0x0030
	transparentBk        = 1
	dtLeft               = 0x00000000
	dtCenter             = 0x00000001
	dtRight              = 0x00000002
	dtWordBreak          = 0x00000010
	dtSingleLine         = 0x00000020
	dtVCenter            = 0x00000004
	dtEndEllipsis        = 0x00008000
	dtNoPrefix           = 0x00000800
	psSolid              = 0
	timerHoverCheck      = 1
	timerPopupAnim       = 2
	popupAnimTickMs      = 16
)

type popupItemHit struct {
	providerID string
	groupID    string
	rc         rect
}

type rect struct {
	Left, Top, Right, Bottom int32
}

type point struct {
	X, Y int32
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

// DetailPopup manages a lightweight borderless always-on-top Win32 detail card.
type DetailPopup struct {
	mu              sync.RWMutex
	snapshots       []model.Snapshot
	updatedAt       time.Time
	warnPct         float64
	critPct         float64
	autoHideSeconds int
	history         *history.Store
	dpi             atomic.Uint32

	hoverAnchor      point
	lastHoverAt      time.Time
	pinnedIdleSince  time.Time
	pinned           bool
	view             popupViewState
	sessionMinHeight int32 // High-water mark height for current open session; prevents top-bar shrink drop-out on view switch

	hoverProviderID   string
	hoverGroupID      string
	itemHits          []popupItemHit
	panelBoxRect      rect
	copyPromptBtnRect rect
	copiedUntil       time.Time

	hwnd        uintptr
	arrowCursor uintptr
	handCursor  uintptr
	ready       chan struct{}

	// Message-loop thread-only animation state (no mutex needed).
	anim    popupAnimator
	targetX int32
	targetY int32
	targetW int32
	targetH int32
}

var (
	popupRegistryMu sync.RWMutex
	popupByHwnd     = map[uintptr]*DetailPopup{}
)

func NewDetailPopup(warnPct, critPct float64, autoHideSeconds int, hist *history.Store) *DetailPopup {
	p := &DetailPopup{
		warnPct:         warnPct,
		critPct:         critPct,
		autoHideSeconds: autoHideSeconds,
		history:         hist,
		ready:           make(chan struct{}),
	}
	p.dpi.Store(96)
	go p.runMessageLoop()
	<-p.ready
	return p
}

func (p *DetailPopup) UpdateBehavior(warnPct, critPct float64, autoHideSeconds int) {
	p.mu.Lock()
	p.warnPct = warnPct
	p.critPct = critPct
	p.autoHideSeconds = autoHideSeconds
	p.mu.Unlock()
	if p.hwnd != 0 {
		procPostMessageW.Call(p.hwnd, wmUserRefresh, 0, 0)
	}
}

func (p *DetailPopup) currentDPI() uint32 {
	if d := p.dpi.Load(); d >= 96 {
		return d
	}
	return 96
}

func (p *DetailPopup) sc(px int32) int32 {
	return scalePx(px, p.currentDPI())
}

func (p *DetailPopup) Update(snapshots []model.Snapshot, updatedAt time.Time) {
	p.mu.Lock()
	p.snapshots = snapshots
	p.updatedAt = updatedAt
	p.view.ReconcileSnapshots(snapshots)
	p.mu.Unlock()
	if p.hwnd != 0 {
		procPostMessageW.Call(p.hwnd, wmUserRefresh, 0, 0)
	}
}

// ShowOnHover displays the popup near the hovered tray icon without stealing focus.
func (p *DetailPopup) ShowOnHover(x, y int32) {
	p.mu.Lock()
	p.hoverAnchor = point{X: x, Y: y}
	p.lastHoverAt = time.Now()
	p.mu.Unlock()
	if p.hwnd != 0 {
		procPostMessageW.Call(p.hwnd, wmUserHoverShow, 0, 0)
	}
}

func (p *DetailPopup) Toggle() {
	if p.hwnd != 0 {
		procPostMessageW.Call(p.hwnd, wmUserToggle, 0, 0)
	}
}

func (p *DetailPopup) ShowPinned() {
	if p.hwnd != 0 {
		procPostMessageW.Call(p.hwnd, wmUserShowPinned, 0, 0)
	}
}

func (p *DetailPopup) Hide() {
	if p.hwnd != 0 {
		procShowWindow.Call(p.hwnd, swHide)
		procPostMessageW.Call(p.hwnd, wmUserHide, 0, 0)
	}
}

func (p *DetailPopup) Close() {
	if p.hwnd != 0 {
		procPostMessageW.Call(p.hwnd, wmUserQuit, 0, 0)
	}
}

func (p *DetailPopup) runMessageLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	className, _ := syscall.UTF16PtrFromString("AgentQuotaTrayDetailPopup")
	title, _ := syscall.UTF16PtrFromString("Agent Quota Details")
	arrow, _, _ := procLoadCursorW.Call(0, idcArrow)
	hand, _, _ := procLoadCursorW.Call(0, idcHand)
	p.arrowCursor = arrow
	p.handCursor = hand

	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		LpfnWndProc:   syscall.NewCallback(popupWndProc),
		HCursor:       arrow,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate|wsExLayered,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 350, 220,
		0, 0, 0, 0,
	)

	p.hwnd = hwnd
	popupRegistryMu.Lock()
	popupByHwnd[hwnd] = p
	popupRegistryMu.Unlock()
	close(p.ready)

	var m msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	popupRegistryMu.Lock()
	delete(popupByHwnd, hwnd)
	popupRegistryMu.Unlock()
}

func popupWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) (ret uintptr) {
	defer func() {
		if recover() != nil {
			ret = 0
		}
	}()

	popupRegistryMu.RLock()
	p := popupByHwnd[hwnd]
	popupRegistryMu.RUnlock()

	if p == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
		return ret
	}

	switch message {
	case wmEraseBkgnd:
		// Suppress default background erase; paint() renders via offscreen double-buffer.
		return 1
	case wmMouseMove:
		if p.anim.state == popupAnimHiding {
			p.anim.StartShow(time.Now())
			procSetTimer.Call(hwnd, timerPopupAnim, popupAnimTickMs, 0)
			procSetTimer.Call(hwnd, timerHoverCheck, 150, 0)
		}
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if p.updateHoverItem(x, y) {
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmSetCursor:
		var pt point
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
		if p.isInteractivePoint(pt.X, pt.Y) && p.handCursor != 0 {
			procSetCursor.Call(p.handCursor)
			return 1
		}
		if p.arrowCursor != 0 {
			procSetCursor.Call(p.arrowCursor)
			return 1
		}
	case wmLButtonDown:
		if p.anim.state == popupAnimHiding {
			return 0
		}
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if p.handleClick(x, y) {
			p.repositionAndShow(false, false)
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
	case wmUserHoverShow:
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 || p.anim.state == popupAnimHiding {
			p.mu.Lock()
			p.pinned = false
			p.mu.Unlock()
			p.repositionAndShow(false, true)
			procSetTimer.Call(hwnd, timerHoverCheck, 150, 0)
		}
		return 0
	case wmUserToggle:
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis != 0 && p.anim.state != popupAnimHiding {
			p.beginHide(hwnd)
		} else {
			p.mu.Lock()
			p.pinned = true
			p.pinnedIdleSince = time.Now()
			autoHide := p.autoHideSeconds
			p.mu.Unlock()
			p.repositionAndShow(true, true)
			if autoHide > 0 {
				procSetTimer.Call(hwnd, timerHoverCheck, 150, 0)
			}
		}
		return 0
	case wmUserShowPinned:
		p.mu.Lock()
		p.pinned = true
		p.pinnedIdleSince = time.Now()
		autoHide := p.autoHideSeconds
		p.mu.Unlock()
		p.repositionAndShow(true, true)
		if autoHide > 0 {
			procSetTimer.Call(hwnd, timerHoverCheck, 150, 0)
		}
		return 0
	case wmUserHide:
		// Context menu / explicit hide must dismiss immediately without fade overlap.
		p.hideNow(hwnd)
		return 0
	case wmUserRefresh:
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis != 0 && p.anim.state != popupAnimHiding {
			p.repositionAndShow(false, false)
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmTimer:
		if wParam == timerHoverCheck {
			p.checkHoverLeave(hwnd)
			return 0
		}
		if wParam == timerPopupAnim {
			p.stepAnimation(hwnd)
			return 0
		}
	case wmUserQuit:
		procKillTimer.Call(hwnd, timerHoverCheck)
		procKillTimer.Call(hwnd, timerPopupAnim)
		procDestroyWindow.Call(hwnd)
		procPostQuitMessage.Call(0)
		return 0
	case wmActivate:
		if (wParam & 0xFFFF) == 0 {
			p.beginHide(hwnd)
		}
		return 0
	case wmKeyDown:
		if wParam == vkEscape {
			p.beginHide(hwnd)
		}
		return 0
	case wmPaint:
		p.paint(hwnd)
		return 0
	}

	ret, _, _ = procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func systemAnimationsEnabled() bool {
	var enabled int32 = 1
	r, _, _ := procSystemParametersW.Call(spiGetClientAreaAnim, 0, uintptr(unsafe.Pointer(&enabled)), 0)
	if r == 0 {
		return true
	}
	return enabled != 0
}

func (p *DetailPopup) applyAnimFrame(hwnd uintptr, alpha uint8, offY96 int32) {
	procSetLayeredWindowAttrs.Call(hwnd, 0, uintptr(alpha), lwaAlpha)
	dpi := p.currentDPI()
	y := p.targetY + scalePx(offY96, dpi)
	const (
		swpNoSize     = 0x0001
		swpNoZOrder   = 0x0004
		swpNoActivate = 0x0010
	)
	procSetWindowPos.Call(hwnd, 0, uintptr(p.targetX), uintptr(y), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
}

func (p *DetailPopup) beginHide(hwnd uintptr) {
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 {
		p.hideNow(hwnd)
		return
	}
	if !systemAnimationsEnabled() {
		p.hideNow(hwnd)
		return
	}
	if p.anim.state == popupAnimHiding {
		return
	}
	p.anim.StartHide(time.Now())
	procSetTimer.Call(hwnd, timerPopupAnim, popupAnimTickMs, 0)
}

func (p *DetailPopup) stepAnimation(hwnd uintptr) {
	alpha, offY, doneHiding := p.anim.Step(time.Now())
	if doneHiding {
		p.hideNow(hwnd)
		return
	}
	p.applyAnimFrame(hwnd, alpha, offY)
	if !p.anim.IsAnimating() {
		procKillTimer.Call(hwnd, timerPopupAnim)
	}
}

func (p *DetailPopup) hideNow(hwnd uintptr) {
	procKillTimer.Call(hwnd, timerHoverCheck)
	procKillTimer.Call(hwnd, timerPopupAnim)
	p.anim.SnapHidden()
	procShowWindow.Call(hwnd, swHide)
	p.mu.Lock()
	p.pinned = false
	p.sessionMinHeight = 0
	p.view.Reset()
	p.hoverProviderID = ""
	p.hoverGroupID = ""
	p.itemHits = nil
	p.panelBoxRect = rect{}
	p.copyPromptBtnRect = rect{}
	p.copiedUntil = time.Time{}
	p.mu.Unlock()
}

func (p *DetailPopup) checkHoverLeave(hwnd uintptr) {
	p.mu.RLock()
	pinned := p.pinned
	lastHover := p.lastHoverAt
	anchor := p.hoverAnchor
	autoHideSec := p.autoHideSeconds
	idleSince := p.pinnedIdleSince
	viewKind := p.view.kind
	p.mu.RUnlock()

	var cur point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cur)))

	var rc rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	cursorInside := cur.X >= rc.Left-6 && cur.X <= rc.Right+6 && cur.Y >= rc.Top-6 && cur.Y <= rc.Bottom+6

	if pinned {
		now := time.Now()
		hide, resetIdle := shouldAutoHidePinned(autoHideSec, viewKind, cursorInside, idleSince, now)
		if resetIdle {
			p.mu.Lock()
			p.pinnedIdleSince = now
			p.mu.Unlock()
			return
		}
		if hide {
			p.beginHide(hwnd)
		}
		return
	}

	// Keep visible if cursor is inside the popup window.
	if cursorInside {
		return
	}

	// Keep visible if cursor is still near the tray icon where hover started.
	dx := cur.X - anchor.X
	dy := cur.Y - anchor.Y
	if dx >= -28 && dx <= 28 && dy >= -28 && dy <= 28 {
		return
	}

	// Grace period after last hover event.
	if time.Since(lastHover) < 350*time.Millisecond {
		return
	}

	p.beginHide(hwnd)
}

func (p *DetailPopup) backBtnRect() rect {
	return rect{p.sc(14), p.sc(12), p.sc(82), p.sc(34)}
}

func (p *DetailPopup) helpBtnRect() rect {
	return rect{p.sc(124), p.sc(15), p.sc(142), p.sc(33)}
}

func (p *DetailPopup) errBtnRect() rect {
	return rect{p.sc(148), p.sc(15), p.sc(166), p.sc(33)}
}

func ptInRect(x, y int32, rc rect) bool {
	return x >= rc.Left && x <= rc.Right && y >= rc.Top && y <= rc.Bottom
}

func (p *DetailPopup) hasErrorsLocked() bool {
	for _, s := range p.snapshots {
		if s.Err != "" {
			return true
		}
	}
	return false
}

func (p *DetailPopup) hitTestHeaderButtonLocked(x, y int32) popupViewKind {
	if ptInRect(x, y, p.helpBtnRect()) {
		return viewInfo
	}
	if p.hasErrorsLocked() && ptInRect(x, y, p.errBtnRect()) {
		return viewError
	}
	return viewList
}

func (p *DetailPopup) hitTestItemLocked(x, y int32) (string, string, bool) {
	if p.view.kind != viewList {
		return "", "", false
	}
	for _, hit := range p.itemHits {
		if ptInRect(x, y, hit.rc) {
			return hit.providerID, hit.groupID, true
		}
	}
	return "", "", false
}

func (p *DetailPopup) updateHoverItem(x, y int32) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	pid, gid, ok := p.hitTestItemLocked(x, y)
	if !ok {
		pid, gid = "", ""
	}
	if p.hoverProviderID == pid && p.hoverGroupID == gid {
		return false
	}
	p.hoverProviderID = pid
	p.hoverGroupID = gid
	return true
}

func (p *DetailPopup) isInteractivePoint(x, y int32) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.view.kind == viewDetail && ptInRect(x, y, p.backBtnRect()) {
		return true
	}
	if p.view.kind == viewInfo && p.copyPromptBtnRect.Right > p.copyPromptBtnRect.Left && ptInRect(x, y, p.copyPromptBtnRect) {
		return true
	}
	if p.hitTestHeaderButtonLocked(x, y) != viewList {
		return true
	}
	_, _, ok := p.hitTestItemLocked(x, y)
	return ok
}

func (p *DetailPopup) handleClick(x, y int32) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lastHoverAt = time.Now()
	if p.view.kind == viewDetail && ptInRect(x, y, p.backBtnRect()) {
		p.view.BackToList()
		p.hoverProviderID = ""
		p.hoverGroupID = ""
		return true
	}
	// Clicking "?" or "!" always opens/keeps that panel (never closes it on re-click).
	if target := p.hitTestHeaderButtonLocked(x, y); target != viewList {
		p.view.OpenHeader(target)
		p.hoverProviderID = ""
		p.hoverGroupID = ""
		return true
	}
	// In "?" info panel: support clicking the one-click copy button; clicking outside content box returns to list.
	if p.view.kind == viewInfo {
		if p.copyPromptBtnRect.Right > p.copyPromptBtnRect.Left && ptInRect(x, y, p.copyPromptBtnRect) {
			if copyTextToClipboard(BuildAgentSetupPrompt()) {
				p.copiedUntil = time.Now().Add(3 * time.Second)
			}
			return true
		}
		if p.panelBoxRect.Right > p.panelBoxRect.Left && ptInRect(x, y, p.panelBoxRect) {
			return false
		}
		p.view.BackToList()
		return true
	}
	// In "!" error panel: clicking outside content box returns to list.
	if p.view.kind == viewError {
		if p.panelBoxRect.Right > p.panelBoxRect.Left && ptInRect(x, y, p.panelBoxRect) {
			return false
		}
		p.view.BackToList()
		return true
	}
	if pid, gid, ok := p.hitTestItemLocked(x, y); ok {
		p.view.OpenDetail(pid, gid)
		p.hoverProviderID = ""
		p.hoverGroupID = ""
		return true
	}
	return false
}

func (p *DetailPopup) buildInfoLinesLocked() []string {
	var lines []string
	for _, s := range p.snapshots {
		for _, g := range s.Groups {
			desc := formatInfoDescription(g.Description)
			if desc == "" {
				continue
			}
			lines = append(lines, formatGroupHeadingWithContext(p.snapshots, s, g)+" · "+desc)
		}
	}
	if len(lines) == 0 {
		lines = append(lines, "点击任意条目可查看详情；右键托盘图标可立即刷新或打开配置目录。")
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		lines = append(lines, fmt.Sprintf("当前版本：%s · %s", config.Version, exe))
	} else {
		lines = append(lines, fmt.Sprintf("当前版本：%s", config.Version))
	}
	return lines
}

func (p *DetailPopup) buildErrorLinesLocked() []string {
	var lines []string
	for _, s := range p.snapshots {
		if s.Err != "" {
			name := s.ProviderName
			if lbl := strings.TrimSpace(s.AccountLabel); lbl != "" {
				name += " · " + lbl
			}
			lines = append(lines, fmt.Sprintf("%s: %s", name, s.Err))
		}
	}
	return lines
}

func estimateWrappedLines(text string, maxChars int) int32 {
	if maxChars <= 0 {
		return 1
	}
	n := int32(0)
	for _, r := range text {
		if r > 127 {
			n += 2
		} else {
			n++
		}
	}
	lines := (n + int32(maxChars) - 1) / int32(maxChars)
	if lines < 1 {
		return 1
	}
	return lines
}

func calcBoxHeight(lines []string) int32 {
	if len(lines) == 0 {
		return 0
	}
	h := int32(28)
	for _, line := range lines {
		h += estimateWrappedLines(line, 44)*16 + 4
	}
	return h + 10
}

func (p *DetailPopup) panelHeightLocked() int32 {
	switch p.view.kind {
	case viewInfo:
		// Reserve space for the one-click "copy Agent setup prompt" button inside info panel.
		return calcBoxHeight(p.buildInfoLinesLocked()) + 38
	case viewError:
		return calcBoxHeight(p.buildErrorLinesLocked())
	case viewDetail:
		s, g, ok := findSnapshotGroup(p.snapshots, p.view.detailProviderID, p.view.detailGroupID)
		if !ok {
			return 0
		}
		trendH := int32(0)
		if p.history != nil {
			samples := p.history.Query(s.ProviderID, g.ID, 24*time.Hour, time.Now())
			trend := history.Analyze(samples, time.Now())
			if trend.HasChart {
				trendH = 96
			} else {
				trendH = 26
			}
		}
		metaLines := buildDetailMetaLines(s, g, time.Now())
		return 28 + int32(len(g.Buckets))*24 + 8 + trendH + calcBoxHeight(metaLines)
	default:
		return 0
	}
}

func (p *DetailPopup) calcHeight() int32 {
	p.mu.Lock()
	defer p.mu.Unlock()

	listH := int32(52)
	groupCount := 0
	for _, s := range p.snapshots {
		if len(s.Groups) == 0 && s.Err == "" {
			if s.FetchedAt.IsZero() {
				listH += 24
			}
			continue
		}
		for _, g := range s.Groups {
			groupCount++
			listH += 24 + int32(len(g.Buckets))*24 + 10
		}
	}
	if groupCount == 0 {
		listH += 36
	}
	listH += 14

	h := listH
	if p.view.kind != viewList {
		panelH := int32(52) + p.panelHeightLocked() + 14
		if panelH > h {
			h = panelH
		}
	}
	if h < 120 {
		h = 120
	}
	if h > 680 {
		h = 680
	}
	// Never shrink within the same open session so top-bar clicks ("?", "!", "← 返回")
	// never drop the popup below the cursor and trigger accidental hover-leave dismissal.
	if p.sessionMinHeight > h {
		h = p.sessionMinHeight
	} else {
		p.sessionMinHeight = h
	}
	return h
}

func (p *DetailPopup) repositionAndShow(activate, animate bool) {
	dpi := getWindowDPI(p.hwnd)
	p.dpi.Store(dpi)

	width := scalePx(350, dpi)
	height := scalePx(p.calcHeight(), dpi)

	var wa rect
	procSystemParametersW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)

	p.mu.RLock()
	anchor := p.hoverAnchor
	p.mu.RUnlock()

	margin := scalePx(12, dpi)
	offset := scalePx(28, dpi)
	x := wa.Right - width - margin
	y := wa.Bottom - height - margin

	// If triggered from the tray overflow flyout (above the taskbar), position the popup
	// above the hovered icon so it never covers the tray icon or overflow panel.
	if anchor.Y > 0 && anchor.Y < wa.Bottom {
		aboveY := anchor.Y - height - offset
		if aboveY >= wa.Top+margin {
			y = aboveY
		} else {
			// Fallback to the left of the overflow icon if not enough space above.
			x = anchor.X - width - offset
		}
	}

	if x < wa.Left+margin {
		x = wa.Left + margin
	}
	if y < wa.Top+margin {
		y = wa.Top + margin
	}

	p.targetX = x
	p.targetY = y
	p.targetW = width
	p.targetH = height

	showY := y
	if animate && systemAnimationsEnabled() {
		now := time.Now()
		p.anim.StartShow(now)
		alpha, offY, _ := p.anim.Step(now)
		procSetLayeredWindowAttrs.Call(p.hwnd, 0, uintptr(alpha), lwaAlpha)
		showY = y + scalePx(offY, dpi)
		procSetTimer.Call(p.hwnd, timerPopupAnim, popupAnimTickMs, 0)
	} else if !p.anim.IsAnimating() {
		p.anim.SnapVisible()
		procSetLayeredWindowAttrs.Call(p.hwnd, 0, 255, lwaAlpha)
	}

	const swpNoActivate = 0x0010
	const swpShowWindow = 0x0040
	flags := uintptr(swpShowWindow)
	if !activate {
		flags |= swpNoActivate
	}
	procSetWindowPos.Call(p.hwnd, ^uintptr(0), uintptr(x), uintptr(showY), uintptr(width), uintptr(height), flags)
	if activate {
		procShowWindow.Call(p.hwnd, 5)
		procSetForegroundWnd.Call(p.hwnd)
	} else {
		procShowWindow.Call(p.hwnd, swShowNA)
	}
	procUpdateWindow.Call(p.hwnd)
	procInvalidateRect.Call(p.hwnd, 0, 0)
}

func rgb(r, g, b uint8) uintptr {
	return uintptr(uint32(r) | uint32(g)<<8 | uint32(b)<<16)
}

func (p *DetailPopup) paint(hwnd uintptr) {
	var ps paintStruct
	screenHDC, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	w := ps.RcPaint.Right
	h := ps.RcPaint.Bottom
	if w <= 0 || h <= 0 {
		return
	}

	// Offscreen double-buffering to eliminate flicker on hover highlight and view switches.
	hdc := screenHDC
	memDC, _, _ := procCreateCompatibleDC.Call(screenHDC)
	var memBmp, oldBmp uintptr
	if memDC != 0 {
		memBmp, _, _ = procCreateCompatibleBmp.Call(screenHDC, uintptr(w), uintptr(h))
		if memBmp != 0 {
			oldBmp, _, _ = procSelectObject.Call(memDC, memBmp)
			hdc = memDC
			defer func() {
				procBitBlt.Call(screenHDC, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, srccopy)
				procSelectObject.Call(memDC, oldBmp)
				procDeleteObject.Call(memBmp)
				procDeleteDC.Call(memDC)
			}()
		} else {
			procDeleteDC.Call(memDC)
		}
	}

	dpi := getWindowDPI(hwnd)
	p.dpi.Store(dpi)
	sc := func(px int32) int32 { return scalePx(px, dpi) }

	bgBrush, _, _ := procCreateSolidBrush.Call(rgb(24, 24, 27))
	borderPen, _, _ := procCreatePen.Call(psSolid, 1, rgb(63, 63, 70))
	oldBrush, _, _ := procSelectObject.Call(hdc, bgBrush)
	oldPen, _, _ := procSelectObject.Call(hdc, borderPen)
	fullRc := rect{0, 0, w, h}
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&fullRc)), bgBrush)
	procRoundRect.Call(hdc, 0, 0, uintptr(w), uintptr(h), uintptr(sc(10)), uintptr(sc(10)))
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
	procDeleteObject.Call(bgBrush)
	procDeleteObject.Call(borderPen)

	procSetBkMode.Call(hdc, transparentBk)

	fontTitle := createFont(sc(16), 700)
	fontGroup := createFont(sc(14), 600)
	fontBody := createFont(sc(13), 400)
	fontSmall := createFont(sc(12), 400)
	defer procDeleteObject.Call(fontTitle)
	defer procDeleteObject.Call(fontGroup)
	defer procDeleteObject.Call(fontBody)
	defer procDeleteObject.Call(fontSmall)

	p.mu.RLock()
	snaps := p.snapshots
	updatedAt := p.updatedAt
	warnPct := p.warnPct
	critPct := p.critPct
	view := p.view
	hoverPID := p.hoverProviderID
	hoverGID := p.hoverGroupID
	hasErr := p.hasErrorsLocked()
	infoLines := p.buildInfoLinesLocked()
	errLines := p.buildErrorLinesLocked()
	copied := time.Now().Before(p.copiedUntil)
	p.mu.RUnlock()

	if view.kind == viewDetail {
		drawBadgeButton(hdc, fontSmall, "← 返回", p.backBtnRect(), rgb(39, 39, 46), rgb(228, 228, 231), sc(9))
	} else {
		procSelectObject.Call(hdc, fontTitle)
		procSetTextColor.Call(hdc, rgb(244, 244, 245))
		drawText(hdc, "Agent Quota", rect{sc(16), sc(12), sc(120), sc(36)}, dtLeft|dtSingleLine|dtVCenter)
	}

	// Header "?" info button
	helpRc := p.helpBtnRect()
	helpBg := rgb(39, 39, 42)
	helpFg := rgb(161, 161, 170)
	if view.kind == viewInfo {
		helpBg = rgb(37, 99, 235)
		helpFg = rgb(255, 255, 255)
	}
	drawBadgeButton(hdc, fontSmall, "?", helpRc, helpBg, helpFg, sc(9))

	// Header "!" error button (only shown when errors exist)
	if hasErr {
		errRc := p.errBtnRect()
		errBg := rgb(127, 29, 29)
		errFg := rgb(252, 165, 165)
		if view.kind == viewError {
			errBg = rgb(220, 38, 38)
			errFg = rgb(255, 255, 255)
		}
		drawBadgeButton(hdc, fontSmall, "!", errRc, errBg, errFg, sc(9))
	}

	procSelectObject.Call(hdc, fontSmall)
	procSetTextColor.Call(hdc, rgb(161, 161, 170))
	timeStr := "--:--:--"
	if !updatedAt.IsZero() {
		timeStr = updatedAt.Local().Format("15:04:05")
	}
	drawText(hdc, "更新 "+timeStr, rect{w - sc(115), sc(14), w - sc(16), sc(36)}, dtRight|dtSingleLine|dtVCenter)

	divBrush, _, _ := procCreateSolidBrush.Call(rgb(39, 39, 42))
	divRc := rect{sc(16), sc(42), w - sc(16), sc(43)}
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&divRc)), divBrush)
	procDeleteObject.Call(divBrush)

	y := sc(52)
	if view.kind == viewInfo {
		boxRc, nextY := drawDetailBoxWithRect(hdc, fontSmall, "说明（点击空白处返回）", infoLines, y, w, dpi, sc(36), rgb(32, 34, 42), rgb(63, 72, 94), rgb(147, 197, 253), rgb(212, 212, 216))
		btnTop := boxRc.Bottom - sc(32)
		btnRc := rect{sc(24), btnTop, w - sc(24), boxRc.Bottom - sc(8)}
		btnLabel := "复制「接入新 Agent」一键提示词"
		btnBg := rgb(37, 99, 235)
		btnFg := rgb(255, 255, 255)
		if copied {
			btnLabel = "✓ 已复制！直接粘贴到目标 Agent 即可"
			btnBg = rgb(22, 163, 74)
		}
		drawBadgeButton(hdc, fontSmall, btnLabel, btnRc, btnBg, btnFg, sc(6))
		_ = nextY
		p.mu.Lock()
		p.panelBoxRect = boxRc
		p.copyPromptBtnRect = btnRc
		p.mu.Unlock()
		return
	}
	if view.kind == viewError {
		boxRc, _ := drawDetailBoxWithRect(hdc, fontSmall, "当前问题（点击空白处返回）", errLines, y, w, dpi, 0, rgb(48, 22, 24), rgb(127, 29, 29), rgb(252, 165, 165), rgb(254, 202, 202))
		p.mu.Lock()
		p.panelBoxRect = boxRc
		p.copyPromptBtnRect = rect{}
		p.mu.Unlock()
		return
	}
	p.mu.Lock()
	p.panelBoxRect = rect{}
	p.copyPromptBtnRect = rect{}
	p.mu.Unlock()
	if view.kind == viewDetail {
		if s, g, ok := findSnapshotGroup(snaps, view.detailProviderID, view.detailGroupID); ok {
			title := formatGroupHeadingWithContext(snaps, s, g)
			if s.Stale {
				title += " (缓存)"
			}
			badge := resolveSourceBadge(s)
			titleRight := w - sc(16)
			if badge != "" {
				badgeRc := rect{w - sc(58), y + sc(1), w - sc(16), y + sc(19)}
				drawBadgeButton(hdc, fontSmall, badge, badgeRc, rgb(39, 39, 48), rgb(161, 161, 170), sc(9))
				titleRight = w - sc(64)
			}
			procSelectObject.Call(hdc, fontGroup)
			procSetTextColor.Call(hdc, rgb(244, 244, 245))
			drawText(hdc, title, rect{sc(16), y, titleRight, y + sc(22)}, dtLeft|dtSingleLine|dtVCenter|dtEndEllipsis)
			y += sc(28)

			for _, b := range g.Buckets {
				p.drawBucketRow(hdc, fontBody, fontSmall, b, y, w, dpi, warnPct, critPct)
				y += sc(24)
			}
			y += sc(8)

			if p.history != nil {
				samples := p.history.Query(s.ProviderID, g.ID, 24*time.Hour, time.Now())
				trend := history.Analyze(samples, time.Now())
				y = drawTrendSection(hdc, fontSmall, trend, y, w, dpi)
			}

			metaLines := buildDetailMetaLines(s, g, time.Now())
			boxBg := rgb(32, 34, 42)
			boxBorder := rgb(63, 72, 94)
			boxTitleColor := rgb(147, 197, 253)
			if s.Err != "" {
				boxBg = rgb(44, 26, 28)
				boxBorder = rgb(127, 29, 29)
				boxTitleColor = rgb(252, 165, 165)
			}
			drawDetailBox(hdc, fontSmall, "详细信息", metaLines, y, w, dpi, boxBg, boxBorder, boxTitleColor, rgb(212, 212, 216))
			return
		}
	}

	var hits []popupItemHit
	hasRows := false
	for _, s := range snaps {
		if len(s.Groups) == 0 && s.Err == "" {
			if s.FetchedAt.IsZero() {
				hasRows = true
				procSelectObject.Call(hdc, fontSmall)
				procSetTextColor.Call(hdc, rgb(161, 161, 170))
				drawText(hdc, s.ProviderName+" · 正在拉取...", rect{sc(16), y, w - sc(16), y + sc(20)}, dtLeft|dtSingleLine|dtVCenter|dtEndEllipsis)
				y += sc(24)
			}
			continue
		}
		for _, g := range s.Groups {
			hasRows = true
			cardTop := y - sc(3)
			cardBottom := y + sc(22) + int32(len(g.Buckets))*sc(24) + sc(3)
			cardRc := rect{sc(10), cardTop, w - sc(10), cardBottom}
			hits = append(hits, popupItemHit{
				providerID: s.ProviderID,
				groupID:    g.ID,
				rc:         cardRc,
			})

			isHovered := s.ProviderID == hoverPID && g.ID == hoverGID
			if isHovered {
				hoverBrush, _, _ := procCreateSolidBrush.Call(rgb(36, 36, 44))
				hoverPen, _, _ := procCreatePen.Call(psSolid, 1, rgb(52, 52, 62))
				oldB, _, _ := procSelectObject.Call(hdc, hoverBrush)
				oldP, _, _ := procSelectObject.Call(hdc, hoverPen)
				procRoundRect.Call(hdc, uintptr(cardRc.Left), uintptr(cardRc.Top), uintptr(cardRc.Right), uintptr(cardRc.Bottom), uintptr(sc(6)), uintptr(sc(6)))
				procSelectObject.Call(hdc, oldB)
				procSelectObject.Call(hdc, oldP)
				procDeleteObject.Call(hoverBrush)
				procDeleteObject.Call(hoverPen)
			}

			procSelectObject.Call(hdc, fontGroup)
			procSetTextColor.Call(hdc, rgb(228, 228, 231))
			title := formatGroupHeadingWithContext(snaps, s, g)
			if s.Stale {
				title += " (缓存)"
			}
			drawText(hdc, title, rect{sc(16), y, w - sc(30), y + sc(20)}, dtLeft|dtSingleLine|dtVCenter|dtEndEllipsis)
			if isHovered {
				procSelectObject.Call(hdc, fontSmall)
				procSetTextColor.Call(hdc, rgb(161, 161, 170))
				drawText(hdc, "›", rect{w - sc(28), y, w - sc(16), y + sc(20)}, dtRight|dtSingleLine|dtVCenter)
			}
			y += sc(22)

			for _, b := range g.Buckets {
				p.drawBucketRow(hdc, fontBody, fontSmall, b, y, w, dpi, warnPct, critPct)
				y += sc(24)
			}
			y += sc(8)
		}
	}

	p.mu.Lock()
	p.itemHits = hits
	p.mu.Unlock()

	if !hasRows {
		procSelectObject.Call(hdc, fontBody)
		procSetTextColor.Call(hdc, rgb(161, 161, 170))
		drawText(hdc, "正在拉取配额数据...", rect{sc(16), y, w - sc(16), y + sc(24)}, dtLeft|dtSingleLine|dtVCenter)
	}
}

func drawBadgeButton(hdc, font uintptr, label string, rc rect, bgColor, fgColor uintptr, radius int32) {
	brush, _, _ := procCreateSolidBrush.Call(bgColor)
	pen, _, _ := procCreatePen.Call(psSolid, 1, bgColor)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	procRoundRect.Call(hdc, uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right), uintptr(rc.Bottom), uintptr(radius), uintptr(radius))
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)

	procSelectObject.Call(hdc, font)
	procSetTextColor.Call(hdc, fgColor)
	drawText(hdc, label, rc, dtCenter|dtSingleLine|dtVCenter)
}

func drawTrendSection(hdc, font uintptr, trend history.TrendSummary, y, w int32, dpi uint32) int32 {
	sc := func(px int32) int32 { return scalePx(px, dpi) }
	if !trend.HasChart {
		procSelectObject.Call(hdc, font)
		procSetTextColor.Call(hdc, rgb(140, 140, 152))
		drawText(hdc, trend.SummaryText, rect{sc(16), y, w - sc(16), y + sc(18)}, dtLeft|dtSingleLine|dtVCenter|dtEndEllipsis)
		return y + sc(26)
	}

	boxH := sc(88)
	rc := rect{sc(16), y, w - sc(16), y + boxH}
	brush, _, _ := procCreateSolidBrush.Call(rgb(30, 32, 38))
	pen, _, _ := procCreatePen.Call(psSolid, 1, rgb(52, 56, 68))
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	procRoundRect.Call(hdc, uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right), uintptr(rc.Bottom), uintptr(sc(8)), uintptr(sc(8)))
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)

	// Header row: sample count + burn rate / ETA summary
	procSelectObject.Call(hdc, font)
	procSetTextColor.Call(hdc, rgb(161, 161, 170))
	drawText(hdc, fmt.Sprintf("24h 走势 (%d点)", trend.SampleCount), rect{sc(24), y + sc(5), sc(118), y + sc(21)}, dtLeft|dtSingleLine|dtVCenter)

	procSetTextColor.Call(hdc, rgb(147, 197, 253))
	drawText(hdc, trend.SummaryText, rect{sc(118), y + sc(5), w - sc(24), y + sc(21)}, dtRight|dtSingleLine|dtVCenter|dtEndEllipsis)

	// Plot bounds with left Y-axis labels and bottom X-axis time/delta row.
	plotLeft := sc(62)
	plotRight := w - sc(24)
	plotTop := y + sc(26)
	plotBottom := y + boxH - sc(22)
	plotW := plotRight - plotLeft
	plotH := plotBottom - plotTop

	if plotW > 4 && plotH > 4 && len(trend.Points) >= 2 {
		minV, maxV := trend.MinVal, trend.MaxVal
		if trend.Kind == model.MetricPercent {
			if minV > 0 {
				minV = 0
			}
			if maxV < 100 {
				maxV = 100
			}
		}
		span := maxV - minV
		if span < 0.001 {
			span = 1
		}

		// Subtle horizontal reference grid lines (top / mid / bottom).
		gridPen, _, _ := procCreatePen.Call(psSolid, 1, rgb(44, 48, 60))
		prevGridPen, _, _ := procSelectObject.Call(hdc, gridPen)
		for _, gy := range []int32{plotTop, (plotTop + plotBottom) / 2, plotBottom} {
			procMoveToEx.Call(hdc, uintptr(plotLeft), uintptr(gy), 0)
			procLineTo.Call(hdc, uintptr(plotRight), uintptr(gy))
		}
		procSelectObject.Call(hdc, prevGridPen)
		procDeleteObject.Call(gridPen)

		// Y-axis max / min labels on the left.
		procSelectObject.Call(hdc, font)
		procSetTextColor.Call(hdc, rgb(120, 124, 138))
		drawText(hdc, formatTrendValue(maxV, trend.Kind, trend.Currency), rect{sc(22), plotTop - sc(6), plotLeft - sc(4), plotTop + sc(8)}, dtRight|dtSingleLine|dtVCenter)
		drawText(hdc, formatTrendValue(minV, trend.Kind, trend.Currency), rect{sc(22), plotBottom - sc(8), plotLeft - sc(4), plotBottom + sc(6)}, dtRight|dtSingleLine|dtVCenter)

		// Sparkline polyline.
		lineWidth := sc(2)
		if lineWidth < 1 {
			lineWidth = 1
		}
		linePen, _, _ := procCreatePen.Call(psSolid, uintptr(lineWidth), rgb(56, 189, 248))
		prevPen, _, _ := procSelectObject.Call(hdc, linePen)
		n := len(trend.Points)
		var lastX, lastY int32
		for i, v := range trend.Points {
			px := plotLeft + int32(math.Round(float64(plotW)*float64(i)/float64(n-1)))
			norm := (v - minV) / span
			py := plotBottom - int32(math.Round(float64(plotH)*norm))
			if i == 0 {
				procMoveToEx.Call(hdc, uintptr(px), uintptr(py), 0)
			} else {
				procLineTo.Call(hdc, uintptr(px), uintptr(py))
			}
			lastX, lastY = px, py
		}
		procSelectObject.Call(hdc, prevPen)
		procDeleteObject.Call(linePen)

		// Highlight latest data point dot.
		dotR := sc(2)
		if dotR < 2 {
			dotR = 2
		}
		dotBrush, _, _ := procCreateSolidBrush.Call(rgb(56, 189, 248))
		dotRc := rect{lastX - dotR, lastY - dotR, lastX + dotR, lastY + dotR}
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&dotRc)), dotBrush)
		procDeleteObject.Call(dotBrush)

		// Bottom row: start time (left), net delta (center), end time (right).
		now := time.Now()
		axisY := plotBottom + sc(4)
		axisBottom := y + boxH - sc(4)
		procSelectObject.Call(hdc, font)
		procSetTextColor.Call(hdc, rgb(120, 124, 138))
		drawText(hdc, formatTrendTimeLabel(trend.StartTime, now), rect{plotLeft, axisY, plotLeft + sc(78), axisBottom}, dtLeft|dtSingleLine|dtVCenter)
		drawText(hdc, formatTrendTimeLabel(trend.EndTime, now), rect{plotRight - sc(78), axisY, plotRight, axisBottom}, dtRight|dtSingleLine|dtVCenter)

		deltaColor := rgb(161, 161, 170)
		if trend.DeltaVal < -0.05 {
			deltaColor = rgb(245, 158, 11)
		} else if trend.DeltaVal > 0.05 {
			deltaColor = rgb(34, 197, 94)
		}
		procSetTextColor.Call(hdc, deltaColor)
		drawText(hdc, formatTrendDelta(trend.DeltaVal, trend.Kind, trend.Currency), rect{plotLeft + sc(70), axisY, plotRight - sc(70), axisBottom}, dtCenter|dtSingleLine|dtVCenter|dtEndEllipsis)
	}

	return y + boxH + sc(8)
}

func drawDetailBox(hdc, font uintptr, title string, lines []string, y, w int32, dpi uint32, bgColor, borderColor, titleColor, textColor uintptr) int32 {
	_, nextY := drawDetailBoxWithRect(hdc, font, title, lines, y, w, dpi, 0, bgColor, borderColor, titleColor, textColor)
	return nextY
}

func drawDetailBoxWithRect(hdc, font uintptr, title string, lines []string, y, w int32, dpi uint32, extraBottomPx int32, bgColor, borderColor, titleColor, textColor uintptr) (rect, int32) {
	sc := func(px int32) int32 { return scalePx(px, dpi) }
	boxH := sc(28) + extraBottomPx
	for _, line := range lines {
		boxH += estimateWrappedLines(line, 44)*sc(16) + sc(4)
	}
	rc := rect{sc(16), y, w - sc(16), y + boxH}

	brush, _, _ := procCreateSolidBrush.Call(bgColor)
	pen, _, _ := procCreatePen.Call(psSolid, 1, borderColor)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	procRoundRect.Call(hdc, uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right), uintptr(rc.Bottom), uintptr(sc(8)), uintptr(sc(8)))
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)

	procSelectObject.Call(hdc, font)
	procSetTextColor.Call(hdc, titleColor)
	drawText(hdc, title, rect{sc(24), y + sc(6), w - sc(24), y + sc(22)}, dtLeft|dtSingleLine|dtVCenter)

	procSetTextColor.Call(hdc, textColor)
	cy := y + sc(24)
	for _, line := range lines {
		lh := estimateWrappedLines(line, 44) * sc(16)
		drawText(hdc, line, rect{sc(24), cy, w - sc(24), cy + lh + sc(2)}, dtLeft|dtWordBreak)
		cy += lh + sc(4)
	}
	return rc, y + boxH + sc(10)
}

func (p *DetailPopup) drawBucketRow(hdc, fontBody, fontSmall uintptr, b model.Bucket, y, w int32, dpi uint32, warnPct, critPct float64) {
	sc := func(px int32) int32 { return scalePx(px, dpi) }
	label := b.Label
	if label == "" {
		label = string(b.Window)
		if b.Window == model.WindowWeekly {
			label = "周"
		} else if b.Window == model.WindowBalance {
			label = "余额"
		}
	}

	procSelectObject.Call(hdc, fontBody)
	procSetTextColor.Call(hdc, rgb(161, 161, 170))
	drawText(hdc, label, rect{sc(16), y, sc(58), y + sc(20)}, dtLeft|dtSingleLine|dtVCenter)

	switch b.EffectiveKind() {
	case model.MetricCurrency:
		valColor := rgb(34, 197, 94)
		if b.Window != model.WindowBalance {
			valColor = rgb(212, 212, 216)
		} else if b.Balance <= 0 {
			valColor = rgb(239, 68, 68)
		}
		procSelectObject.Call(hdc, fontBody)
		procSetTextColor.Call(hdc, valColor)
		drawText(hdc, formatCurrency(b.Currency, b.Balance), rect{sc(64), y, w - sc(16), y + sc(20)}, dtRight|dtSingleLine|dtVCenter)
		return
	case model.MetricTokens:
		procSelectObject.Call(hdc, fontBody)
		procSetTextColor.Call(hdc, rgb(244, 244, 245))
		drawText(hdc, formatTokenCount(b.TokenCount), rect{sc(64), y, w - sc(16), y + sc(20)}, dtRight|dtSingleLine|dtVCenter)
		return
	}

	barLeft := sc(52)
	barRight := w - sc(140)
	barTop := y + sc(6)
	barBottom := y + sc(14)

	trackBrush, _, _ := procCreateSolidBrush.Call(rgb(39, 39, 42))
	trackRc := rect{barLeft, barTop, barRight, barBottom}
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&trackRc)), trackBrush)
	procDeleteObject.Call(trackBrush)

	pct := model.ClampPercent(b.RemainingPercent)
	fillW := int32(math.Round(float64(barRight-barLeft) * pct / 100.0))
	fillColor := rgb(34, 197, 94)
	if pct < critPct {
		fillColor = rgb(239, 68, 68)
	} else if pct < warnPct {
		fillColor = rgb(245, 158, 11)
	}
	if fillW > 0 {
		fillBrush, _, _ := procCreateSolidBrush.Call(fillColor)
		fillRc := rect{barLeft, barTop, barLeft + fillW, barBottom}
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&fillRc)), fillBrush)
		procDeleteObject.Call(fillBrush)
	}

	procSelectObject.Call(hdc, fontBody)
	procSetTextColor.Call(hdc, rgb(244, 244, 245))
	pctStr := fmt.Sprintf("%.0f%%", math.Round(pct))
	drawText(hdc, pctStr, rect{barRight + sc(8), y, barRight + sc(46), y + sc(20)}, dtRight|dtSingleLine|dtVCenter)

	procSelectObject.Call(hdc, fontSmall)
	procSetTextColor.Call(hdc, rgb(161, 161, 170))
	cd := formatCountdown(b.ResetAt)
	drawText(hdc, cd, rect{barRight + sc(50), y, w - sc(16), y + sc(20)}, dtRight|dtSingleLine|dtVCenter)
}

func formatCountdown(resetAt *time.Time) string {
	if resetAt == nil {
		return "未消耗"
	}
	d := time.Until(*resetAt)
	if d <= 0 {
		return "已重置"
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}

func createFont(height, weight int32) uintptr {
	face, _ := syscall.UTF16PtrFromString("Segoe UI")
	h, _, _ := procCreateFontW.Call(
		uintptr(uint32(-height)), 0, 0, 0,
		uintptr(weight), 0, 0, 0,
		1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(face)),
	)
	return h
}

func drawText(hdc uintptr, text string, rc rect, flags uint32) {
	u16, _ := syscall.UTF16FromString(text)
	if len(u16) == 0 {
		return
	}
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&rc)), uintptr(flags|dtNoPrefix))
}
