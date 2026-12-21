package tray

import (
	"context"
	"fmt"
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
)

// App wires the native Win32 tray icon, hover detail popup, history store, alerts, and scheduler together.
type App struct {
	mu        sync.RWMutex
	reloading atomic.Bool
	cfg       config.Config
	sched   *scheduler.Scheduler
	history *history.Store
	alerts  *AlertTracker
	popup   *DetailPopup
	winTray *WinTray
	ctx     context.Context
}

func NewApp(ctx context.Context, cfg config.Config, sched *scheduler.Scheduler, hist *history.Store) *App {
	a := &App{
		cfg:     cfg,
		sched:   sched,
		history: hist,
		alerts:  NewAlertTracker(),
		ctx:     ctx,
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

	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()

	status := model.ComputeStatus(snapshots, cfg.WarnThresholdPercent, cfg.CritThresholdPercent)
	if a.winTray != nil {
		a.winTray.SetIcon(IconForStatus(status))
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
	a.winTray.SetIcon(IconForStatus(model.StatusUnknown))
	if sched != nil {
		sched.Start(a.ctx)
	}

	go func() {
		<-a.ctx.Done()
		a.winTray.Quit()
	}()
}

func (a *App) onExit() {
	a.mu.RLock()
	sched := a.sched
	a.mu.RUnlock()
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
