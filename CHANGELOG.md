# Changelog

All notable changes to `agent-quota` will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Add `docs/ROADMAP.md` covering `v0.3` (multi-account disambiguation & in-place detail drill-down) and `v0.4` (local sampling & sparkline).

### Fixed
- Fix repository and Releases links in `docs/index.html` and `README.md` to point to `haoyinag/AgentQuota`.

## [0.2.0] - 2026-12-18

### Added
- Reusable preset balance engine (`HTTPBalanceProvider`) and 4 new mainstream providers:
  - **OpenRouter** (`GET /api/v1/credits`, `OPENROUTER_API_KEY`)
  - **Moonshot / Kimi** (`GET /v1/users/me/balance`, `MOONSHOT_API_KEY`)
  - **SiliconFlow** (`GET /v1/user/info`, `SILICONFLOW_API_KEY`)
  - **One-API / New-API** compatible gateways (`/v1/dashboard/billing/*`, `ONEAPI_BASE_URL` + `ONEAPI_API_KEY`)
- Cross-platform single-instance protection (Windows `CreateMutexW` + macOS/Linux kernel `flock`).
- Clickable `?` (models/plan info) and `!` (full error details) header buttons in the Windows hover popup with in-place view switching.

### Fixed
- Hover popup now avoids covering the tray icon when opened from the Windows overflow flyout.
- Right-click context menu now hides the hover popup and suppresses hover re-triggers while open; "查看详情" reliably pins the popup.
- Automatically strip UTF-8 BOM when loading `config.json` on Windows, deduplicate provider IDs in scheduler, and unify DeepSeek group heading.

## [0.1.0] - 2026-12-17

### Added
- Native Windows system tray application (`agent-quota.exe`) with dynamic status icon (green/yellow/red/gray) and borderless dark hover popup card.
- **Google Antigravity** provider (`agy usage --json`) with silent execution (`CREATE_NO_WINDOW`), automatic retries, and stale-cache fallback.
- **VS Code Codex** local read-only provider scanning `~/.codex/sessions/**/*.jsonl` using true JSON event timestamps.
- **Claude Code** local read-only provider aggregating 5h and 7d token usage from `~/.claude/projects/**/*.jsonl` (auto-hidden when inactive).
- **DeepSeek** official balance API provider (`GET /user/balance`) supporting currency display.
- **Custom Provider** support via user-configured external commands outputting `model.Snapshot` JSON.
- Dual-speed asynchronous scheduler (12s local / 60s remote) with persistent local cache (`cache.json`) for instant startup display.
- Auto-Discovery: automatically skips providers that are not installed or configured.
- Cross-platform build tags (`windows` / `darwin` / `linux`) and headless CLI runner on macOS & Linux.
- Right-click context menu: Details, Refresh Now, Autostart (HKCU Run), Open Config Folder, Quit.
