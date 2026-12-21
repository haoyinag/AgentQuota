package main

import (
	"context"
	"path/filepath"
	"time"

	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/model"
	"github.com/haoyinag/agent-quota/internal/provider"
	"github.com/haoyinag/agent-quota/internal/scheduler"
	"github.com/haoyinag/agent-quota/internal/tray"
)

func main() {
	if !tray.AcquireSingleInstance() {
		return
	}
	cfg, _ := config.Load()

	var candidates []provider.Provider
	if cfg.EnableAntigravity {
		candidates = append(candidates, provider.NewAntigravity(
			cfg.AgyCommand,
			time.Duration(cfg.AgyTimeoutSeconds)*time.Second,
			cfg.AgyRetries,
		))
	}
	if cfg.EnableCodex {
		candidates = append(candidates, provider.NewCodex(
			cfg.CodexSessionsDir,
			cfg.CodexMaxScanFiles,
		))
	}
	if cfg.EnableClaudeCode {
		candidates = append(candidates, provider.NewClaudeCode(
			cfg.ClaudeProjectsDir,
			cfg.ClaudeCodeMaxScanFiles,
		))
	}
	if cfg.EnableDeepSeek {
		candidates = append(candidates, provider.NewDeepSeek(
			cfg.DeepSeekAPIKey,
			cfg.DeepSeekEndpoint,
		))
	}
	if cfg.EnableOpenRouter {
		candidates = append(candidates, provider.NewOpenRouter(
			cfg.OpenRouterAPIKey,
			cfg.OpenRouterEndpoint,
		))
	}
	if cfg.EnableMoonshot {
		candidates = append(candidates, provider.NewMoonshot(
			cfg.MoonshotAPIKey,
			cfg.MoonshotEndpoint,
		))
	}
	if cfg.EnableSiliconFlow {
		candidates = append(candidates, provider.NewSiliconFlow(
			cfg.SiliconFlowAPIKey,
			cfg.SiliconFlowEndpoint,
		))
	}
	if cfg.EnableOneAPI {
		candidates = append(candidates, provider.NewOneAPI(
			cfg.OneAPIBaseURL,
			cfg.OneAPIKey,
			cfg.OneAPICurrency,
		))
	}
	for _, acctCfg := range cfg.BalanceAccounts {
		if p := provider.NewBalanceAccount(acctCfg); p != nil {
			candidates = append(candidates, p)
		}
	}
	for _, customCfg := range cfg.CustomProviders {
		candidates = append(candidates, provider.NewCustom(customCfg))
	}

	// Auto-Discovery: only activate providers that are installed/configured on this machine.
	var providers []provider.Provider
	for _, p := range candidates {
		if provider.IsAvailable(p) {
			providers = append(providers, p)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var app *tray.App
	sched := scheduler.New(
		providers,
		time.Duration(cfg.LocalRefreshSeconds)*time.Second,
		time.Duration(cfg.RemoteRefreshSeconds)*time.Second,
		filepath.Join(config.Dir(), "cache.json"),
		func(snapshots []model.Snapshot) {
			if app != nil {
				app.HandleUpdate(snapshots)
			}
		},
	)

	app = tray.NewApp(ctx, cfg, sched)
	app.Run()
}
