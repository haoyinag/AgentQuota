package tray

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/haoyinag/agent-quota/internal/model"
)

var (
	user32  = syscall.NewLazyDLL("user32.dll")
	gdi32   = syscall.NewLazyDLL("gdi32.dll")
	shell32 = syscall.NewLazyDLL("shell32.dll")

	procRegisterClassExW  = user32.NewProc("RegisterClassExW")
	procCreateWindowExW   = user32.NewProc("CreateWindowExW")
	procShowWindow        = user32.NewProc("ShowWindow")
	procUpdateWindow      = user32.NewProc("UpdateWindow")
	procSetForegroundWnd  = user32.NewProc("SetForegroundWindow")
	procSetWindowPos      = user32.NewProc("SetWindowPos")
	procGetWindowRect     = user32.NewProc("GetWindowRect")
	procGetCursorPos      = user32.NewProc("GetCursorPos")
	procLoadCursorW       = user32.NewProc("LoadCursorW")
	procSetCursor         = user32.NewProc("SetCursor")
	procScreenToClient    = user32.NewProc("ScreenToClient")
	procGetMessageW       = user32.NewProc("GetMessageW")
	procTranslateMessage  = user32.NewProc("TranslateMessage")
	procDispatchMessageW  = user32.NewProc("DispatchMessageW")
	procPostMessageW      = user32.NewProc("PostMessageW")
	procPostQuitMessage   = user32.NewProc("PostQuitMessage")
	procDefWindowProcW    = user32.NewProc("DefWindowProcW")
	procBeginPaint        = user32.NewProc("BeginPaint")
	procEndPaint          = user32.NewProc("EndPaint")
	procInvalidateRect    = user32.NewProc("InvalidateRect")
	procSystemParametersW = user32.NewProc("SystemParametersInfoW")
	procFillRect          = user32.NewProc("FillRect")
	procDrawTextW         = user32.NewProc("DrawTextW")
	procIsWindowVisible   = user32.NewProc("IsWindowVisible")
	procDestroyWindow     = user32.NewProc("DestroyWindow")
	procSetTimer          = user32.NewProc("SetTimer")
	procKillTimer         = user32.NewProc("KillTimer")

	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	procCreatePen        = gdi32.NewProc("CreatePen")
	procSelectObject     = gdi32.NewProc("SelectObject")
	procDeleteObject     = gdi32.NewProc("DeleteObject")
	procSetBkMode        = gdi32.NewProc("SetBkMode")
	procSetTextColor     = gdi32.NewProc("SetTextColor")
	procCreateFontW      = gdi32.NewProc("CreateFontW")
	procRoundRect        = gdi32.NewProc("RoundRect")
)

const (
	wsPopup          = 0x80000000
	wsExTopmost      = 0x00000008
	wsExToolWin      = 0x00000080
	wsExNoActivate   = 0x08000000
	swHide           = 0
	swShowNA         = 8
	wmPaint          = 0x000F
	wmActivate       = 0x0006
	wmKeyDown        = 0x0100
	wmLButtonDown    = 0x0201
	wmSetCursor      = 0x0020
	wmTimer          = 0x0113
	wmUserToggle     = 0x0400 + 1
	wmUserRefresh    = 0x0400 + 2
	wmUserQuit       = 0x0400 + 3
	wmUserHoverShow  = 0x0400 + 4
	wmUserHide       = 0x0400 + 5
	wmUserShowPinned = 0x0400 + 6
	vkEscape         = 0x1B
	idcArrow         = 32512
	idcHand          = 32649
	spiGetWorkArea   = 0x0030
	transparentBk    = 1
	dtLeft           = 0x00000000
	dtCenter         = 0x00000001
	dtRight          = 0x00000002
	dtWordBreak      = 0x00000010
	dtSingleLine     = 0x00000020
	dtVCenter        = 0x00000004
	dtEndEllipsis    = 0x00008000
	dtNoPrefix       = 0x00000800
	psSolid          = 0
	timerHoverCheck  = 1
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
	mu        sync.RWMutex
	snapshots []model.Snapshot
	updatedAt time.Time
	warnPct   float64
	critPct   float64

	hoverAnchor point
	lastHoverAt time.Time
	pinned      bool
	view        popupViewState

	hoverProviderID string
	hoverGroupID    string
	itemHits        []popupItemHit

	hwnd        uintptr
	arrowCursor uintptr
	handCursor  uintptr
	ready       chan struct{}
}

