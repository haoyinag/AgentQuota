//go:build darwin && cgo

package tray

/*
#cgo darwin CFLAGS: -fobjc-arc
#cgo darwin LDFLAGS: -framework Cocoa
#include <stdlib.h>
#include "tray_darwin.h"
*/
import "C"

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/haoyinag/agent-quota/internal/autostart"
	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/history"
	"github.com/haoyinag/agent-quota/internal/model"
	"github.com/haoyinag/agent-quota/internal/provider"
	"github.com/haoyinag/agent-quota/internal/scheduler"
	"github.com/haoyinag/agent-quota/internal/update"
)

var (
	macAppMu sync.RWMutex
	macApp   *App
)

// App implements the native macOS menu-bar (NSStatusBar + NSPopover) application with a dynamic Retina water-tank icon.
type App struct {
	mu             sync.RWMutex
	reloading      atomic.Bool
	checkingUpdate atomic.Bool
	cfg            config.Config
	sched          *scheduler.Scheduler
	history        *history.Store
	alerts         *AlertTracker
	activity       *ActivityTracker
	latestSnaps    []model.Snapshot
	updatedAt      time.Time
	view           popupViewState
	copyFeedback   string
	copyTimer      *time.Timer
	animStop       chan struct{}
	animWake       chan struct{}
	ctx            context.Context
}

func NewApp(ctx context.Context, cfg config.Config, sched *scheduler.Scheduler, hist *history.Store) *App {
	provider.EnrichMacOSPath()
	return &App{
		cfg:      cfg,
		sched:    sched,
		history:  hist,
		alerts:   NewAlertTracker(),
		activity: NewActivityTracker(),
		animWake: make(chan struct{}, 1),
		ctx:      ctx,
	}
}

// Run starts the blocking Cocoa NSApplication event loop on the main OS thread.
func (a *App) Run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	macAppMu.Lock()
	macApp = a
	macAppMu.Unlock()

	defer func() {
		a.stopAll()
		macAppMu.Lock()
		if macApp == a {
			macApp = nil
		}
		macAppMu.Unlock()
	}()

	C.macTrayRun()
}

//export goMacTrayOnReady
func goMacTrayOnReady() {
	macAppMu.RLock()
	a := macApp
	macAppMu.RUnlock()
	if a != nil {
		a.onReady()
	}
}

//export goMacTrayOnSelectCard
func goMacTrayOnSelectCard(providerID, groupID *C.char) {
	macAppMu.RLock()
	a := macApp
	macAppMu.RUnlock()
	if a == nil {
		return
	}
	pid := C.GoString(providerID)
	gid := C.GoString(groupID)
	a.mu.Lock()
	a.view.OpenDetail(pid, gid)
	a.mu.Unlock()
	a.refreshPopover()
}

//export goMacTrayOnAction
func goMacTrayOnAction(cmd C.int) {
	macAppMu.RLock()
	a := macApp
	macAppMu.RUnlock()
	if a == nil {
		return
	}
	switch int(cmd) {
	case C.MAC_CMD_REFRESH:
		a.mu.RLock()
		sched := a.sched
		a.mu.RUnlock()
		if sched != nil {
			sched.RefreshAll(a.ctx)
		}
	case C.MAC_CMD_RELOAD_CONFIG:
		a.reloadConfig()
	case C.MAC_CMD_COPY_PROMPT:
		copyMacClipboard(BuildAgentSetupPrompt())
		a.showCopyFeedback("✓ 已复制接入提示词")
		sendMacNotification("已复制接入提示词", "请直接粘贴到目标 AI Agent 对话框，即可自动识别并写入配置。")
	case C.MAC_CMD_TOGGLE_AUTO:
		next := !autostart.IsEnabled(config.AppName)
		_ = autostart.SetEnabled(config.AppName, next)
		a.refreshPopover()
	case C.MAC_CMD_OPEN_CONFIG:
		_ = os.MkdirAll(config.Dir(), 0o755)
		_ = exec.Command("open", config.Dir()).Start()
	case C.MAC_CMD_CHECK_UPDATE:
		go a.checkForUpdates()
	case C.MAC_CMD_VIEW_BACK:
		a.mu.Lock()
		a.view.BackToList()
		a.mu.Unlock()
		a.refreshPopover()
	case C.MAC_CMD_VIEW_INFO:
		a.mu.Lock()
		a.view.ToggleHeader(viewInfo)
		a.mu.Unlock()
		a.refreshPopover()
	case C.MAC_CMD_VIEW_ERROR:
		a.mu.Lock()
		a.view.ToggleHeader(viewError)
		a.mu.Unlock()
		a.refreshPopover()
	case C.MAC_CMD_POPOVER_CLOSE:
		a.mu.Lock()
		a.view.Reset()
		a.mu.Unlock()
		a.refreshPopover()
	case C.MAC_CMD_QUIT:
		a.stopAll()
		C.macTrayQuit()
	}
}

