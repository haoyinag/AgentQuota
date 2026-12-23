package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

const codexLiveCacheTTL = 55 * time.Second

// CodexProvider reads live VS Code Codex rate limits via the local `codex app-server` binary
// (syncing across devices without needing a local chat first) and falls back to scanning
// local `~/.codex/sessions/**/*.jsonl` files.
type CodexProvider struct {
	SessionsDir      string
	MaxScanFiles     int
	NowFunc          func() time.Time
	DisableLiveFetch bool
	LiveFetcher      func(ctx context.Context, now time.Time) (model.Snapshot, error)

	liveMu     sync.Mutex
	liveSnap   model.Snapshot
	liveAt     time.Time
	hasLive    bool
	liveBinary string
	binChecked bool
}

func NewCodex(sessionsDir string, maxScanFiles int) *CodexProvider {
	if maxScanFiles <= 0 {
		maxScanFiles = 20
	}
	return &CodexProvider{
		SessionsDir:  sessionsDir,
		MaxScanFiles: maxScanFiles,
		NowFunc:      time.Now,
	}
}

func (p *CodexProvider) ID() string       { return "codex" }
func (p *CodexProvider) Name() string     { return "VS Code Codex" }
func (p *CodexProvider) Kind() SourceKind { return SourceLocal }

func (p *CodexProvider) Available() bool {
	if p.SessionsDir != "" {
		if info, err := os.Stat(p.SessionsDir); err == nil && info.IsDir() {
			return true
		}
	}
	if !p.DisableLiveFetch {
		return p.resolveBinary() != ""
	}
	return false
}

func (p *CodexProvider) resolveBinary() string {
	p.liveMu.Lock()
	defer p.liveMu.Unlock()
	if !p.binChecked {
		p.liveBinary = findCodexBinary()
		p.binChecked = true
	}
	return p.liveBinary
}

type fileEntry struct {
	path    string
	modTime time.Time
}

func (p *CodexProvider) Fetch(ctx context.Context) (model.Snapshot, error) {
	nowFn := time.Now
	if p.NowFunc != nil {
		nowFn = p.NowFunc
	}
	now := nowFn()

	// 1. Scan local JSONL first (fast, <2ms) so we know local activity timestamp and have an immediate fallback.
	localSnap, localTS, hasLocal, localErr := p.fetchFromLocalJSONL(ctx, now)
	if ctx.Err() != nil {
		return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: ctx.Err().Error()}, ctx.Err()
	}

	// 2. Try live cloud quota via local `codex app-server` (cached for 55s, bypassed on manual refresh).
	if !p.DisableLiveFetch {
		liveSnap, liveAt, liveOK := p.fetchLiveCached(ctx, now)
		if liveOK {
			// If a local chat occurred more recently than our last live fetch, prefer the fresher local event.
			if hasLocal && localTS.After(liveAt) {
				return localSnap, nil
			}
			liveSnap.FetchedAt = now
			if hasLocal && !localTS.IsZero() {
				liveSnap.LastActivityAt = localTS
			}
			return liveSnap, nil
		}
	}

	// 3. Fallback to local JSONL snapshot. If all windows in the local log have already expired,
	// annotate Description honestly so cross-device users aren't misled by a stale 100%.
	if hasLocal {
		if allBucketsExpired(localSnap, now) && len(localSnap.Groups) > 0 {
			if localSnap.Groups[0].Description != "" {
				localSnap.Groups[0].Description += " · 本地旧日志(待同步)"
			} else {
				localSnap.Groups[0].Description = "本地旧日志(待同步)"
			}
		}
		return localSnap, nil
	}

	if localErr == nil {
		localErr = fmt.Errorf("no codex quota available from live app-server or %s", p.SessionsDir)
	}
	return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: localErr.Error()}, localErr
}

