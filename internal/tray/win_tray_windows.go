package tray

import (
	"image"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procShellNotifyIconW       = shell32.NewProc("Shell_NotifyIconW")
	procCreateIconFromResEx    = user32.NewProc("CreateIconFromResourceEx")
	procCreateIconIndirect     = user32.NewProc("CreateIconIndirect")
	procDestroyIcon            = user32.NewProc("DestroyIcon")
	procGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	procCreateDIBSection       = gdi32.NewProc("CreateDIBSection")
	procCreateBitmap           = gdi32.NewProc("CreateBitmap")
)

const (
	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010

	niifInfo    = 0x00000001
	niifWarning = 0x00000002

	wmTrayCallback = 0x0400 + 20
	wmTraySetIcon  = 0x0400 + 21
	wmTrayQuit     = 0x0400 + 22
	wmTrayNotify   = 0x0400 + 23
	wmTraySetImg   = 0x0400 + 24

	smCxSmIcon   = 49
	biBitfields  = 3
	dibRGBColors = 0
	wmCommand    = 0x0111
	wmMouseMove  = 0x0200
	wmLButtonUp  = 0x0202
	wmRButtonUp  = 0x0205

	mfString    = 0x00000000
	mfChecked   = 0x00000008
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmReturnCmd   = 0x0100

	cmdDetails      = 1001
	cmdRefresh      = 1002
	cmdReloadConfig = 1006
	cmdTriggerHover = 1007
	cmdTriggerClick = 1008
	cmdCopyPrompt   = 1009
	cmdAutostart    = 1003
	cmdConfigDir    = 1004
	cmdQuit         = 1005
	cmdCheckUpdate  = 1010
)

type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

// WinTray implements a native Win32 system tray icon with true hover support.
type WinTray struct {
	onReady         func()
	onExit          func()
	onHover         func(x, y int32)
	onLeftClick     func()
	onShowDetails   func()
	onBeforeMenu    func()
	onRefresh       func()
	onReloadConfig  func()
	onSetTrigger    func(mode string)
	getTrigger      func() string
	onCopyPrompt    func()
	onToggleAuto    func()
	onOpenConfigDir func()
	onCheckUpdate   func()
	isAutostart     func() bool

	mu             sync.Mutex
	hwnd           uintptr
	hIcon          uintptr
	pendingIcon    []byte
	pendingImg     *image.NRGBA
	pendingTitle   string
	pendingBody    string
	pendingWarning bool
	taskbarCreated uint32
	menuOpen       bool
}

type bitmapV5Header struct {
	BV5Size          uint32
	BV5Width         int32
	BV5Height        int32
	BV5Planes        uint16
	BV5BitCount      uint16
	BV5Compression   uint32
	BV5SizeImage     uint32
	BV5XPelsPerMeter int32
	BV5YPelsPerMeter int32
	BV5ClrUsed       uint32
	BV5ClrImportant  uint32
	BV5RedMask       uint32
	BV5GreenMask     uint32
	BV5BlueMask      uint32
	BV5AlphaMask     uint32
	BV5CSType        uint32
	BV5Endpoints     [36]byte
	BV5GammaRed      uint32
	BV5GammaGreen    uint32
	BV5GammaBlue     uint32
	BV5Intent        uint32
	BV5ProfileData   uint32
	BV5ProfileSize   uint32
	BV5Reserved      uint32
}

type iconInfo struct {
	FIcon    uint32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

// TrayIconSize returns the native Windows small tray icon size (16/20/24/32px) for the current DPI.
func TrayIconSize() int {
	r, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
	sz := int(r)
	if sz < 16 || sz > 64 {
		return 32
	}
	return sz
}

var (
	winTrayMu     sync.RWMutex
	winTrayByHwnd = map[uintptr]*WinTray{}
)

func (t *WinTray) Run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	className, _ := syscall.UTF16PtrFromString("AgentQuotaTrayHostWindow")
	taskbarMsg, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	tbID, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(taskbarMsg)))
	t.taskbarCreated = uint32(tbID)

	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		LpfnWndProc:   syscall.NewCallback(winTrayWndProc),
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		0,
		0, 0, 0, 0,
		0, 0, 0, 0,
	)

	t.mu.Lock()
	t.hwnd = hwnd
	t.mu.Unlock()

	winTrayMu.Lock()
	winTrayByHwnd[hwnd] = t
	winTrayMu.Unlock()

	t.addIconImage(RenderWaterTankRGBA(TrayIconSize(), 38, 0, 0.7, 0))

	if t.onReady != nil {
		t.onReady()
	}

	var m msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	t.removeIcon()
	if t.onExit != nil {
		t.onExit()
	}

	winTrayMu.Lock()
	delete(winTrayByHwnd, hwnd)
	winTrayMu.Unlock()
}

