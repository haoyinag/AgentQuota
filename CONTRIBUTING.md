# Contributing to `agent-quota`

Thank you for your interest in contributing! `agent-quota` is designed to stay **local-first, zero-telemetry, single-binary, and distraction-free**.

By participating in this project, you agree to abide by our [Code of Conduct](CODE_OF_CONDUCT.md). Before making non-trivial architectural changes, please also read [AGENTS.md](AGENTS.md) for the repository's core invariants.

---

## Development Setup

### Prerequisites
- **Go 1.24+**
- **Windows**: Standard Go toolchain (pure Win32 syscalls, no CGO required)
- **macOS**: Xcode Command Line Tools (`CGO_ENABLED=1` for native AppKit/Cocoa menu-bar build)
- **Linux**: Standard Go toolchain

### Common Commands

```powershell
# Format & static analysis
gofmt -l .
go vet ./...

# Run unit tests (without cache)
go test -count=1 ./...

# Windows: build GUI binary (no console window)
.\build.ps1
# or directly:
go build -ldflags "-s -w -H=windowsgui" -o dist/agent-quota.exe ./cmd/agent-quota
```

```bash
# Linux / macOS: run tests with race detector
go test -race -count=1 ./...

# macOS native Cocoa menu-bar binary
CGO_ENABLED=1 go build -ldflags "-s -w" -o dist/agent-quota ./cmd/agent-quota

# Cross-compile verification (from any OS)
GOOS=darwin GOARCH=arm64 go build -o dist/agent-quota-darwin-arm64 ./cmd/agent-quota
GOOS=linux  GOARCH=amd64 go build -o dist/agent-quota-linux-amd64 ./cmd/agent-quota
```

> **Windows Tip**: Because `agent-quota` uses a single-instance lock, stop any running `agent-quota.exe` (or run with `--replace`) when testing a freshly built binary.

---

## Adding a New Agent Provider

1. Create a new file under `internal/provider/<agent>.go` (or add a preset in `internal/provider/balance_presets.go` if it is a standard HTTP balance API).
2. Implement `provider.Provider` (`ID()`, `Name()`, `Kind()`, `Fetch(ctx)`).
3. Implement `provider.Detectable` (`Available() bool`) so Auto-Discovery cleanly skips the provider when not installed or configured.
4. Register the provider in `internal/config/config.go` and `internal/provider/registry.go`.
5. Add unit tests using mocked JSON/JSONL/HTTP fixtures in `internal/provider/` (**never** commit real API keys, tokens, or personal session logs).
6. Update the Supported Providers table in both [README.md](README.md) and [README_zh.md](README_zh.md).

---

## Commit & Pull Request Guidelines

- **Keep PRs focused and small**: One logical fix, feature, or provider per PR.
- **Commit messages**: Follow [Conventional Commits](https://www.conventionalcommits.org/) where practical (e.g., `feat(provider): add ...`, `fix(tray): ...`, `docs: ...`).
- **Cross-platform isolation**: Keep core packages (`internal/config`, `internal/model`, `internal/provider`, `internal/scheduler`, `internal/history`) 100% cross-platform. Put OS-specific code in `*_windows.go`, `*_darwin.go`, `*_linux.go`, or `*_other.go`.
- **Verification before opening a PR**:
  - `gofmt -l .` produces no output
  - `go vet ./...` passes
  - `go test -count=1 ./...` passes
  - Cross-platform builds succeed if touching `internal/tray` or `internal/autostart`
- **Documentation**: Update `README.md` and `README_zh.md` for user-facing changes (and `CHANGELOG.md` when appropriate).
