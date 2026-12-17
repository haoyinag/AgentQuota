package main

import (
	"context"
	"time"

	"github.com/haoyinag/TokenUsage/internal/config"
	"github.com/haoyinag/TokenUsage/internal/model"
	"github.com/haoyinag/TokenUsage/internal/provider"
	"github.com/haoyinag/TokenUsage/internal/scheduler"
	"github.com/haoyinag/TokenUsage/internal/tray"
)

func main() {
	cfg, _ := config.Load()

	var providers []provider.Provider
	if cfg.EnableAntigravity {
		providers = append(providers, provider.NewAntigravity(
			cfg.AgyCommand,
			time.Duration(cfg.AgyTimeoutSeconds)*time.Second,
			cfg.AgyRetries,
		))
	}
	if cfg.EnableCodex {
		providers = append(providers, provider.NewCodex(
			cfg.CodexSessionsDir,
			cfg.CodexMaxScanFiles,
		))
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var app *tray.App
	sched := scheduler.New(
		providers,
		time.Duration(cfg.LocalRefreshSeconds)*time.Second,
		time.Duration(cfg.RemoteRefreshSeconds)*time.Second,
		func(snapshots []model.Snapshot) {
			if app != nil {
				app.HandleUpdate(snapshots)
			}
		},
	)

	app = tray.NewApp(ctx, cfg, sched)
	app.Run()
}
