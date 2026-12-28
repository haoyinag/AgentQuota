package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/haoyinag/agent-quota/internal/autostart"
	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/history"
	"github.com/haoyinag/agent-quota/internal/model"
	"github.com/haoyinag/agent-quota/internal/provider"
	"github.com/haoyinag/agent-quota/internal/scheduler"
	"github.com/haoyinag/agent-quota/internal/shortcut"
	"github.com/haoyinag/agent-quota/internal/tray"
)

func main() {
	wantDoctor := false
	wantOnce := false
	wantJSON := false
	wantReplace := false
	wantQuit := false
	wantUninstall := false
	wantPurge := false
	wantSilent := false
	wantVersion := false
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
		case "--quit", "-quit", "quit":
			wantQuit = true
		case "--uninstall", "-uninstall", "uninstall":
			wantUninstall = true
		case "--purge", "-purge":
			wantPurge = true
		case "--silent", "-silent":
			wantSilent = true
		case "--version", "-version", "-v":
			wantVersion = true
		}
	}
	if wantVersion {
		con := attachParentConsole()
		con.Print(fmt.Sprintf("%s %s", config.AppName, config.Version), true)
		con.Close()
		return
	}
	if wantUninstall {
		os.Exit(runUninstall(wantPurge, wantSilent))
	}
	if wantQuit {
		os.Exit(runQuit(wantSilent))
	}
	if wantDoctor {
		con := attachParentConsole()
		code := runDoctor()
		con.Close()
		os.Exit(code)
	}
	if wantOnce || wantJSON {
		con := attachParentConsole()
		code := runOnce(wantJSON)
		con.Close()
		os.Exit(code)
	}

	tray.InitDPIAwareness()
	if !tray.AcquireSingleInstanceWithOptions(wantReplace) {
		return
	}
	defer tray.ReleaseSingleInstance()
	_ = autostart.SyncPathIfEnabled(config.AppName)
	go func() {
		_ = shortcut.Ensure()
	}()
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
