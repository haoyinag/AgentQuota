package tray

import (
	"context"
	"os"
	"os/exec"
	"time"

	"github.com/haoyinag/agent-quota/internal/autostart"
	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/model"
	"github.com/haoyinag/agent-quota/internal/scheduler"
)

// App wires the native Win32 tray icon, hover detail popup, and scheduler together.
type App struct {
	cfg     config.Config
	sched   *scheduler.Scheduler
	popup   *DetailPopup
	winTray *WinTray
	ctx     context.Context
}

func NewApp(ctx context.Context, cfg config.Config, sched *scheduler.Scheduler) *App {
	a := &App{
		cfg:   cfg,
		sched: sched,
		ctx:   ctx,
	}
	a.winTray = &WinTray{
		onReady: a.onReady,
		onExit:  a.onExit,
		onHover: func(x, y int32) {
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
			a.sched.RefreshAll(a.ctx)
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

// HandleUpdate updates tray icon and detail popup when new snapshots arrive.
func (a *App) HandleUpdate(snapshots []model.Snapshot) {
	now := time.Now()
	status := model.ComputeStatus(snapshots, a.cfg.WarnThresholdPercent, a.cfg.CritThresholdPercent)
	if a.winTray != nil {
		a.winTray.SetIcon(IconForStatus(status))
	}
	if a.popup != nil {
		a.popup.Update(snapshots, now)
	}
}

func (a *App) onReady() {
	a.popup = NewDetailPopup(a.cfg.WarnThresholdPercent, a.cfg.CritThresholdPercent)
	a.winTray.SetIcon(IconForStatus(model.StatusUnknown))
	a.sched.Start(a.ctx)

	go func() {
		<-a.ctx.Done()
		a.winTray.Quit()
	}()
}

func (a *App) onExit() {
	a.sched.Stop()
	if a.popup != nil {
		a.popup.Close()
	}
}

func openExplorer(dir string) {
	_ = os.MkdirAll(dir, 0o755)
	_ = exec.Command("explorer.exe", dir).Start()
}
