package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

// AntigravityProvider fetches quota via `agy usage --json`.
type AntigravityProvider struct {
	Command string
	Timeout time.Duration
	Retries int
	NowFunc func() time.Time
	// ExecFunc allows tests to inject mock command output.
	ExecFunc func(ctx context.Context, cmd string, args ...string) ([]byte, error)
	// DetectAppFunc allows tests to override local Antigravity desktop app detection.
	DetectAppFunc func() bool
}

func NewAntigravity(command string, timeout time.Duration, retries int) *AntigravityProvider {
	if command == "" {
		command = "agy"
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	if retries < 0 {
		retries = 0
	}
	return &AntigravityProvider{
		Command: command,
		Timeout: timeout,
		Retries: retries,
		NowFunc: time.Now,
	}
}

func (p *AntigravityProvider) ID() string       { return "antigravity" }
func (p *AntigravityProvider) Name() string     { return "Google Antigravity" }
func (p *AntigravityProvider) Kind() SourceKind { return SourceRemote }

func (p *AntigravityProvider) Available() bool {
	if p.ExecFunc != nil {
		return true
	}
	if _, err := exec.LookPath(p.Command); err == nil {
		return true
	}
	return p.isDesktopInstalled()
}

func (p *AntigravityProvider) isDesktopInstalled() bool {
	if p.DetectAppFunc != nil {
		return p.DetectAppFunc()
	}
	return detectAntigravityAppInstalled()
}

func detectAntigravityAppInstalled() bool {
	home, _ := os.UserHomeDir()
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = append(candidates, "/Applications/Antigravity.app")
		if home != "" {
			candidates = append(candidates,
				filepath.Join(home, "Applications", "Antigravity.app"),
				filepath.Join(home, ".gemini", "antigravity"),
			)
		}
	case "windows":
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			candidates = append(candidates, filepath.Join(localAppData, "Programs", "Antigravity"))
		}
		if home != "" {
			candidates = append(candidates, filepath.Join(home, ".gemini", "antigravity"))
		}
	default:
		if home != "" {
			candidates = append(candidates, filepath.Join(home, ".gemini", "antigravity"))
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return true
		}
	}
	return false
}

func missingAgyCLIError(command string) string {
	shortcut := "Ctrl+Shift+P"
	if runtime.GOOS == "darwin" {
		shortcut = "Cmd+Shift+P"
	}
	return fmt.Sprintf("已检测到 Antigravity 客户端，但未找到 %s CLI。请在 Antigravity 中按 %s 执行 \"Install 'agy' command in PATH\"，或点击「复制接入提示词」自动安装，完成后点击刷新。", command, shortcut)
}

func (p *AntigravityProvider) Fetch(ctx context.Context) (model.Snapshot, error) {
	now := time.Now
	if p.NowFunc != nil {
		now = p.NowFunc
	}

	if p.ExecFunc == nil {
		if _, err := exec.LookPath(p.Command); err != nil {
			msg := missingAgyCLIError(p.Command)
			return model.Snapshot{
				ProviderID:   p.ID(),
				ProviderName: p.Name(),
				ProviderType: "antigravity",
				SourceTag:    "订阅",
				FetchedAt:    now(),
				Err:          msg,
			}, fmt.Errorf("%s", msg)
		}
	}

	var lastErr error
	attempts := p.Retries + 1
	for i := 0; i < attempts; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now(), Err: ctx.Err().Error()}, ctx.Err()
			case <-time.After(time.Duration(i) * 1500 * time.Millisecond):
			}
		}

		runCtx, cancel := context.WithTimeout(ctx, p.Timeout)
		out, err := p.run(runCtx)
		cancel()
		if err != nil {
			lastErr = err
			continue
		}

		snap, err := ParseAntigravityJSON(out, now())
		if err != nil {
			lastErr = err
			continue
		}
		snap.ProviderType = "antigravity"
		snap.SourceTag = "订阅"
		snap.SourceHint = p.Command + " usage --json"
		return snap, nil
	}

	return model.Snapshot{
		ProviderID:   p.ID(),
		ProviderName: p.Name(),
		FetchedAt:    now(),
		Err:          lastErr.Error(),
	}, lastErr
}