var (
	popupRegistryMu sync.RWMutex
	popupByHwnd     = map[uintptr]*DetailPopup{}
)

func NewDetailPopup(warnPct, critPct float64) *DetailPopup {
	p := &DetailPopup{
		warnPct: warnPct,
		critPct: critPct,
		ready:   make(chan struct{}),
	}
	go p.runMessageLoop()
	<-p.ready
	return p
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
		wsExTopmost|wsExToolWin|wsExNoActivate,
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

func popupWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	popupRegistryMu.RLock()
	p := popupByHwnd[hwnd]
	popupRegistryMu.RUnlock()

	if p == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
		return ret
	}

	switch message {
	case wmMouseMove:
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if p.updateHoverItem(x, y) {
			procInvalidateRect.Call(hwnd, 0, 1)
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
		x := int32(int16(lParam & 0xFFFF))
		y := int32(int16((lParam >> 16) & 0xFFFF))
		if p.handleClick(x, y) {
			p.repositionAndShow(false)
			procInvalidateRect.Call(hwnd, 0, 1)
			return 0
		}
	case wmUserHoverShow:
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			p.mu.Lock()
			p.pinned = false
			p.mu.Unlock()
			p.repositionAndShow(false)
			procSetTimer.Call(hwnd, timerHoverCheck, 150, 0)
		}
		return 0
	case wmUserToggle:
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis != 0 {
			p.hideNow(hwnd)
		} else {
			p.mu.Lock()
			p.pinned = true
			p.mu.Unlock()
			p.repositionAndShow(true)
		}
		return 0
	case wmUserShowPinned:
		p.mu.Lock()
		p.pinned = true
		p.mu.Unlock()
		p.repositionAndShow(true)
		return 0
	case wmUserHide:
		p.hideNow(hwnd)
		return 0
	case wmUserRefresh:
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis != 0 {
			p.repositionAndShow(false)
			procInvalidateRect.Call(hwnd, 0, 1)
		}
		return 0
	case wmTimer:
		if wParam == timerHoverCheck {
			p.checkHoverLeave(hwnd)
			return 0
		}
	case wmUserQuit:
		procKillTimer.Call(hwnd, timerHoverCheck)
		procDestroyWindow.Call(hwnd)
		procPostQuitMessage.Call(0)
		return 0
	case wmActivate:
		if (wParam & 0xFFFF) == 0 {
			p.hideNow(hwnd)
		}
		return 0
	case wmKeyDown:
		if wParam == vkEscape {
			p.hideNow(hwnd)
		}
		return 0
	case wmPaint:
		p.paint(hwnd)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func (p *DetailPopup) hideNow(hwnd uintptr) {
	procKillTimer.Call(hwnd, timerHoverCheck)
	procShowWindow.Call(hwnd, swHide)
	p.mu.Lock()
	p.pinned = false
	p.view.Reset()
	p.hoverProviderID = ""
	p.hoverGroupID = ""
	p.itemHits = nil
	p.mu.Unlock()
}

func (p *DetailPopup) checkHoverLeave(hwnd uintptr) {
	p.mu.RLock()
	pinned := p.pinned
	lastHover := p.lastHoverAt
	anchor := p.hoverAnchor
	p.mu.RUnlock()

	if pinned {
		return
	}

	var cur point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cur)))

	// Keep visible if cursor is inside the popup window.
	var rc rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	if cur.X >= rc.Left-6 && cur.X <= rc.Right+6 && cur.Y >= rc.Top-6 && cur.Y <= rc.Bottom+6 {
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

	p.hideNow(hwnd)
}

func (p *DetailPopup) backBtnRect() rect {
	return rect{14, 12, 82, 34}
}

func (p *DetailPopup) helpBtnRect() rect {
	return rect{124, 15, 142, 33}
}

func (p *DetailPopup) errBtnRect() rect {
	return rect{148, 15, 166, 33}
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
	if p.hitTestHeaderButtonLocked(x, y) != viewList {
		return true
	}
	_, _, ok := p.hitTestItemLocked(x, y)
	return ok
}