func (t *WinTray) SetIcon(icoBytes []byte) {
	t.mu.Lock()
	t.pendingIcon = icoBytes
	t.pendingImg = nil
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmTraySetIcon, 0, 0)
	}
}

// SetIconImage updates the tray icon directly from an NRGBA image without PNG encoding overhead.
func (t *WinTray) SetIconImage(img *image.NRGBA) {
	if img == nil {
		return
	}
	t.mu.Lock()
	t.pendingImg = img
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmTraySetImg, 0, 0)
	}
}

// Notify displays a native Windows system tray notification (toast/balloon).
func (t *WinTray) Notify(title, body string, warning bool) {
	t.mu.Lock()
	t.pendingTitle = title
	t.pendingBody = body
	t.pendingWarning = warning
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmTrayNotify, 0, 0)
	}
}

func copyUTF16Fixed(dst []uint16, text string) {
	if len(dst) == 0 {
		return
	}
	u16, err := syscall.UTF16FromString(text)
	if err != nil {
		return
	}
	n := len(u16)
	if n >= len(dst) {
		n = len(dst) - 1
	}
	copy(dst[:n], u16[:n])
	dst[n] = 0
}

func (t *WinTray) showNotification(title, body string, warning bool) {
	t.mu.Lock()
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd == 0 {
		return
	}
	var nid notifyIconData
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = nifInfo
	copyUTF16Fixed(nid.SzInfoTitle[:], title)
	copyUTF16Fixed(nid.SzInfo[:], body)
	if warning {
		nid.DwInfoFlags = niifWarning
	} else {
		nid.DwInfoFlags = niifInfo
	}
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (t *WinTray) Quit() {
	t.mu.Lock()
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmTrayQuit, 0, 0)
	}
}

func (t *WinTray) createHIconFromICO(icoBytes []byte) uintptr {
	// buildCircleICO wraps a 32x32 PNG starting at byte offset 22.
	if len(icoBytes) <= 22 {
		return 0
	}
	pngData := icoBytes[22:]
	hIcon, _, _ := procCreateIconFromResEx.Call(
		uintptr(unsafe.Pointer(&pngData[0])),
		uintptr(len(pngData)),
		1,          // fIcon = TRUE
		0x00030000, // dwVer
		32, 32,
		0,
	)
	return hIcon
}

func (t *WinTray) createHIconFromNRGBA(img *image.NRGBA) uintptr {
	if img == nil {
		return 0
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return 0
	}

	var bi bitmapV5Header
	bi.BV5Size = uint32(unsafe.Sizeof(bi))
	bi.BV5Width = int32(w)
	bi.BV5Height = -int32(h) // top-down DIB
	bi.BV5Planes = 1
	bi.BV5BitCount = 32
	bi.BV5Compression = biBitfields
	bi.BV5RedMask = 0x00FF0000
	bi.BV5GreenMask = 0x0000FF00
	bi.BV5BlueMask = 0x000000FF
	bi.BV5AlphaMask = 0xFF000000

	var bitsPtr unsafe.Pointer
	hColor, _, _ := procCreateDIBSection.Call(
		0,
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bitsPtr)),
		0,
		0,
	)
	if hColor == 0 || bitsPtr == nil {
		return 0
	}
	defer procDeleteObject.Call(hColor)

	dst := unsafe.Slice((*byte)(bitsPtr), w*h*4)
	for y := 0; y < h; y++ {
		srcRow := img.Pix[y*img.Stride : y*img.Stride+w*4]
		dstRow := dst[y*w*4 : (y+1)*w*4]
		for x := 0; x < w*4; x += 4 {
			a := srcRow[x+3]
			if a == 0 {
				dstRow[x] = 0
				dstRow[x+1] = 0
				dstRow[x+2] = 0
				dstRow[x+3] = 0
			} else {
				dstRow[x] = srcRow[x+2]   // B
				dstRow[x+1] = srcRow[x+1] // G
				dstRow[x+2] = srcRow[x]   // R
				dstRow[x+3] = a           // A
			}
		}
	}

	hMask, _, _ := procCreateBitmap.Call(uintptr(w), uintptr(h), 1, 1, 0)
	if hMask == 0 {
		return 0
	}
	defer procDeleteObject.Call(hMask)

	ii := iconInfo{
		FIcon:    1,
		HbmMask:  hMask,
		HbmColor: hColor,
	}
	hIcon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return hIcon
}