func (p *AntigravityProvider) run(ctx context.Context) ([]byte, error) {
	if p.ExecFunc != nil {
		return p.ExecFunc(ctx, p.Command, "usage", "--json")
	}
	cmd := exec.CommandContext(ctx, p.Command, "usage", "--json")
	hideCmdWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return nil, fmt.Errorf("agy usage failed: %w (%s)", err, errMsg)
		}
		return nil, fmt.Errorf("agy usage failed: %w", err)
	}
	return stdout.Bytes(), nil
}

type agyUsageResponse struct {
	Status  string `json:"status"`
	Command struct {
		Name string `json:"name"`
		Data struct {
			Groups []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Buckets     []struct {
					ID                string  `json:"id"`
					Name              string  `json:"name"`
					Window            string  `json:"window"`
					RemainingFraction float64 `json:"remaining_fraction"`
					ResetTime         string  `json:"reset_time"`
				} `json:"buckets"`
			} `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

// ParseAntigravityJSON parses raw `agy usage --json` output into a Snapshot.
func ParseAntigravityJSON(raw []byte, fetchedAt time.Time) (model.Snapshot, error) {
	raw = bytes.TrimSpace(raw)
	// Some CLI versions may emit leading non-JSON lines; locate first '{'.
	if idx := bytes.IndexByte(raw, '{'); idx > 0 {
		raw = raw[idx:]
	}
	var resp agyUsageResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return model.Snapshot{}, fmt.Errorf("parse agy json: %w", err)
	}
	if len(resp.Command.Data.Groups) == 0 {
		return model.Snapshot{}, fmt.Errorf("agy json has no quota groups (status=%q)", resp.Status)
	}

	groups := make([]model.Group, 0, len(resp.Command.Data.Groups))
	for _, g := range resp.Command.Data.Groups {
		var b5h, bw *model.Bucket
		var others []model.Bucket

		for _, b := range g.Buckets {
			pct := model.ClampPercent(b.RemainingFraction * 100.0)
			var resetAt *time.Time
			if strings.TrimSpace(b.ResetTime) != "" {
				if t, err := time.Parse(time.RFC3339, b.ResetTime); err == nil {
					resetAt = &t
				}
			}
			win := model.WindowType(strings.ToLower(strings.TrimSpace(b.Window)))
			bucket := model.Bucket{
				Window:           win,
				RemainingPercent: pct,
				ResetAt:          resetAt,
			}
			switch win {
			case model.Window5H:
				b5h = &bucket
			case model.WindowWeekly:
				bw = &bucket
			default:
				others = append(others, bucket)
			}
		}

		ordered := make([]model.Bucket, 0, 2+len(others))
		if b5h != nil {
			ordered = append(ordered, *b5h)
		}
		if bw != nil {
			ordered = append(ordered, *bw)
		}
		ordered = append(ordered, others...)

		groups = append(groups, model.Group{
			ID:          strings.ToLower(strings.ReplaceAll(g.Name, " ", "-")),
			Name:        g.Name,
			ShortName:   shortAgyGroupName(g.Name),
			Description: g.Description,
			Buckets:     ordered,
		})
	}

	return model.Snapshot{
		ProviderID:   "antigravity",
		ProviderName: "Google Antigravity",
		Groups:       groups,
		FetchedAt:    fetchedAt,
	}, nil
}

func shortAgyGroupName(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "gemini"):
		return "AGY Gem"
	case strings.Contains(lower, "claude") || strings.Contains(lower, "gpt") || strings.Contains(lower, "3p"):
		return "AGY 3P"
	default:
		if len(name) <= 10 {
			return "AGY " + name
		}
		return "AGY " + name[:7]
	}
}