func (p *CodexProvider) fetchLiveCached(ctx context.Context, now time.Time) (model.Snapshot, time.Time, bool) {
	force := IsForceRefresh(ctx)

	p.liveMu.Lock()
	if !force && p.hasLive && now.Sub(p.liveAt) < codexLiveCacheTTL {
		snap := p.liveSnap
		at := p.liveAt
		p.liveMu.Unlock()
		return snap, at, true
	}
	p.liveMu.Unlock()

	var (
		snap model.Snapshot
		err  error
	)
	if p.LiveFetcher != nil {
		snap, err = p.LiveFetcher(ctx, now)
	} else {
		bin := p.resolveBinary()
		if bin == "" {
			return model.Snapshot{}, time.Time{}, false
		}
		snap, err = fetchCodexLiveViaAppServer(ctx, bin, now)
	}
	if err != nil {
		p.liveMu.Lock()
		// On transient error, reuse a recent live snapshot (up to 5m) rather than flapping back to stale 100%.
		if p.hasLive && now.Sub(p.liveAt) < 5*time.Minute {
			cached := p.liveSnap
			at := p.liveAt
			p.liveMu.Unlock()
			return cached, at, true
		}
		p.liveMu.Unlock()
		return model.Snapshot{}, time.Time{}, false
	}

	p.liveMu.Lock()
	p.liveSnap = snap
	p.liveAt = now
	p.hasLive = true
	p.liveMu.Unlock()
	return snap, now, true
}

func (p *CodexProvider) fetchFromLocalJSONL(ctx context.Context, now time.Time) (model.Snapshot, time.Time, bool, error) {
	if p.SessionsDir == "" {
		return model.Snapshot{}, time.Time{}, false, fmt.Errorf("codex sessions dir not configured")
	}
	files, err := collectRecentJSONL(p.SessionsDir, p.MaxScanFiles)
	if err != nil {
		return model.Snapshot{}, time.Time{}, false, err
	}
	if len(files) == 0 {
		return model.Snapshot{}, time.Time{}, false, fmt.Errorf("no codex session files found in %s", p.SessionsDir)
	}

	var bestSnap model.Snapshot
	var bestTS time.Time
	foundAny := false

	for _, f := range files {
		if ctx.Err() != nil {
			return model.Snapshot{}, time.Time{}, false, ctx.Err()
		}
		snap, evTS, found, err := parseLatestRateLimitsFromFile(f.path, now)
		if err != nil || !found {
			continue
		}
		// Compare by actual JSON event timestamp (NTFS ModTime can lag on actively-written files).
		if !foundAny || evTS.After(bestTS) {
			bestSnap = snap
			bestTS = evTS
			foundAny = true
		}
	}

	if foundAny {
		bestSnap.ProviderType = "codex"
		bestSnap.SourceTag = "订阅"
		bestSnap.SourceHint = p.SessionsDir
		bestSnap.LastActivityAt = bestTS
		return bestSnap, bestTS, true, nil
	}

	return model.Snapshot{}, time.Time{}, false, fmt.Errorf("no rate_limits event found in recent %d codex sessions", len(files))
}

func allBucketsExpired(snap model.Snapshot, now time.Time) bool {
	if len(snap.Groups) == 0 {
		return false
	}
	hasAnyReset := false
	for _, g := range snap.Groups {
		for _, b := range g.Buckets {
			if b.ResetAt == nil {
				return false
			}
			hasAnyReset = true
			if b.ResetAt.After(now) {
				return false
			}
		}
	}
	return hasAnyReset
}

func collectRecentJSONL(root string, limit int) ([]fileEntry, error) {
	if _, err := os.Stat(root); err != nil {
		return nil, err
	}
	var entries []fileEntry
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		entries = append(entries, fileEntry{path: path, modTime: info.ModTime()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].modTime.After(entries[j].modTime)
	})
	if len(entries) > limit {
		entries = entries[:limit]
	}
	return entries, nil
}

type codexEventLine struct {
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Payload   struct {
		Type       string           `json:"type"`
		RateLimits *codexRateLimits `json:"rate_limits"`
	} `json:"payload"`
}

type codexRateLimits struct {
	PlanType  string            `json:"plan_type"`
	Primary   *codexLimitWindow `json:"primary"`
	Secondary *codexLimitWindow `json:"secondary"`
}