func (p *DetailPopup) handleClick(x, y int32) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.view.kind == viewDetail && ptInRect(x, y, p.backBtnRect()) {
		p.view.BackToList()
		p.hoverProviderID = ""
		p.hoverGroupID = ""
		return true
	}
	if target := p.hitTestHeaderButtonLocked(x, y); target != viewList {
		p.view.ToggleHeader(target)
		p.hoverProviderID = ""
		p.hoverGroupID = ""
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
		return calcBoxHeight(p.buildInfoLinesLocked())
	case viewError:
		return calcBoxHeight(p.buildErrorLinesLocked())
	case viewDetail:
		s, g, ok := findSnapshotGroup(p.snapshots, p.view.detailProviderID, p.view.detailGroupID)
		if !ok {
			return 0
		}
		metaLines := buildDetailMetaLines(s, g, time.Now())
		return 28 + int32(len(g.Buckets))*24 + 8 + calcBoxHeight(metaLines)
	default:
		return 0
	}
}

func (p *DetailPopup) calcHeight() int32 {
	p.mu.RLock()
	defer p.mu.RUnlock()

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
	return h
}

func (p *DetailPopup) repositionAndShow(activate bool) {
	const width int32 = 350
	height := p.calcHeight()

	var wa rect
	procSystemParametersW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)

	p.mu.RLock()
	anchor := p.hoverAnchor
	p.mu.RUnlock()

	x := wa.Right - width - 12
	y := wa.Bottom - height - 12

	// If triggered from the tray overflow flyout (above the taskbar), position the popup
	// above the hovered icon so it never covers the tray icon or overflow panel.
	if anchor.Y > 0 && anchor.Y < wa.Bottom {
		aboveY := anchor.Y - height - 28
		if aboveY >= wa.Top+12 {
			y = aboveY
		} else {
			// Fallback to the left of the overflow icon if not enough space above.
			x = anchor.X - width - 28
		}
	}

	if x < wa.Left+12 {
		x = wa.Left + 12
	}
	if y < wa.Top+12 {
		y = wa.Top + 12
	}

	const swpNoActivate = 0x0010
	const swpShowWindow = 0x0040
	flags := uintptr(swpShowWindow)
	if !activate {
		flags |= swpNoActivate
	}
	procSetWindowPos.Call(p.hwnd, ^uintptr(0), uintptr(x), uintptr(y), uintptr(width), uintptr(height), flags)
	if activate {
		procShowWindow.Call(p.hwnd, 5)
		procSetForegroundWnd.Call(p.hwnd)
	} else {
		procShowWindow.Call(p.hwnd, swShowNA)
	}
	procUpdateWindow.Call(p.hwnd)
	procInvalidateRect.Call(p.hwnd, 0, 1)
}

func rgb(r, g, b uint8) uintptr {
	return uintptr(uint32(r) | uint32(g)<<8 | uint32(b)<<16)
}

