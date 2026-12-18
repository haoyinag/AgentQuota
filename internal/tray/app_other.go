//go:build !windows

package tray

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/model"
	"github.com/haoyinag/agent-quota/internal/scheduler"
)

// App provides a lightweight headless/CLI runner on macOS and Linux
// while sharing the exact same providers and dual-speed scheduler.
type App struct {
	cfg   config.Config
	sched *scheduler.Scheduler
	ctx   context.Context
}

func NewApp(ctx context.Context, cfg config.Config, sched *scheduler.Scheduler) *App {
	return &App{
		cfg:   cfg,
		sched: sched,
		ctx:   ctx,
	}
}

func (a *App) Run() {
	a.sched.Start(a.ctx)
	defer a.sched.Stop()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-a.ctx.Done():
	case <-sigCh:
	}
}

func (a *App) HandleUpdate(snapshots []model.Snapshot) {
	fmt.Println(FormatTooltip(snapshots, time.Now()))
	fmt.Println("---")
}
