## Summary

<!-- Briefly describe what this PR changes and why. -->

## Related Issue

<!-- e.g. Closes #123, Fixes #456, or "N/A" -->

## Type of Change

- [ ] Bug fix (non-breaking change that fixes an issue)
- [ ] New feature / new provider (non-breaking change that adds functionality)
- [ ] Refactor / performance improvement
- [ ] Documentation / CI / tooling update
- [ ] Breaking change (fix or feature that alters existing config or CLI behavior)

## Testing & Verification

<!-- Describe how you tested your changes (OS, commands, edge cases). -->

- [ ] `gofmt -l .` returns no unformatted files
- [ ] `go vet ./...` passes
- [ ] `go test -count=1 ./...` passes
- [ ] Cross-platform builds verified (`windows/amd64`, `darwin/arm64`, `linux/amd64`) when touching OS-specific code (`internal/tray` or `internal/autostart`)

## Checklist

- [ ] Adheres to local-first, zero-telemetry, zero-external-UI-dependency principles (see [AGENTS.md](../AGENTS.md))
- [ ] No real API keys, tokens, credentials, or personal session logs included in code or test fixtures
- [ ] Updated `README.md` / `README_zh.md` (and `CHANGELOG.md` if appropriate) for user-facing changes
