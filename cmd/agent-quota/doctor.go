package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/provider"
)

// runDoctor validates config.json, lists discovered providers, and dry-runs enabled custom_providers
// so users or AI Coding Agents can verify new integrations before reloading the tray app.
func runDoctor() int {
	exePath, _ := os.Executable()
	fmt.Printf("Version:     %s\n", config.Version)
	fmt.Printf("Binary:      %s\n", exePath)
	fmt.Printf("Config path: %s\n", config.Path())
	fmt.Printf("Scripts dir: %s\n", config.ScriptsDir())
	cfg, err := config.Load()
	if err != nil {
		fmt.Printf("[FAIL] config.json parse error: %v\n", err)
		return 1
	}
	fmt.Printf("[OK]   config.json loaded (popup_trigger=%s, popup_auto_hide_seconds=%d, notifications=%v)\n",
		cfg.EffectivePopupTrigger(), cfg.PopupAutoHideSeconds, cfg.NotificationsEnabled())

	providers := provider.BuildFromConfig(cfg)
	fmt.Printf("[OK]   discovered %d active provider(s):\n", len(providers))
	for _, p := range providers {
		kindStr := "remote"
		if p.Kind() == provider.SourceLocal {
			kindStr = "local"
		}
		fmt.Printf("       - id=%s name=%q kind=%s\n", p.ID(), p.Name(), kindStr)
	}

	if len(cfg.CustomProviders) == 0 {
		fmt.Println("[INFO] no custom_providers configured.")
		return 0
	}

	failed := 0
	fmt.Printf("\nValidating %d custom_provider(s):\n", len(cfg.CustomProviders))
	for _, cp := range cfg.CustomProviders {
		if !cp.Enabled {
			fmt.Printf("[SKIP] %s (disabled)\n", cp.ID)
			continue
		}
		p := provider.NewCustom(cp)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		snap, err := p.Fetch(ctx)
		cancel()
		if err != nil {
			fmt.Printf("[FAIL] %s: %v\n", cp.ID, err)
			failed++
			continue
		}
		bucketCount := 0
		for _, g := range snap.Groups {
			bucketCount += len(g.Buckets)
		}
		if len(snap.Groups) == 0 || bucketCount == 0 {
			fmt.Printf("[FAIL] %s: returned empty groups/buckets\n", cp.ID)
			failed++
			continue
		}
		fmt.Printf("[OK]   %s: %d group(s), %d bucket(s)\n", cp.ID, len(snap.Groups), bucketCount)
	}

	if failed > 0 {
		fmt.Printf("\nDoctor finished with %d failure(s).\n", failed)
		return 1
	}
	fmt.Println("\nDoctor finished: all checks passed. Right-click tray -> 重载配置 to apply.")
	return 0
}
