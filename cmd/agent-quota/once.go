package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/model"
	"github.com/haoyinag/agent-quota/internal/provider"
	"github.com/haoyinag/agent-quota/internal/tray"
)

type onceJSONOutput struct {
	Text      string           `json:"text"`       // Compact status bar text (Waybar / SwiftBar / tmux)
	Tooltip   string           `json:"tooltip"`    // Multi-line summary tooltip
	Class     string           `json:"class"`      // "ok" | "warn" | "crit" | "unknown"
	Status    string           `json:"status"`     // Same semantic status string
	UpdatedAt time.Time        `json:"updated_at"` // Fetch completion timestamp
	Snapshots []model.Snapshot `json:"snapshots"`
}

func runOnce(asJSON bool) int {
	cfg, _ := config.Load()
	providers := provider.BuildFromConfig(cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	snaps := make([]model.Snapshot, len(providers))
	var wg sync.WaitGroup
	for i, p := range providers {
		wg.Add(1)
		go func(idx int, prov provider.Provider) {
			defer wg.Done()
			snap, _ := prov.Fetch(ctx)
			snaps[idx] = snap
		}(i, p)
	}
	wg.Wait()

	now := time.Now()
	if !asJSON {
		fmt.Println(tray.FormatTooltip(snaps, now))
		return 0
	}

	st := model.ComputeStatus(snaps, cfg.WarnThresholdPercent, cfg.CritThresholdPercent)
	statusStr := "unknown"
	switch st {
	case model.StatusOK:
		statusStr = "ok"
	case model.StatusWarn:
		statusStr = "warn"
	case model.StatusCrit:
		statusStr = "crit"
	}

	text := "AQ --"
	if minPct, ok := model.MinRemaining(snaps); ok {
		text = fmt.Sprintf("AQ %.0f%%", math.Round(minPct))
	} else if len(snaps) > 0 {
		text = fmt.Sprintf("AQ %d", len(snaps))
	}

	payload := onceJSONOutput{
		Text:      text,
		Tooltip:   tray.FormatTooltip(snaps, now),
		Class:     statusStr,
		Status:    statusStr,
		UpdatedAt: now,
		Snapshots: snaps,
	}
	enc, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		fmt.Printf("{\"error\":%q}\n", err.Error())
		return 1
	}
	fmt.Println(string(enc))
	return 0
}
