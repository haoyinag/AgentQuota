package provider

import (
	"time"

	"github.com/haoyinag/agent-quota/internal/config"
)

// BuildFromConfig constructs and auto-discovers all available providers for cfg.
func BuildFromConfig(cfg config.Config) []Provider {
	var candidates []Provider
	if cfg.EnableAntigravity {
		candidates = append(candidates, NewAntigravity(
			cfg.AgyCommand,
			time.Duration(cfg.AgyTimeoutSeconds)*time.Second,
			cfg.AgyRetries,
		))
	}
	if cfg.EnableCodex {
		candidates = append(candidates, NewCodex(
			cfg.EffectiveCodexSessionsDir(),
			cfg.CodexMaxScanFiles,
		))
	}
	if cfg.EnableClaudeCode {
		candidates = append(candidates, NewClaudeCode(
			cfg.EffectiveClaudeProjectsDir(),
			cfg.ClaudeCodeMaxScanFiles,
		))
	}
	if cfg.EnableDeepSeek {
		candidates = append(candidates, NewDeepSeek(
			cfg.DeepSeekAPIKey,
			cfg.DeepSeekEndpoint,
		))
	}
	if cfg.EnableOpenRouter {
		candidates = append(candidates, NewOpenRouter(
			cfg.OpenRouterAPIKey,
			cfg.OpenRouterEndpoint,
		))
	}
	if cfg.EnableMoonshot {
		candidates = append(candidates, NewMoonshot(
			cfg.MoonshotAPIKey,
			cfg.MoonshotEndpoint,
		))
	}
	if cfg.EnableSiliconFlow {
		candidates = append(candidates, NewSiliconFlow(
			cfg.SiliconFlowAPIKey,
			cfg.SiliconFlowEndpoint,
		))
	}
	if cfg.EnableOneAPI {
		candidates = append(candidates, NewOneAPI(
			cfg.OneAPIBaseURL,
			cfg.OneAPIKey,
			cfg.OneAPICurrency,
		))
	}
	for _, acctCfg := range cfg.BalanceAccounts {
		if p := NewBalanceAccount(acctCfg); p != nil {
			candidates = append(candidates, p)
		}
	}
	for _, customCfg := range cfg.CustomProviders {
		candidates = append(candidates, NewCustom(customCfg))
	}

	providers := make([]Provider, 0, len(candidates))
	for _, p := range candidates {
		if IsAvailable(p) {
			providers = append(providers, p)
		}
	}
	return providers
}
