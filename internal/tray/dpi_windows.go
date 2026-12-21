package tray

import "math"

var (
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	procGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
)

// InitDPIAwareness enables Per-Monitor V2 DPI awareness on Windows 10+ (falling back to system DPI aware)
// so GDI fonts and cards stay crisp on 125%/150%/200% displays.
func InitDPIAwareness() {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
	if procSetProcessDpiAwarenessContext.Find() == nil {
		const perMonitorV2 = ^uintptr(3)
		ret, _, _ := procSetProcessDpiAwarenessContext.Call(perMonitorV2)
		if ret != 0 {
			return
		}
	}
	if procSetProcessDPIAware.Find() == nil {
		procSetProcessDPIAware.Call()
	}
}

func getWindowDPI(hwnd uintptr) uint32 {
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi >= 96 {
			return uint32(dpi)
		}
	}
	if procGetDpiForSystem.Find() == nil {
		if dpi, _, _ := procGetDpiForSystem.Call(); dpi >= 96 {
			return uint32(dpi)
		}
	}
	return 96
}

func scalePx(px int32, dpi uint32) int32 {
	if dpi <= 96 {
		return px
	}
	return int32(math.Round(float64(px) * float64(dpi) / 96.0))
}