type codexLimitWindow struct {
	UsedPercent   float64 `json:"used_percent"`
	WindowMinutes int     `json:"window_minutes"`
	ResetsAt      int64   `json:"resets_at"`
}

// parseLatestRateLimitsFromFile reads a JSONL file from the end in chunks
// to quickly locate the latest event_msg with payload.type == "token_count" and rate_limits.
func parseLatestRateLimitsFromFile(path string, now time.Time) (model.Snapshot, time.Time, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return model.Snapshot{}, time.Time{}, false, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return model.Snapshot{}, time.Time{}, false, err
	}
	size := info.Size()
	if size == 0 {
		return model.Snapshot{}, time.Time{}, false, nil
	}

	const chunkSize int64 = 64 * 1024
	var remainder []byte
	offset := size

	for offset > 0 {
		readSize := chunkSize
		if offset < readSize {
			readSize = offset
		}
		offset -= readSize

		buf := make([]byte, readSize)
		if _, err := f.ReadAt(buf, offset); err != nil && err != io.EOF {
			return model.Snapshot{}, time.Time{}, false, err
		}

		combined := append(buf, remainder...)
		lines := bytes.Split(combined, []byte{'\n'})

		startIdx := 0
		if offset > 0 {
			remainder = append([]byte(nil), lines[0]...)
			startIdx = 1
		} else {
			remainder = nil
		}

		for i := len(lines) - 1; i >= startIdx; i-- {
			line := bytes.TrimSpace(lines[i])
			if len(line) == 0 || !bytes.Contains(line, []byte(`"rate_limits"`)) {
				continue
			}
			if snap, evTS, ok := ParseCodexEventLine(line, now); ok {
				if evTS.IsZero() {
					evTS = info.ModTime()
				}
				return snap, evTS, true, nil
			}
		}
	}

	return model.Snapshot{}, time.Time{}, false, nil
}

// ParseCodexEventLine parses a single JSONL line into a Snapshot and its event timestamp.
func ParseCodexEventLine(line []byte, now time.Time) (model.Snapshot, time.Time, bool) {
	var ev codexEventLine
	if err := json.Unmarshal(line, &ev); err != nil {
		return model.Snapshot{}, time.Time{}, false
	}
	if ev.Type != "event_msg" || ev.Payload.Type != "token_count" || ev.Payload.RateLimits == nil {
		return model.Snapshot{}, time.Time{}, false
	}

	var evTS time.Time
	if ev.Timestamp != "" {
		if t, err := time.Parse(time.RFC3339Nano, ev.Timestamp); err == nil {
			evTS = t
		}
	}

	rl := ev.Payload.RateLimits
	buckets := make([]model.Bucket, 0, 2)
	if rl.Primary != nil {
		buckets = append(buckets, buildCodexBucket(model.Window5H, rl.Primary, now))
	}
	if rl.Secondary != nil {
		buckets = append(buckets, buildCodexBucket(model.WindowWeekly, rl.Secondary, now))
	}
	if len(buckets) == 0 {
		return model.Snapshot{}, time.Time{}, false
	}

	desc := "Local Codex session"
	if rl.PlanType != "" {
		desc = fmt.Sprintf("Plan: %s", rl.PlanType)
	}

	return model.Snapshot{
		ProviderID:   "codex",
		ProviderName: "VS Code Codex",
		Groups: []model.Group{
			{
				ID:          "codex",
				Name:        "VS Code Codex",
				ShortName:   "Codex",
				Description: desc,
				Buckets:     buckets,
			},
		},
		FetchedAt: now,
	}, evTS, true
}

func buildCodexBucket(win model.WindowType, w *codexLimitWindow, now time.Time) model.Bucket {
	var resetAt *time.Time
	remaining := model.ClampPercent(100.0 - w.UsedPercent)
	if w.ResetsAt > 0 {
		t := time.Unix(w.ResetsAt, 0).UTC()
		resetAt = &t
		if !t.After(now) {
			remaining = 100.0
		}
	}
	return model.Bucket{
		Window:           win,
		RemainingPercent: remaining,
		ResetAt:          resetAt,
	}
}
