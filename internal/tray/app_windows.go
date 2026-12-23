package tray

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/haoyinag/agent-quota/internal/autostart"
	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/history"
	"github.com/haoyinag/agent-quota/internal/model"
	"github.com/haoyinag/agent-quota/internal/provider"
	"github.com/haoyinag/agent-quota/internal/scheduler"
	"github.com/haoyinag/agent-quota/internal/update"
)

// App wires the native Win32 tray icon, hover detail popup, history store, alerts, and scheduler together.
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
	animStop       chan struct{}
	animWake       chan struct{}
	popup          *DetailPopup
	winTray        *WinTray
	ctx            context.Context
}

func NewApp(ctx context.Context, cfg config.Config, sched *scheduler.Scheduler, hist *history.Store) *App {
	a := &App{
		cfg:      cfg,
		sched:    sched,
		history:  hist,
		alerts:   NewAlertTracker(),
		activity: NewActivityTracker(),
		animWake: make(chan struct{}, 1),
		ctx:      ctx,
	}
	a.winTray = &WinTray{
		onReady: a.onReady,
		onExit:  a.onExit,
		onHover: func(x, y int32) {
			a.mu.RLock()
			trigger := a.cfg.EffectivePopupTrigger()
			a.mu.RUnlock()
			if trigger == "click" {
				return
			}
			if a.popup != nil {
				a.popup.ShowOnHover(x, y)
			}
		},
		onLeftClick: func() {
			if a.popup != nil {
				a.popup.Toggle()
			}
		},
		onShowDetails: func() {
			if a.popup != nil {
				a.popup.ShowPinned()
			}
		},
		onBeforeMenu: func() {
			if a.popup != nil {
				a.popup.Hide()
			}
		},
		onRefresh: func() {
			a.mu.RLock()
			sched := a.sched
			a.mu.RUnlock()
			if sched != nil {
				sched.RefreshAll(a.ctx)
			}
		},
		onReloadConfig: func() {
			go a.reloadConfig()
		},
		onSetTrigger: func(mode string) {
			a.setPopupTrigger(mode)
		},
		getTrigger: func() string {
			a.mu.RLock()
			defer a.mu.RUnlock()
			return a.cfg.EffectivePopupTrigger()
		},
		onCopyPrompt: func() {
			if copyTextToClipboard(BuildAgentSetupPrompt()) {
				a.winTray.Notify("已复制接入提示词", "请直接粘贴到目标 AI Agent 对话框，即可自动识别并写入配置。", false)
			}
		},
		onToggleAuto: func() {
			next := !autostart.IsEnabled(config.AppName)
			_ = autostart.SetEnabled(config.AppName, next)
		},
		onOpenConfigDir: func() {
			openExplorer(config.Dir())
		},
		onCheckUpdate: func() {
			go a.checkForUpdates()
		},
		isAutostart: func() bool {
			return autostart.IsEnabled(config.AppName)
		},
	}
	return a
}

// Run starts the blocking Windows system tray event loop.
func (a *App) Run() {
	a.winTray.Run()
}

// HandleUpdate updates history, low-quota alerts, tray icon, and detail popup when new snapshots arrive.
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
	cfg := a.cfg
	a.mu.Unlock()

	if a.winTray != nil {
		if cfg.EffectiveTrayIconStyle() == "dot" {
			status := model.ComputeStatus(snapshots, cfg.WarnThresholdPercent, cfg.CritThresholdPercent)
			a.winTray.SetIcon(IconForStatus(status))
		} else {
			a.wakeAnimator()
		}
		if cfg.NotificationsEnabled() && a.alerts != nil {
			if ev := a.alerts.Evaluate(snapshots, cfg.CritThresholdPercent); ev != nil {
				a.winTray.Notify(ev.Title, ev.Message, true)
			}
		}
	}
	if a.popup != nil {
		a.popup.Update(snapshots, now)
	}
}

func (a *App) wakeAnimator() {
	select {
	case a.animWake <- struct{}{}:
	default:
	}
}