func (a *App) showCopyFeedback(msg string) {
	a.mu.Lock()
	a.copyFeedback = msg
	if a.copyTimer != nil {
		a.copyTimer.Stop()
	}
	a.copyTimer = time.AfterFunc(3*time.Second, func() {
		a.mu.Lock()
		a.copyFeedback = ""
		a.mu.Unlock()
		a.refreshPopover()
	})
	a.mu.Unlock()
	a.refreshPopover()
}

func (a *App) onReady() {
	a.mu.Lock()
	a.animStop = make(chan struct{})
	stopCh := a.animStop
	sched := a.sched
	a.mu.Unlock()

	go a.runIconAnimator(stopCh)
	a.refreshPopover()

	if sched != nil {
		sched.Start(a.ctx)
	}

	go func() {
		sigCh := make(chan os.Signal, 4)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGUSR1)
		defer signal.Stop(sigCh)
		for {
			select {
			case <-a.ctx.Done():
				C.macTrayQuit()
				return
			case sig := <-sigCh:
				switch sig {
				case syscall.SIGHUP:
					a.reloadConfig()
				case syscall.SIGUSR1:
					C.macTrayShowPopover()
				default:
					C.macTrayQuit()
					return
				}
			}
		}
	}()
}

func (a *App) stopAll() {
	a.mu.Lock()
	sched := a.sched
	stopCh := a.animStop
	a.animStop = nil
	if a.copyTimer != nil {
		a.copyTimer.Stop()
		a.copyTimer = nil
	}
	a.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
	if sched != nil {
		sched.Stop()
	}
}

func (a *App) HandleUpdate(snapshots []model.Snapshot) {
	now := time.Now()
	if a.history != nil {
		a.history.Record(snapshots, now)
	}
	if a.activity != nil {
		a.activity.Update(snapshots, now)
	}

	snapCopy := append([]model.Snapshot(nil), snapshots...)
	a.mu.Lock()
	a.latestSnaps = snapCopy
	a.updatedAt = now
	a.view.ReconcileSnapshots(snapCopy)
	cfg := a.cfg
	a.mu.Unlock()

	a.wakeAnimator()
	a.refreshPopover()

	if cfg.NotificationsEnabled() && a.alerts != nil {
		if ev := a.alerts.Evaluate(snapshots, cfg.CritThresholdPercent); ev != nil {
			sendMacNotification(ev.Title, ev.Message)
		}
	}
}

func (a *App) wakeAnimator() {
	select {
	case a.animWake <- struct{}{}:
	default:
	}
}

func (a *App) refreshPopover() {
	a.mu.RLock()
	cfg := a.cfg
	snaps := a.latestSnaps
	updatedAt := a.updatedAt
	view := a.view
	copyToast := a.copyFeedback
	a.mu.RUnlock()

	exePath, _ := os.Executable()
	state := buildMacPopoverState(
		snaps,
		view,
		a.history,
		cfg.WarnThresholdPercent,
		cfg.CritThresholdPercent,
		updatedAt,
		time.Now(),
		config.Version,
		exePath,
		config.Dir(),
		copyToast,
	)

	raw, err := json.Marshal(state)
	if err != nil {
		return
	}

	cJSON := C.CString(string(raw))
	defer C.free(unsafe.Pointer(cJSON))

	autoInt := C.int(0)
	if autostart.IsEnabled(config.AppName) {
		autoInt = 1
	}
	C.macTraySetPopoverJSON(cJSON, autoInt)
}

func (a *App) runIconAnimator(stopCh <-chan struct{}) {
	const (
		frameInterval = 200 * time.Millisecond // 5 FPS gentle low-power wave
		ticksPerCycle = 30                     // 6 seconds per agent when idle-cycling
		retinaPx      = 36                     // 18pt @ 2x Retina
	)
	ticker := time.NewTicker(frameInterval)
	defer ticker.Stop()

	var (
		phase         float64
		displayPct    float64
		hasDisplay    bool
		tickCount     int
		lastStaticKey string
	)

	renderFrame := func(advance bool) {
		a.mu.RLock()
		cfg := a.cfg
		snaps := a.latestSnaps
		a.mu.RUnlock()

		style := cfg.EffectiveTrayIconStyle()
		mode := cfg.EffectiveTrayIconMode()
		cycleIdx := tickCount / ticksPerCycle
		target := a.activity.SelectTarget(snaps, cfg.WarnThresholdPercent, cfg.CritThresholdPercent, mode, time.Now(), cycleIdx)

		if style == "static" || style == "dot" {
			key := fmt.Sprintf("static:%s:%.0f:%d", target.ProviderID, target.Percent, target.Status)
			if key != lastStaticKey {
				lastStaticKey = key
				setMacIconImage(RenderWaterTankRGBA(retinaPx, target.Percent, target.Status, 0.7, 0))
			}
			return
		}

		lastStaticKey = ""
		if !hasDisplay {
			displayPct = target.Percent
			hasDisplay = true
		} else {
			diff := target.Percent - displayPct
			if math.Abs(diff) < 0.4 {
				displayPct = target.Percent
			} else {
				displayPct += diff * 0.24
			}
		}

		if advance {
			step := 0.42
			if target.Status == model.StatusCrit {
				step = 0.68
			}
			phase += step
			if phase > 2*math.Pi*100 {
				phase -= 2 * math.Pi * 100
			}
		}

		setMacIconImage(RenderWaterTankRGBA(retinaPx, displayPct, target.Status, phase, 0))
	}

	renderFrame(false)
	for {
		select {
		case <-stopCh:
			return
		case <-a.ctx.Done():
			return
		case <-a.animWake:
			renderFrame(false)
		case <-ticker.C:
			tickCount++
			renderFrame(true)
		}
	}
}

