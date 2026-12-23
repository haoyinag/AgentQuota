package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/model"
)

const codexLiveTimeout = 6 * time.Second

type codexRPCResponse struct {
	ID     json.RawMessage `json:"id"`
	Error  *codexRPCError  `json:"error"`
	Result *codexRPCResult `json:"result"`
}

type codexRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type codexRPCResult struct {
	RateLimits *codexAppServerRateLimits `json:"rateLimits"`
}

type codexAppServerRateLimits struct {
	LimitID   string                `json:"limitId"`
	PlanType  string                `json:"planType"`
	Primary   *codexAppServerWindow `json:"primary"`
	Secondary *codexAppServerWindow `json:"secondary"`
}

type codexAppServerWindow struct {
	UsedPercent        float64 `json:"usedPercent"`
	WindowDurationMins int     `json:"windowDurationMins"`
	ResetsAt           int64   `json:"resetsAt"`
}

// findCodexBinary locates a native codex binary from VS Code / Cursor extensions or PATH.
// Prefers the native binary bundled with the OpenAI Codex IDE extension (fast Rust binary, works even without CLI install).
func findCodexBinary() string {
	if extBin := findCodexExtensionBinary(); extBin != "" {
		return extBin
	}
	if runtime.GOOS == "windows" {
		if p, err := exec.LookPath("codex.exe"); err == nil && p != "" {
			return p
		}
	}
	if p, err := exec.LookPath("codex"); err == nil && p != "" {
		// On Windows avoid .ps1 scripts that exec.Command cannot run directly.
		if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(p), ".ps1") {
			return ""
		}
		return p
	}
	return ""
}

func findCodexExtensionBinary() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	binName := "codex"
	if runtime.GOOS == "windows" {
		binName = "codex.exe"
	}

	extRoots := []string{
		filepath.Join(home, ".vscode", "extensions"),
		filepath.Join(home, ".vscode-insiders", "extensions"),
		filepath.Join(home, ".cursor", "extensions"),
		filepath.Join(home, ".windsurf", "extensions"),
	}

	var candidates []string
	for _, root := range extRoots {
		pattern := filepath.Join(root, "openai.chatgpt-*", "bin", "*", binName)
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		for _, m := range matches {
			if info, err := os.Stat(m); err == nil && !info.IsDir() {
				candidates = append(candidates, m)
			}
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	// Reverse sort so the highest extension version directory comes first.
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i] > candidates[j]
	})
	return candidates[0]
}

// fetchCodexLiveViaAppServer queries the local codex binary via JSON-RPC `account/rateLimits/read`.
// Consumes zero tokens and delegates all auth/Keychain/refresh handling to the official codex binary.
func fetchCodexLiveViaAppServer(ctx context.Context, binary string, now time.Time) (model.Snapshot, error) {
	if binary == "" {
		return model.Snapshot{}, errors.New("codex binary not found")
	}

	tctx, cancel := context.WithTimeout(ctx, codexLiveTimeout)
	defer cancel()

	cmd := exec.CommandContext(tctx, binary, "app-server")
	hideCmdWindow(cmd)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return model.Snapshot{}, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return model.Snapshot{}, err
	}
	cmd.Stderr = io.Discard

	if err := cmd.Start(); err != nil {
		return model.Snapshot{}, err
	}
	defer func() {
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	ver := strings.TrimPrefix(config.Version, "v")
	if ver == "" {
		ver = "0.7.1"
	}
	reqs := fmt.Sprintf(
		"{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"clientInfo\":{\"name\":\"agent-quota\",\"version\":%q}}}\n"+
			"{\"jsonrpc\":\"2.0\",\"method\":\"initialized\",\"params\":{}}\n"+
			"{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"account/rateLimits/read\",\"params\":{}}\n",
		ver,
	)
	if _, err := io.WriteString(stdin, reqs); err != nil {
		return model.Snapshot{}, err
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		snap, matched, err := ParseCodexAppServerRateLimits(line, now)
		if !matched {
			continue
		}
		if err != nil {
			return model.Snapshot{}, err
		}
		return snap, nil
	}
	if err := scanner.Err(); err != nil {
		return model.Snapshot{}, err
	}
	if tctx.Err() != nil {
		return model.Snapshot{}, tctx.Err()
	}
	return model.Snapshot{}, errors.New("codex app-server closed before returning rateLimits")
}

// ParseCodexAppServerRateLimits parses a JSON-RPC response line for `account/rateLimits/read` (id == 2).
// Returns (snapshot, matchedID2, error).
func ParseCodexAppServerRateLimits(line []byte, now time.Time) (model.Snapshot, bool, error) {
	var resp codexRPCResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		return model.Snapshot{}, false, nil
	}
	idStr := strings.TrimSpace(string(resp.ID))
	if idStr != "2" && idStr != `"2"` {
		return model.Snapshot{}, false, nil
	}
	if resp.Error != nil {
		return model.Snapshot{}, true, fmt.Errorf("codex rateLimits error (%d): %s", resp.Error.Code, resp.Error.Message)
	}
	if resp.Result == nil || resp.Result.RateLimits == nil {
		return model.Snapshot{}, true, errors.New("codex rateLimits response missing rateLimits payload")
	}

	rl := resp.Result.RateLimits
	buckets := make([]model.Bucket, 0, 2)
	if rl.Primary != nil {
		buckets = append(buckets, buildCodexBucket(model.Window5H, &codexLimitWindow{
			UsedPercent:   rl.Primary.UsedPercent,
			WindowMinutes: rl.Primary.WindowDurationMins,
			ResetsAt:      rl.Primary.ResetsAt,
		}, now))
	}
	if rl.Secondary != nil {
		buckets = append(buckets, buildCodexBucket(model.WindowWeekly, &codexLimitWindow{
			UsedPercent:   rl.Secondary.UsedPercent,
			WindowMinutes: rl.Secondary.WindowDurationMins,
			ResetsAt:      rl.Secondary.ResetsAt,
		}, now))
	}
	if len(buckets) == 0 {
		return model.Snapshot{}, true, errors.New("codex rateLimits response contained no quota windows")
	}

	desc := "Codex live quota"
	if rl.PlanType != "" {
		desc = fmt.Sprintf("Plan: %s", rl.PlanType)
	}

	return model.Snapshot{
		ProviderID:   "codex",
		ProviderName: "VS Code Codex",
		ProviderType: "codex",
		SourceTag:    "订阅",
		SourceHint:   "codex app-server (live)",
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
	}, true, nil
}