func (a *App) runIconAnimator(stopCh <-chan struct{}) {
	const (
		frameInterval = 200 * time.Millisecond // 5 FPS gentle low-power water wave
		ticksPerCycle = 30                     // 6 seconds per agent when idle-cycling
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
		if style == "dot" {
			st := model.ComputeStatus(snaps, cfg.WarnThresholdPercent, cfg.CritThresholdPercent)
			key := fmt.Sprintf("dot:%d", st)
			if key != lastStaticKey {
				lastStaticKey = key
				a.winTray.SetIcon(IconForStatus(st))
			}
			return
		}

		mode := cfg.EffectiveTrayIconMode()
		iconSize := TrayIconSize()
		cycleIdx := tickCount / ticksPerCycle
		target := a.activity.SelectTarget(snaps, cfg.WarnThresholdPercent, cfg.CritThresholdPercent, mode, time.Now(), cycleIdx)

		if style == "static" {
			key := fmt.Sprintf("static:%s:%c:%.0f:%d:%d", target.ProviderID, target.Badge, target.Percent, target.Status, iconSize)
			if key != lastStaticKey {
				lastStaticKey = key
				img := RenderWaterTankRGBA(iconSize, target.Percent, target.Status, 0.7, target.Badge)
				a.winTray.SetIconImage(img)
			}
			return
		}

		// Dynamic liquid mode: smooth water-level interpolation + continuous gentle wave motion.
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

		img := RenderWaterTankRGBA(iconSize, displayPct, target.Status, phase, target.Badge)
		a.winTray.SetIconImage(img)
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

func (a *App) setPopupTrigger(mode string) {
	if mode != "click" {
		mode = "hover"
	}
	a.mu.Lock()
	if a.cfg.EffectivePopupTrigger() == mode {
		a.mu.Unlock()
		return
	}
	a.cfg.PopupTrigger = mode
	cfgCopy := a.cfg
	a.mu.Unlock()

	if a.popup != nil {
		a.popup.Hide()
	}
	_ = config.Save(cfgCopy)
}

func (a *App) reloadConfig() {
	if !a.reloading.CompareAndSwap(false, true) {
		return
	}
	defer a.reloading.Store(false)

	newCfg, err := config.Load()
	if err != nil {
		if a.winTray != nil {
			a.winTray.Notify("配置重载失败", fmt.Sprintf("config.json 解析失败，已保留当前配置：%v", err), true)
		}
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
	if a.popup != nil {
		a.popup.UpdateBehavior(newCfg.WarnThresholdPercent, newCfg.CritThresholdPercent, newCfg.PopupAutoHideSeconds)
	}
	newSched.Start(a.ctx)

	if a.winTray != nil {
		a.winTray.Notify("配置已重载", fmt.Sprintf("已加载最新配置，当前监控 %d 个数据源。", len(providers)), false)
	}
}

func (a *App) onReady() {
	a.mu.RLock()
	cfg := a.cfg
	sched := a.sched
	a.mu.RUnlock()

	a.popup = NewDetailPopup(cfg.WarnThresholdPercent, cfg.CritThresholdPercent, cfg.PopupAutoHideSeconds, a.history)
	a.mu.Lock()
	a.animStop = make(chan struct{})
	stopCh := a.animStop
	a.mu.Unlock()
	go a.runIconAnimator(stopCh)

	if sched != nil {
		sched.Start(a.ctx)
	}

	go func() {
		<-a.ctx.Done()
		a.winTray.Quit()
	}()
}

func (a *App) onExit() {
	a.mu.Lock()
	sched := a.sched
	stopCh := a.animStop
	a.animStop = nil
	a.mu.Unlock()
	if stopCh != nil {
		close(stopCh)
	}
	if sched != nil {
		sched.Stop()
	}
	if a.popup != nil {
		a.popup.Close()
	}
}

func openExplorer(dir string) {
	_ = os.MkdirAll(dir, 0o755)
	_ = exec.Command("explorer.exe", dir).Start()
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
		msg := fmt.Sprintf("检查更新失败，请稍后重试：\n%v", err)
		showWindowsMessageBox("Agent Quota 检查更新", msg, mbOK|mbIconWarning|mbTopmost)
		return
	}

	if res.HasUpdate {
		msg := fmt.Sprintf(
			"发现新版本 %s（当前版本 %s）。\n\n是否立即打开 GitHub Releases 下载页面？",
			res.LatestVersion, res.CurrentVersion,
		)
		if showWindowsMessageBox("Agent Quota 发现新版本", msg, mbYesNo|mbIconInformation|mbTopmost) == idYes {
			openURLWindows(res.ReleaseURL)
		}
		return
	}

	msg := fmt.Sprintf("当前已是最新版本（%s）。", res.CurrentVersion)
	showWindowsMessageBox("Agent Quota 检查更新", msg, mbOK|mbIconInformation|mbTopmost)
}

func openURLWindows(rawURL string) {
	if !update.IsSafeReleaseURL(rawURL) {
		return
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL).Start()
}
