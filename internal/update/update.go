package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultReleasesAPI  = "https://api.github.com/repos/haoyinag/AgentQuota/releases/latest"
	DefaultReleasesPage = "https://github.com/haoyinag/AgentQuota/releases/latest"
	allowedURLPrefix    = "https://github.com/haoyinag/AgentQuota/"
)

// Result holds the outcome of a manual, user-initiated release check.
type Result struct {
	CurrentVersion string
	LatestVersion  string
	HasUpdate      bool
	ReleaseURL     string
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Draft   bool   `json:"draft"`
}

// CheckLatest queries GitHub Releases for the latest published version.
// This function is strictly invoked on explicit user action (never polled in the background).
func CheckLatest(ctx context.Context, currentVersion string) (Result, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	return CheckLatestFromURL(ctx, currentVersion, DefaultReleasesAPI, client)
}

// CheckLatestFromURL queries the given GitHub-compatible releases/latest endpoint.
func CheckLatestFromURL(ctx context.Context, currentVersion, apiURL string, client *http.Client) (Result, error) {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "agent-quota/"+strings.TrimPrefix(strings.TrimSpace(currentVersion), "v"))

	resp, err := client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Result{}, fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return Result{}, fmt.Errorf("decode release response: %w", err)
	}
	latest := strings.TrimSpace(rel.TagName)
	if latest == "" {
		return Result{}, fmt.Errorf("latest release tag is empty")
	}

	releaseURL := strings.TrimSpace(rel.HTMLURL)
	if !IsSafeReleaseURL(releaseURL) {
		releaseURL = DefaultReleasesPage
	}

	return Result{
		CurrentVersion: normalizeTag(currentVersion),
		LatestVersion:  normalizeTag(latest),
		HasUpdate:      CompareVersions(currentVersion, latest) < 0,
		ReleaseURL:     releaseURL,
	}, nil
}

// IsSafeReleaseURL verifies that an external release URL points to this repository on GitHub.
func IsSafeReleaseURL(rawURL string) bool {
	return strings.HasPrefix(strings.TrimSpace(rawURL), allowedURLPrefix)
}

func normalizeTag(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return "v0.0.0"
	}
	if !strings.HasPrefix(s, "v") && !strings.HasPrefix(s, "V") {
		return "v" + s
	}
	return "v" + s[1:]
}

// CompareVersions compares two semantic versions (with or without leading "v").
// Returns -1 if a < b, 0 if a == b, and 1 if a > b.
func CompareVersions(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	for i := 0; i < 3; i++ {
		if pa.nums[i] < pb.nums[i] {
			return -1
		}
		if pa.nums[i] > pb.nums[i] {
			return 1
		}
	}
	// Release version > prerelease version (e.g. v0.7.0 > v0.7.0-rc.1).
	switch {
	case pa.pre == "" && pb.pre != "":
		return 1
	case pa.pre != "" && pb.pre == "":
		return -1
	case pa.pre < pb.pre:
		return -1
	case pa.pre > pb.pre:
		return 1
	default:
		return 0
	}
}

type semver struct {
	nums [3]int
	pre  string
}

func parseSemver(raw string) semver {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var out semver
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		out.pre = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	for i := 0; i < len(parts) && i < 3; i++ {
		if n, err := strconv.Atoi(parts[i]); err == nil && n >= 0 {
			out.nums[i] = n
		}
	}
	return out
}
