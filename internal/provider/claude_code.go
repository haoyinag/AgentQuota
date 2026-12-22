package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

// ClaudeCodeProvider reads local ~/.claude/projects/**/*.jsonl session logs
// and aggregates local token consumption over 5h and 7d rolling windows.
type ClaudeCodeProvider struct {
	ProjectsDir  string
	MaxScanFiles int
	NowFunc      func() time.Time
}

func NewClaudeCode(projectsDir string, maxScanFiles int) *ClaudeCodeProvider {
	if maxScanFiles <= 0 {
		maxScanFiles = 30
	}
	return &ClaudeCodeProvider{
		ProjectsDir:  projectsDir,
		MaxScanFiles: maxScanFiles,
		NowFunc:      time.Now,
	}
}

func (p *ClaudeCodeProvider) ID() string       { return "claude-code" }
func (p *ClaudeCodeProvider) Name() string     { return "Claude Code" }
func (p *ClaudeCodeProvider) Kind() SourceKind { return SourceLocal }

func (p *ClaudeCodeProvider) Available() bool {
	if p.ProjectsDir == "" {
		return false
	}
	info, err := os.Stat(p.ProjectsDir)
	return err == nil && info.IsDir()
}

type claudeLogEntry struct {
	Timestamp string `json:"timestamp"`
	Message   *struct {
		Usage *struct {
			InputTokens              int64 `json:"input_tokens"`
			OutputTokens             int64 `json:"output_tokens"`
			CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
			CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

func (p *ClaudeCodeProvider) Fetch(ctx context.Context) (model.Snapshot, error) {
	nowFn := time.Now
	if p.NowFunc != nil {
		nowFn = p.NowFunc
	}
	now := nowFn()

	files, err := collectRecentJSONL(p.ProjectsDir, p.MaxScanFiles)
	if err != nil {
		return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: err.Error()}, err
	}
	if len(files) == 0 {
		err := fmt.Errorf("no claude code session logs in %s", p.ProjectsDir)
		return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: err.Error()}, err
	}

	cutoff5h := now.Add(-5 * time.Hour)
	cutoff7d := now.Add(-7 * 24 * time.Hour)

	var tokens5h, tokens7d int64
	var latestTS time.Time
	for _, f := range files {
		if ctx.Err() != nil {
			return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: ctx.Err().Error()}, ctx.Err()
		}
		// Skip files not modified within 7 days.
		if f.modTime.Before(cutoff7d) {
			continue
		}
		t5, t7, evTS := scanClaudeFileTokens(f.path, cutoff5h, cutoff7d)
		tokens5h += t5
		tokens7d += t7
		if evTS.After(latestTS) {
			latestTS = evTS
		}
	}

	if tokens7d == 0 {
		// Hide inactive Claude Code when there has been zero usage in the last 7 days.
		return model.Snapshot{
			ProviderID:   p.ID(),
			ProviderName: p.Name(),
			FetchedAt:    now,
		}, nil
	}

	return model.Snapshot{
		ProviderID:   p.ID(),
		ProviderName: p.Name(),
		ProviderType: "claude-code",
		SourceTag:    "CLI",
		SourceHint:   p.ProjectsDir,
		Groups: []model.Group{
			{
				ID:          "claude-code",
				Name:        "Claude Code (本地统计)",
				ShortName:   "Claude",
				Description: "Local JSONL token usage",
				Buckets: []model.Bucket{
					{
						Window:     model.Window5H,
						Kind:       model.MetricTokens,
						Label:      "5h",
						TokenCount: tokens5h,
					},
					{
						Window:     model.WindowWeekly,
						Kind:       model.MetricTokens,
						Label:      "周",
						TokenCount: tokens7d,
					},
				},
			},
		},
		FetchedAt:      now,
		LastActivityAt: latestTS,
	}, nil
}

func scanClaudeFileTokens(path string, cutoff5h, cutoff7d time.Time) (int64, int64, time.Time) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, time.Time{}
	}
	defer f.Close()

	var t5, t7 int64
	var latestTS time.Time
	scanner := bufio.NewScanner(f)
	// Support large JSONL lines up to 4 MB.
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var entry claudeLogEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			continue
		}
		if entry.Message == nil || entry.Message.Usage == nil || entry.Timestamp == "" {
			continue
		}
		ts, err := time.Parse(time.RFC3339Nano, entry.Timestamp)
		if err != nil {
			continue
		}
		if ts.Before(cutoff7d) {
			continue
		}
		if ts.After(latestTS) {
			latestTS = ts
		}
		u := entry.Message.Usage
		total := u.InputTokens + u.OutputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
		t7 += total
		if !ts.Before(cutoff5h) {
			t5 += total
		}
	}
	return t5, t7, latestTS
}
