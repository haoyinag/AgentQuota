package main

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/haoyinag/agent-quota/internal/autostart"
	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/history"
	"github.com/haoyinag/agent-quota/internal/model"
	"github.com/haoyinag/agent-quota/internal/provider"
	"github.com/haoyinag/agent-quota/internal/scheduler"
	"github.com/haoyinag/agent-quota/internal/tray"
)

func main() {
	wantDoctor := false
	wantOnce := false
	wantJSON := false
	wantReplace := false
	for _, arg := range os.Args[1:] {
		switch arg {
		case "--doctor", "-doctor", "doctor":
			wantDoctor = true
		case "--once", "-once":
			wantOnce = true
		case "--json", "-json":
			wantJSON = true
		case "--replace", "-replace":
			wantReplace = true
		}
	}
	if wantDoctor {
		os.Exit(runDoctor())
	}
	if wantOnce || wantJSON {
		os.Exit(runOnce(wantJSON))
	}

	tray.InitDPIAwareness()
	if !tray.AcquireSingleInstanceWithOptions(wantReplace) {
		return
	}
	_ = autostart.SyncPathIfEnabled(config.AppName)
	cfg, _ := config.Load()

	providers := provider.BuildFromConfig(cfg)
	histStore := history.Open(filepath.Join(config.Dir(), "history.jsonl"))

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

	app = tray.NewApp(ctx, cfg, sched, histStore)
	app.Run()
}
