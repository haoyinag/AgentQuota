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
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

// CodexProvider reads local VS Code Codex session JSONL files.
type CodexProvider struct {
	SessionsDir  string
	MaxScanFiles int
	NowFunc      func() time.Time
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
	if p.SessionsDir == "" {
		return false
	}
	info, err := os.Stat(p.SessionsDir)
	return err == nil && info.IsDir()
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

	files, err := collectRecentJSONL(p.SessionsDir, p.MaxScanFiles)
	if err != nil {
		return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: err.Error()}, err
	}
	if len(files) == 0 {
		err := fmt.Errorf("no codex session files found in %s", p.SessionsDir)
		return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: err.Error()}, err
	}

	var bestSnap model.Snapshot
	var bestTS time.Time
	foundAny := false

	for _, f := range files {
		if ctx.Err() != nil {
			return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: ctx.Err().Error()}, ctx.Err()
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
		return bestSnap, nil
	}

	err = fmt.Errorf("no rate_limits event found in recent %d codex sessions", len(files))
	return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: err.Error()}, err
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