func (p *DetailPopup) paint(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	w := ps.RcPaint.Right
	h := ps.RcPaint.Bottom

	bgBrush, _, _ := procCreateSolidBrush.Call(rgb(24, 24, 27))
	borderPen, _, _ := procCreatePen.Call(psSolid, 1, rgb(63, 63, 70))
	oldBrush, _, _ := procSelectObject.Call(hdc, bgBrush)
	oldPen, _, _ := procSelectObject.Call(hdc, borderPen)
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&ps.RcPaint)), bgBrush)
	procRoundRect.Call(hdc, 0, 0, uintptr(w), uintptr(h), 10, 10)
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
	procDeleteObject.Call(bgBrush)
	procDeleteObject.Call(borderPen)

	procSetBkMode.Call(hdc, transparentBk)

	fontTitle := createFont(16, 700)
	fontGroup := createFont(14, 600)
	fontBody := createFont(13, 400)
	fontSmall := createFont(12, 400)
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
	p.mu.RUnlock()

	if view.kind == viewDetail {
		drawBadgeButton(hdc, fontSmall, "← 返回", p.backBtnRect(), rgb(39, 39, 46), rgb(228, 228, 231))
	} else {
		procSelectObject.Call(hdc, fontTitle)
		procSetTextColor.Call(hdc, rgb(244, 244, 245))
		drawText(hdc, "Agent Quota", rect{16, 12, 120, 36}, dtLeft|dtSingleLine|dtVCenter)
	}

	// Header "?" info button
	helpRc := p.helpBtnRect()
	helpBg := rgb(39, 39, 42)
	helpFg := rgb(161, 161, 170)
	if view.kind == viewInfo {
		helpBg = rgb(37, 99, 235)
		helpFg = rgb(255, 255, 255)
	}
	drawBadgeButton(hdc, fontSmall, "?", helpRc, helpBg, helpFg)

	// Header "!" error button (only shown when errors exist)
	if hasErr {
		errRc := p.errBtnRect()
		errBg := rgb(127, 29, 29)
		errFg := rgb(252, 165, 165)
		if view.kind == viewError {
			errBg = rgb(220, 38, 38)
			errFg = rgb(255, 255, 255)
		}
		drawBadgeButton(hdc, fontSmall, "!", errRc, errBg, errFg)
	}

	procSelectObject.Call(hdc, fontSmall)
	procSetTextColor.Call(hdc, rgb(161, 161, 170))
	timeStr := "--:--:--"
	if !updatedAt.IsZero() {
		timeStr = updatedAt.Local().Format("15:04:05")
	}
	drawText(hdc, "更新 "+timeStr, rect{w - 115, 14, w - 16, 36}, dtRight|dtSingleLine|dtVCenter)

	divBrush, _, _ := procCreateSolidBrush.Call(rgb(39, 39, 42))
	divRc := rect{16, 42, w - 16, 43}
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&divRc)), divBrush)
	procDeleteObject.Call(divBrush)

	y := int32(52)
	if view.kind == viewInfo {
		drawDetailBox(hdc, fontSmall, "说明（再次点击 ? 返回）", infoLines, y, w, rgb(32, 34, 42), rgb(63, 72, 94), rgb(147, 197, 253), rgb(212, 212, 216))
		return
	}
	if view.kind == viewError {
		drawDetailBox(hdc, fontSmall, "当前问题（再次点击 ! 返回）", errLines, y, w, rgb(48, 22, 24), rgb(127, 29, 29), rgb(252, 165, 165), rgb(254, 202, 202))
		return
	}
	if view.kind == viewDetail {
		if s, g, ok := findSnapshotGroup(snaps, view.detailProviderID, view.detailGroupID); ok {
			title := formatGroupHeadingWithContext(snaps, s, g)
			if s.Stale {
				title += " (缓存)"
			}
			badge := resolveSourceBadge(s)
			titleRight := w - 16
			if badge != "" {
				badgeRc := rect{w - 58, y + 1, w - 16, y + 19}
				drawBadgeButton(hdc, fontSmall, badge, badgeRc, rgb(39, 39, 48), rgb(161, 161, 170))
				titleRight = w - 64
			}
			procSelectObject.Call(hdc, fontGroup)
			procSetTextColor.Call(hdc, rgb(244, 244, 245))
			drawText(hdc, title, rect{16, y, titleRight, y + 22}, dtLeft|dtSingleLine|dtVCenter|dtEndEllipsis)
			y += 28

			for _, b := range g.Buckets {
				p.drawBucketRow(hdc, fontBody, fontSmall, b, y, w, warnPct, critPct)
				y += 24
			}
			y += 8

			metaLines := buildDetailMetaLines(s, g, time.Now())
			boxBg := rgb(32, 34, 42)
			boxBorder := rgb(63, 72, 94)
			boxTitleColor := rgb(147, 197, 253)
			if s.Err != "" {
				boxBg = rgb(44, 26, 28)
				boxBorder = rgb(127, 29, 29)
				boxTitleColor = rgb(252, 165, 165)
			}
			drawDetailBox(hdc, fontSmall, "详细信息", metaLines, y, w, boxBg, boxBorder, boxTitleColor, rgb(212, 212, 216))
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
				drawText(hdc, s.ProviderName+" · 正在拉取...", rect{16, y, w - 16, y + 20}, dtLeft|dtSingleLine|dtVCenter|dtEndEllipsis)
				y += 24
			}
			continue
		}
		for _, g := range s.Groups {
			hasRows = true
			cardTop := y - 3
			cardBottom := y + 22 + int32(len(g.Buckets))*24 + 3
			cardRc := rect{10, cardTop, w - 10, cardBottom}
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
				procRoundRect.Call(hdc, uintptr(cardRc.Left), uintptr(cardRc.Top), uintptr(cardRc.Right), uintptr(cardRc.Bottom), 6, 6)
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
			drawText(hdc, title, rect{16, y, w - 30, y + 20}, dtLeft|dtSingleLine|dtVCenter|dtEndEllipsis)
			if isHovered {
				procSelectObject.Call(hdc, fontSmall)
				procSetTextColor.Call(hdc, rgb(161, 161, 170))
				drawText(hdc, "›", rect{w - 28, y, w - 16, y + 20}, dtRight|dtSingleLine|dtVCenter)
			}
			y += 22

			for _, b := range g.Buckets {
				p.drawBucketRow(hdc, fontBody, fontSmall, b, y, w, warnPct, critPct)
				y += 24
			}
			y += 8
		}
	}

	p.mu.Lock()
	p.itemHits = hits
	p.mu.Unlock()

	if !hasRows {
		procSelectObject.Call(hdc, fontBody)
		procSetTextColor.Call(hdc, rgb(161, 161, 170))
		drawText(hdc, "正在拉取配额数据...", rect{16, y, w - 16, y + 24}, dtLeft|dtSingleLine|dtVCenter)
	}
}

