package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/model"
)

// CustomProvider executes a user-configured external command that prints a model.Snapshot JSON.
type CustomProvider struct {
	cfg     config.CustomProviderConfig
	NowFunc func() time.Time
}

func NewCustom(cfg config.CustomProviderConfig) *CustomProvider {
	if cfg.TimeoutSeconds <= 0 {
		cfg.TimeoutSeconds = 15
	}
	if cfg.ID == "" {
		cfg.ID = strings.ToLower(strings.ReplaceAll(cfg.Name, " ", "-"))
	}
	return &CustomProvider{
		cfg:     cfg,
		NowFunc: time.Now,
	}
}

func (p *CustomProvider) ID() string   { return p.cfg.ID }
func (p *CustomProvider) Name() string { return p.cfg.Name }
func (p *CustomProvider) Kind() SourceKind {
	if strings.EqualFold(p.cfg.Kind, "local") {
		return SourceLocal
	}
	return SourceRemote
}

func (p *CustomProvider) Available() bool {
	return p.cfg.Enabled && strings.TrimSpace(p.cfg.Command) != ""
}

func (p *CustomProvider) Fetch(ctx context.Context) (model.Snapshot, error) {
	nowFn := time.Now
	if p.NowFunc != nil {
		nowFn = p.NowFunc
	}
	now := nowFn()

	runCtx, cancel := context.WithTimeout(ctx, time.Duration(p.cfg.TimeoutSeconds)*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, p.cfg.Command, p.cfg.Args...)
	hideCmdWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			err = fmt.Errorf("%w (%s)", err, msg)
		}
		return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: err.Error()}, err
	}

	var snap model.Snapshot
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &snap); err != nil {
		return model.Snapshot{ProviderID: p.ID(), ProviderName: p.Name(), FetchedAt: now, Err: err.Error()}, err
	}
	if snap.ProviderID == "" {
		snap.ProviderID = p.ID()
	}
	if snap.ProviderName == "" {
		snap.ProviderName = p.Name()
	}
	snap.FetchedAt = now
	return snap, nil
}
