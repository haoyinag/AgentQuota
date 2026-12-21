# AGENTS.md — Repository Guardrails for AI Coding Agents & Contributors

This document is the long-term architectural contract for `agent-quota` (`https://github.com/haoyinag/AgentQuota`). Any AI agent or contributor working on this repo across any machine MUST follow these rules.

## 1. Product Identity & Hard Boundaries
- **Local-first, zero telemetry, zero credential hosting**: never send user data to third-party servers or hardcode/log API keys.
- **Single-binary, zero external runtime/UI dependencies**: pure Go (`1.24+`) stdlib + native OS APIs only. Do **NOT** introduce WebView, Electron, Fyne, GTK, or third-party tray/chart libraries.
- **0.5-second glance UX**: keep the popup flat, scannable, and distraction-free. Do **NOT** add hover-triggered secondary flyout windows or a heavy settings window.

## 2. Architecture & Cross-Platform Isolation
- Core logic (`internal/config`, `internal/model`, `internal/provider`, `internal/scheduler`, `internal/history`, `internal/tray/{presentation,alert,icon,tooltip,agent_prompt}.go`) MUST stay 100% cross-platform and unit-testable on Windows, macOS, and Linux.
- OS-specific code MUST be isolated via Go build tags / filename suffixes (`*_windows.go` vs `*_other.go` or `*_darwin.go` / `*_linux.go`).
- Every new feature touching `internal/tray` or `internal/autostart` MUST preserve compilation for `windows/amd64`, `darwin/arm64`, and `linux/amd64`.

## 3. Hard-Won Invariants (Do Not Regress)
- **No `sync.RWMutex` re-entrancy**: `DetailPopup.dpi` MUST remain `atomic.Uint32`. Never call locking helpers from inside `p.mu.Lock()` / `p.mu.RLock()`.
- **Zero-flicker Win32 rendering**: `WM_ERASEBKGND` returns `1`, `InvalidateRect` uses `bErase=0`, and `paint()` MUST render via offscreen double-buffering (`CreateCompatibleDC` + `BitBlt`).
- **Win32 callback safety**: `popupWndProc` and `winTrayWndProc` MUST retain `defer recover()` guards.
- **Win32 layout & popup stability**: `DrawTextW` must include `DT_NOPREFIX`; switching views (`viewList`/`viewInfo`/`viewError`/`viewDetail`) keeps height `max(listH, viewH)` to prevent bottom-anchored shrink glitches; right-click menu hides popup and suppresses hover while open.
- **UTF-8 BOM tolerance**: `config.Load()` MUST strip UTF-8 BOM (`0xEF 0xBB 0xBF`) so Notepad/PowerShell edits never silently fall back to defaults.
- **Data accuracy**: Codex reads true JSON event `timestamp` (NTFS `ModTime` lags on active `.jsonl`); only `WindowBalance <= 0` triggers zero-balance critical alert (`WindowUsed` never alerts).
- **Single-instance lock**: when manually testing a freshly built Windows binary, stop the running `agent-quota.exe` first or the new process will exit immediately.

## 4. Verification & Release Commands
Before committing or releasing:
```powershell
go vet ./...
go test -count=1 ./...
go build -ldflags "-s -w -H=windowsgui" -o dist/agent-quota.exe ./cmd/agent-quota
$env:GOOS="darwin"; $env:GOARCH="arm64"; go build -o dist/agent-quota-darwin-arm64 ./cmd/agent-quota
$env:GOOS="linux";  $env:GOARCH="amd64"; go build -o dist/agent-quota-linux-amd64 ./cmd/agent-quota
```
- Never run `git tag -f` to overwrite published releases; always use `.\release.ps1 <vX.Y.Z> "<message>"`.
