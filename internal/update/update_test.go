package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"v0.6.4", "v0.7.0", -1},
		{"0.6.4", "v0.7.0", -1},
		{"v0.7.0", "v0.7.0", 0},
		{"v0.7.1", "v0.7.0", 1},
		{"v1.0.0", "v0.9.9", 1},
		{"v0.7.0-rc.1", "v0.7.0", -1},
		{"v0.7.0", "v0.7.0-rc.1", 1},
		{"v0.7.0-alpha", "v0.7.0-beta", -1},
		{"v0.7.0+meta", "v0.7.0", 0},
	}
	for _, tc := range tests {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestIsSafeReleaseURL(t *testing.T) {
	if !IsSafeReleaseURL("https://github.com/haoyinag/AgentQuota/releases/tag/v0.7.0") {
		t.Fatalf("expected official release URL to be allowed")
	}
	if IsSafeReleaseURL("https://evil.example.com/AgentQuota/releases/tag/v0.7.0") {
		t.Fatalf("expected external URL to be rejected")
	}
	if IsSafeReleaseURL("javascript:alert(1)") {
		t.Fatalf("expected javascript URL to be rejected")
	}
}

func TestCheckLatestFromURL_HasUpdate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v0.8.0","html_url":"https://github.com/haoyinag/AgentQuota/releases/tag/v0.8.0"}`))
	}))
	defer srv.Close()

	res, err := CheckLatestFromURL(context.Background(), "v0.7.0", srv.URL, srv.Client())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.HasUpdate {
		t.Fatalf("expected HasUpdate=true, got false")
	}
	if res.LatestVersion != "v0.8.0" || res.CurrentVersion != "v0.7.0" {
		t.Fatalf("unexpected versions: %+v", res)
	}
	if res.ReleaseURL != "https://github.com/haoyinag/AgentQuota/releases/tag/v0.8.0" {
		t.Fatalf("unexpected release URL: %s", res.ReleaseURL)
	}
}

func TestCheckLatestFromURL_UpToDateAndUnsafeURLFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v0.7.0","html_url":"https://untrusted.example/release"}`))
	}))
	defer srv.Close()

	res, err := CheckLatestFromURL(context.Background(), "v0.7.0", srv.URL, srv.Client())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.HasUpdate {
		t.Fatalf("expected HasUpdate=false, got true")
	}
	if res.ReleaseURL != DefaultReleasesPage {
		t.Fatalf("expected fallback to DefaultReleasesPage, got %s", res.ReleaseURL)
	}
}

func TestCheckLatestFromURL_Errors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	if _, err := CheckLatestFromURL(context.Background(), "v0.7.0", srv.URL, srv.Client()); err == nil {
		t.Fatalf("expected error on HTTP 403")
	}
}