func (t *WinTray) addIconImage(img *image.NRGBA) {
	hIcon := t.createHIconFromNRGBA(img)
	if hIcon == 0 {
		t.addIcon(IconForStatus(0))
		return
	}
	t.mu.Lock()
	if t.hIcon != 0 {
		procDestroyIcon.Call(t.hIcon)
	}
	t.hIcon = hIcon
	hwnd := t.hwnd
	t.mu.Unlock()

	var nid notifyIconData
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmTrayCallback
	nid.HIcon = hIcon
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func (t *WinTray) updateIconImage(img *image.NRGBA) {
	hIcon := t.createHIconFromNRGBA(img)
	if hIcon == 0 {
		return
	}
	t.mu.Lock()
	old := t.hIcon
	t.hIcon = hIcon
	hwnd := t.hwnd
	t.mu.Unlock()

	var nid notifyIconData
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = nifIcon
	nid.HIcon = hIcon
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))

	if old != 0 {
		procDestroyIcon.Call(old)
	}
}

func (t *WinTray) addIcon(icoBytes []byte) {
	hIcon := t.createHIconFromICO(icoBytes)
	t.mu.Lock()
	if t.hIcon != 0 {
		procDestroyIcon.Call(t.hIcon)
	}
	t.hIcon = hIcon
	hwnd := t.hwnd
	t.mu.Unlock()

	var nid notifyIconData
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmTrayCallback
	nid.HIcon = hIcon
	// Keep SzTip empty so Windows won't draw the plain text tooltip over our custom hover card.
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func (t *WinTray) updateIcon(icoBytes []byte) {
	hIcon := t.createHIconFromICO(icoBytes)
	if hIcon == 0 {
		return
	}
	t.mu.Lock()
	old := t.hIcon
	t.hIcon = hIcon
	hwnd := t.hwnd
	t.mu.Unlock()

	var nid notifyIconData
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = nifIcon
	nid.HIcon = hIcon
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))

	if old != 0 {
		procDestroyIcon.Call(old)
	}
}

func (t *WinTray) removeIcon() {
	t.mu.Lock()
	hwnd := t.hwnd
	hIcon := t.hIcon
	t.hIcon = 0
	t.mu.Unlock()

	var nid notifyIconData
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))

	if hIcon != 0 {
		procDestroyIcon.Call(hIcon)
	}
}

