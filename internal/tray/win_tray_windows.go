package tray

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procShellNotifyIconW        = shell32.NewProc("Shell_NotifyIconW")
	procCreateIconFromResEx     = user32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon             = user32.NewProc("DestroyIcon")
	procCreatePopupMenu         = user32.NewProc("CreatePopupMenu")
	procAppendMenuW             = user32.NewProc("AppendMenuW")
	procTrackPopupMenu          = user32.NewProc("TrackPopupMenu")
	procDestroyMenu             = user32.NewProc("DestroyMenu")
	procRegisterWindowMessageW  = user32.NewProc("RegisterWindowMessageW")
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
	wmCommand      = 0x0111
	wmMouseMove    = 0x0200
	wmLButtonUp    = 0x0202
	wmRButtonUp    = 0x0205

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
	isAutostart     func() bool

	mu             sync.Mutex
	hwnd           uintptr
	hIcon          uintptr
	pendingIcon    []byte
	pendingTitle   string
	pendingBody    string
	pendingWarning bool
	taskbarCreated uint32
	menuOpen       bool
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

	t.addIcon(IconForStatus(0))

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
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmTraySetIcon, 0, 0)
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
		ico := t.pendingIcon
		t.mu.Unlock()
		if len(ico) == 0 {
			ico = IconForStatus(0)
		}
		t.addIcon(ico)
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