func (a *App) reloadConfig() {
	if !a.reloading.CompareAndSwap(false, true) {
		return
	}
	defer a.reloading.Store(false)

	newCfg, err := config.Load()
	if err != nil {
		sendMacNotification("配置重载失败", fmt.Sprintf("config.json 解析失败：%v", err))
		return
	}

	providers := provider.BuildFromConfig(newCfg)
	newSched := scheduler.New(
		providers,
		time.Duration(newCfg.LocalRefreshSeconds)*time.Second,
		time.Duration(newCfg.RemoteRefreshSeconds)*time.Second,
		filepath.Join(config.Dir(), "cache.json"),
		func(snapshots []model.Snapshot) {
			a.HandleUpdate(snapshots)
		},
	)

	a.mu.Lock()
	oldSched := a.sched
	a.cfg = newCfg
	a.sched = newSched
	a.mu.Unlock()

	if oldSched != nil {
		oldSched.Stop()
	}
	if a.alerts != nil {
		a.alerts.Reset()
	}
	if a.activity != nil {
		a.activity.Reset()
	}
	a.wakeAnimator()
	newSched.Start(a.ctx)
	sendMacNotification("配置已重载", fmt.Sprintf("已加载最新配置，当前监控 %d 个数据源。", len(providers)))
}

func setMacIconImage(img *image.NRGBA) {
	if img == nil || len(img.Pix) == 0 {
		return
	}
	b := img.Bounds()
	C.macTraySetIconRGBA((*C.uchar)(unsafe.Pointer(&img.Pix[0])), C.int(b.Dx()), C.int(b.Dy()))
}

func (a *App) checkForUpdates() {
	if !a.checkingUpdate.CompareAndSwap(false, true) {
		return
	}
	defer a.checkingUpdate.Store(false)

	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()

	res, err := update.CheckLatest(ctx, config.Version)
	if err != nil {
		showMacUpdateAlert("Agent Quota 检查更新", fmt.Sprintf("检查更新失败，请稍后重试：\n%v", err), "")
		return
	}
	if res.HasUpdate {
		body := fmt.Sprintf("发现新版本 %s（当前版本 %s）。\n\n是否立即打开 GitHub Releases 下载页面？", res.LatestVersion, res.CurrentVersion)
		showMacUpdateAlert("Agent Quota 发现新版本", body, res.ReleaseURL)
		return
	}
	showMacUpdateAlert("Agent Quota 检查更新", fmt.Sprintf("当前已是最新版本（%s）。", res.CurrentVersion), "")
}

func showMacUpdateAlert(title, body, openURL string) {
	cTitle := C.CString(title)
	cBody := C.CString(body)
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cBody))
	if openURL != "" && update.IsSafeReleaseURL(openURL) {
		cURL := C.CString(openURL)
		defer C.free(unsafe.Pointer(cURL))
		C.macTrayShowUpdateAlert(cTitle, cBody, cURL)
		return
	}
	C.macTrayShowUpdateAlert(cTitle, cBody, nil)
}

func copyMacClipboard(text string) {
	cStr := C.CString(text)
	defer C.free(unsafe.Pointer(cStr))
	C.macTrayCopyClipboard(cStr)
}

func sendMacNotification(title, body string) {
	if _, err := exec.LookPath("osascript"); err != nil {
		return
	}
	esc := func(s string) string {
		s = strings.ReplaceAll(s, "\\", "\\\\")
		s = strings.ReplaceAll(s, "\"", "\\\"")
		return strings.ReplaceAll(s, "\n", " ")
	}
	script := fmt.Sprintf(`display notification "%s" with title "%s"`, esc(body), esc(title))
	_ = exec.Command("osascript", "-e", script).Start()
}
