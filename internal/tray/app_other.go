//go:build !windows && (!darwin || !cgo)

package tray

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/history"
	"github.com/haoyinag/agent-quota/internal/model"
	"github.com/haoyinag/agent-quota/internal/provider"
	"github.com/haoyinag/agent-quota/internal/scheduler"
)

// App provides a lightweight headless/CLI runner on macOS and Linux
// with history sampling, native OS low-quota notifications, and SIGHUP config hot-reload.
type App struct {
	mu      sync.RWMutex
	cfg     config.Config
	sched   *scheduler.Scheduler
	history *history.Store
	alerts  *AlertTracker
	ctx     context.Context
}

func NewApp(ctx context.Context, cfg config.Config, sched *scheduler.Scheduler, hist *history.Store) *App {
	return &App{
		cfg:     cfg,
		sched:   sched,
		history: hist,
		alerts:  NewAlertTracker(),
		ctx:     ctx,
	}
}

func (a *App) Run() {
	a.mu.RLock()
	sched := a.sched
	a.mu.RUnlock()
	if sched != nil {
		sched.Start(a.ctx)
	}
	defer func() {
		a.mu.RLock()
		cur := a.sched
		a.mu.RUnlock()
		if cur != nil {
			cur.Stop()
		}
	}()

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	for {
		select {
		case <-a.ctx.Done():
			return
		case sig := <-sigCh:
			if sig == syscall.SIGHUP {
				a.reloadConfig()
				continue
			}
			return
		}
	}
}

func (a *App) HandleUpdate(snapshots []model.Snapshot) {
	now := time.Now()
	if a.history != nil {
		a.history.Record(snapshots, now)
	}

	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()

	if cfg.NotificationsEnabled() && a.alerts != nil {
		if ev := a.alerts.Evaluate(snapshots, cfg.CritThresholdPercent); ev != nil {
			sendDesktopNotification(ev.Title, ev.Message)
		}
	}

	fmt.Println(FormatTooltip(snapshots, now))
	fmt.Println("---")
}

func (a *App) reloadConfig() {
	newCfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agent-quota] config reload failed: %v\n", err)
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
	newSched.Start(a.ctx)
	fmt.Printf("[agent-quota] reloaded config (%d active providers)\n", len(providers))
}

func sendDesktopNotification(title, body string) {
	switch runtime.GOOS {
	case "darwin":
		if _, err := exec.LookPath("osascript"); err == nil {
			esc := func(s string) string {
				s = strings.ReplaceAll(s, "\\", "\\\\")
				s = strings.ReplaceAll(s, "\"", "\\\"")
				return strings.ReplaceAll(s, "\n", " ")
			}
			script := fmt.Sprintf(`display notification "%s" with title "%s"`, esc(body), esc(title))
			_ = exec.Command("osascript", "-e", script).Start()
		}
	default:
		if _, err := exec.LookPath("notify-send"); err == nil {
			_ = exec.Command("notify-send", title, body).Start()
		}
	}
}