func (t *WinTray) showContextMenu(hwnd uintptr) {
	t.menuOpen = true
	defer func() { t.menuOpen = false }()

	if t.onBeforeMenu != nil {
		t.onBeforeMenu()
	}
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	appendMenuItem(hMenu, mfString, cmdDetails, "查看详情")
	appendMenuItem(hMenu, mfString, cmdRefresh, "立即刷新")
	appendMenuItem(hMenu, mfString, cmdReloadConfig, "重载配置")
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)

	curTrigger := "hover"
	if t.getTrigger != nil {
		curTrigger = t.getTrigger()
	}
	hoverFlags := uintptr(mfString)
	clickFlags := uintptr(mfString)
	if curTrigger == "click" {
		clickFlags |= mfChecked
	} else {
		hoverFlags |= mfChecked
	}
	appendMenuItem(hMenu, hoverFlags, cmdTriggerHover, "悬停弹出 (Hover)")
	appendMenuItem(hMenu, clickFlags, cmdTriggerClick, "点击弹出 (Click)")
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)

	autoFlags := uintptr(mfString)
	if t.isAutostart != nil && t.isAutostart() {
		autoFlags |= mfChecked
	}
	appendMenuItem(hMenu, autoFlags, cmdAutostart, "开机自启")
	appendMenuItem(hMenu, mfString, cmdCopyPrompt, "复制接入新 Agent 提示词")
	appendMenuItem(hMenu, mfString, cmdConfigDir, "打开配置目录")
	appendMenuItem(hMenu, mfString, cmdCheckUpdate, "检查更新")
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendMenuItem(hMenu, mfString, cmdQuit, "退出")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWnd.Call(hwnd)

	cmd, _, _ := procTrackPopupMenu.Call(
		hMenu,
		tpmRightButton|tpmBottomAlign|tpmReturnCmd,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		hwnd,
		0,
	)
	procPostMessageW.Call(hwnd, 0, 0, 0)

	switch cmd {
	case cmdDetails:
		if t.onShowDetails != nil {
			t.onShowDetails()
		}
	case cmdRefresh:
		if t.onRefresh != nil {
			t.onRefresh()
		}
	case cmdReloadConfig:
		if t.onReloadConfig != nil {
			t.onReloadConfig()
		}
	case cmdTriggerHover:
		if t.onSetTrigger != nil {
			t.onSetTrigger("hover")
		}
	case cmdTriggerClick:
		if t.onSetTrigger != nil {
			t.onSetTrigger("click")
		}
	case cmdCopyPrompt:
		if t.onCopyPrompt != nil {
			t.onCopyPrompt()
		}
	case cmdAutostart:
		if t.onToggleAuto != nil {
			t.onToggleAuto()
		}
	case cmdConfigDir:
		if t.onOpenConfigDir != nil {
			t.onOpenConfigDir()
		}
	case cmdCheckUpdate:
		if t.onCheckUpdate != nil {
			t.onCheckUpdate()
		}
	case cmdQuit:
		t.Quit()
	}
}

func appendMenuItem(hMenu, flags, id uintptr, label string) {
	u16, _ := syscall.UTF16PtrFromString(label)
	procAppendMenuW.Call(hMenu, flags, id, uintptr(unsafe.Pointer(u16)))
}

func winTrayWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) (ret uintptr) {
	defer func() {
		if recover() != nil {
			ret = 0
		}
	}()

	winTrayMu.RLock()
	t := winTrayByHwnd[hwnd]
	winTrayMu.RUnlock()

	if t == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
		return ret
	}

	if t.taskbarCreated != 0 && message == t.taskbarCreated {
		t.mu.Lock()
		img := t.pendingImg
		ico := t.pendingIcon
		t.mu.Unlock()
		if img != nil {
			t.addIconImage(img)
		} else {
			if len(ico) == 0 {
				ico = IconForStatus(0)
			}
			t.addIcon(ico)
		}
		return 0
	}

	switch message {
	case wmTrayCallback:
		switch lParam {
		case wmMouseMove:
			if !t.menuOpen && t.onHover != nil {
				var pt point
				procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
				t.onHover(pt.X, pt.Y)
			}
		case wmLButtonUp:
			if t.onLeftClick != nil {
				t.onLeftClick()
			}
		case wmRButtonUp:
			t.showContextMenu(hwnd)
		}
		return 0
	case wmTraySetIcon:
		t.mu.Lock()
		ico := t.pendingIcon
		t.mu.Unlock()
		if len(ico) > 0 {
			t.updateIcon(ico)
		}
		return 0
	case wmTraySetImg:
		t.mu.Lock()
		img := t.pendingImg
		t.mu.Unlock()
		if img != nil {
			t.updateIconImage(img)
		}
		return 0
	case wmTrayNotify:
		t.mu.Lock()
		title := t.pendingTitle
		body := t.pendingBody
		warn := t.pendingWarning
		t.mu.Unlock()
		if title != "" || body != "" {
			t.showNotification(title, body, warn)
		}
		return 0
	case wmTrayQuit:
		procDestroyWindow.Call(hwnd)
		procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ = procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}
