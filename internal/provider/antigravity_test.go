package provider

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestAntigravityDesktopInstalledWithoutCLISurfacesGuidance(t *testing.T) {
	p := NewAntigravity("nonexistent-agy-binary-xyz", 2*time.Second, 2)
	p.DetectAppFunc = func() bool { return true }

	if !p.Available() {
		t.Fatalf("expected Available()=true when Antigravity desktop is detected even without agy CLI")
	}

	snap, err := p.Fetch(context.Background())
	if err == nil {
		t.Fatalf("expected missing CLI error when agy binary is absent")
	}
	if snap.ProviderID != "antigravity" || snap.ProviderType != "antigravity" {
		t.Fatalf("unexpected provider identity: id=%q type=%q", snap.ProviderID, snap.ProviderType)
	}
	if !strings.Contains(snap.Err, "已检测到 Antigravity 客户端") {
		t.Fatalf("expected user-friendly missing CLI guidance, got: %q", snap.Err)
	}
}

func TestAntigravityUnavailableWhenNeitherCLINorDesktopExists(t *testing.T) {
	p := NewAntigravity("nonexistent-agy-binary-xyz", 2*time.Second, 0)
	p.DetectAppFunc = func() bool { return false }

	if p.Available() {
		t.Fatalf("expected Available()=false when neither agy CLI nor Antigravity desktop exists")
	}
}
