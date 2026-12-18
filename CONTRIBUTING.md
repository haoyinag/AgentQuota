# Contributing to `agent-quota`

Thank you for your interest in contributing! `agent-quota` is designed to stay lightweight, local-first, and easy to extend.

## Development Setup

- Go 1.24+
- Run tests:
  ```bash
  go test -v ./...
  ```
- Build on Windows:
  ```powershell
  .\build.ps1
  ```

## Adding a New Agent Provider

1. Create a new file under `internal/provider/<agent>.go`.
2. Implement `provider.Provider` (`ID()`, `Name()`, `Kind()`, `Fetch(ctx)`).
3. Implement `provider.Detectable` (`Available() bool`) so Auto-Discovery skips the provider cleanly when not installed/configured.
4. Register the provider in `internal/config/config.go` and `cmd/agent-quota/main.go`.
5. Add unit tests with mocked JSON/JSONL/HTTP fixtures in `internal/provider/` (never commit real API keys or personal session logs).

## Pull Request Guidelines

- Keep PRs focused and small.
- Ensure `go vet ./...` and `go test ./...` pass.
- Update `README.md` if you add a new provider or configuration field.