func drawBadgeButton(hdc, font uintptr, label string, rc rect, bgColor, fgColor uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(bgColor)
	pen, _, _ := procCreatePen.Call(psSolid, 1, bgColor)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	procRoundRect.Call(hdc, uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right), uintptr(rc.Bottom), 9, 9)
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)

	procSelectObject.Call(hdc, font)
	procSetTextColor.Call(hdc, fgColor)
	drawText(hdc, label, rc, dtCenter|dtSingleLine|dtVCenter)
}

func drawDetailBox(hdc, font uintptr, title string, lines []string, y, w int32, bgColor, borderColor, titleColor, textColor uintptr) int32 {
	boxH := int32(28)
	for _, line := range lines {
		boxH += estimateWrappedLines(line, 44)*16 + 4
	}
	rc := rect{16, y, w - 16, y + boxH}

	brush, _, _ := procCreateSolidBrush.Call(bgColor)
	pen, _, _ := procCreatePen.Call(psSolid, 1, borderColor)
	oldBrush, _, _ := procSelectObject.Call(hdc, brush)
	oldPen, _, _ := procSelectObject.Call(hdc, pen)
	procRoundRect.Call(hdc, uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right), uintptr(rc.Bottom), 8, 8)
	procSelectObject.Call(hdc, oldBrush)
	procSelectObject.Call(hdc, oldPen)
	procDeleteObject.Call(brush)
	procDeleteObject.Call(pen)

	procSelectObject.Call(hdc, font)
	procSetTextColor.Call(hdc, titleColor)
	drawText(hdc, title, rect{24, y + 6, w - 24, y + 22}, dtLeft|dtSingleLine|dtVCenter)

	procSetTextColor.Call(hdc, textColor)
	cy := y + 24
	for _, line := range lines {
		lh := estimateWrappedLines(line, 44) * 16
		drawText(hdc, line, rect{24, cy, w - 24, cy + lh + 2}, dtLeft|dtWordBreak)
		cy += lh + 4
	}
	return y + boxH + 10
}

func (p *DetailPopup) drawBucketRow(hdc, fontBody, fontSmall uintptr, b model.Bucket, y, w int32, warnPct, critPct float64) {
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
	drawText(hdc, label, rect{16, y, 58, y + 20}, dtLeft|dtSingleLine|dtVCenter)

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
		drawText(hdc, formatCurrency(b.Currency, b.Balance), rect{64, y, w - 16, y + 20}, dtRight|dtSingleLine|dtVCenter)
		return
	case model.MetricTokens:
		procSelectObject.Call(hdc, fontBody)
		procSetTextColor.Call(hdc, rgb(244, 244, 245))
		drawText(hdc, formatTokenCount(b.TokenCount), rect{64, y, w - 16, y + 20}, dtRight|dtSingleLine|dtVCenter)
		return
	}

	barLeft := int32(52)
	barRight := w - 140
	barTop := y + 6
	barBottom := y + 14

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
	drawText(hdc, pctStr, rect{barRight + 8, y, barRight + 46, y + 20}, dtRight|dtSingleLine|dtVCenter)

	procSelectObject.Call(hdc, fontSmall)
	procSetTextColor.Call(hdc, rgb(161, 161, 170))
	cd := formatCountdown(b.ResetAt)
	drawText(hdc, cd, rect{barRight + 50, y, w - 16, y + 20}, dtRight|dtSingleLine|dtVCenter)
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
