# Changelog

All notable changes to `agent-quota` will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.7.3] - 2026-12-28

### Added
- **Windows Start Menu & Linux desktop launcher auto-registration**: Automatically creates/updates a per-user Windows Start Menu shortcut (`%APPDATA%\Microsoft\Windows\Start Menu\Programs\Agent Quota.lnk`) via native Win32 COM `IShellLinkW` + `IPersistFile` (zero subprocesses, Scoop installs skipped to avoid duplicates) and a Linux XDG `.desktop` entry (`~/.local/share/applications/agent-quota.desktop`) on startup, and cleanly removes them on `--uninstall`.
- **macOS App metadata**: Added `LSApplicationCategoryType` (`public.app-category.developer-tools`) to `AgentQuota.app`'s `Info.plist`.

### Fixed
- **Homebrew Tap CI auto-sync**: Isolated `Checkout packaging templates` to `path: _packaging` with `clean: false` in `.github/workflows/release.yml` so `dist/SHA256SUMS.txt` is preserved and `haoyinag/homebrew-tap` updates reliably on every release.

## [0.7.2] - 2026-12-24

### Fixed
- **macOS menu-bar popover intermittent stickiness**: Added global outside-click event monitoring (`NSEvent addGlobalMonitorForEventsMatchingMask:`), `Esc` key dismissal, `applicationDidResignActive:` dismissal, and explicit `makeKeyAndOrderFront:` on popover open in `tray_darwin.m` so clicking anywhere outside the popover reliably closes it even after idle background refreshes.
- **macOS context menu & popover size jitter**: Added `NSMenuDelegate` tracking and state diffing so periodic 12s background refreshes no longer unconditionally rebuild `gMenu` while open or rewrite unchanged `gPopover.contentSize`.
- **Homebrew docs**: Updated `README.md` and `README_zh.md` upgrade/uninstall commands to use the full tap identifier `haoyinag/tap/agent-quota`.

## [0.7.1] - 2026-12-23

### Added
- **Cross-device live VS Code Codex quota sync**: `CodexProvider` now queries live cloud rate limits (`account/rateLimits/read`) via the local `codex app-server` binary (auto-discovered from VS Code / VS Code Insiders / Cursor / Windsurf `openai.chatgpt-*` extensions or `PATH`, consuming zero tokens and delegating auth/Keychain to the official binary). Devices that haven't sent a Codex message yet (e.g. Mac after using Codex on Windows) now immediately sync real-time remaining quotas on startup and manual refresh, instead of showing a stale 100%.
- **Honest stale-log fallback**: When offline or when `codex` binary is unavailable, falls back to local `~/.codex/sessions/**/*.jsonl` scanning and explicitly annotates expired logs as `本地旧日志(待同步)`.

## [0.7.0] - 2026-12-23

### Added
- **Cross-platform CLI lifecycle commands**: Added `--quit` (graceful stop via `wmTrayQuit`/`NIM_DELETE` on Windows or `SIGTERM` on macOS/Linux), `--uninstall` (stops background instance and removes OS autostart registration), `--uninstall --purge` (also removes config/cache directory), `--silent`, and `--version`.
- **Seamless Windows upgrade & zero ghost tray icon**: Upgraded the duplicate-instance prompt to an interactive `MB_YESNO` takeover dialog so double-clicking a new binary can gracefully close the previous version (preventing ghost tray icons) and launch immediately; `--replace` also prefers graceful shutdown before falling back to `Kill()`.
- **Manual "Check for Updates" tray menu (Windows & macOS)**: Added an explicit user-triggered **检查更新** menu item (zero background polling) that queries GitHub Releases and opens the official release page on confirmation via native `MessageBoxW` / `NSAlert`.
- **Hardened Scoop & Homebrew upgrade/uninstall hooks**: Added `pre_install`/`pre_uninstall` hooks to `packaging/scoop/agent-quota.json`, added `uninstall launchctl` + `signal: ["TERM", "agent-quota"]` to `packaging/homebrew/Casks/agent-quota.rb`, synced the Cask template automatically in `.github/workflows/release.yml`, and documented full upgrade/uninstall steps in `README.md` and `README_zh.md`.

### Fixed
- **Multi-user Linux/macOS lock conflict**: Moved the Unix single-instance `flock` file from shared `/tmp/agent-quota.lock` to per-user `config.Dir()/agent-quota.lock`.
- **Windows CLI console UTF-16 output**: Used `WriteConsoleW` (UTF-16) and pipe detection (`GetFileType`) for `-H=windowsgui` CLI subcommands so Chinese output renders cleanly on GBK/CP936 PowerShell/CMD without breaking piped stdout.

## [0.6.4] - 2026-12-23

### Added
- **Bilingual GitHub homepage & showcase visuals**: Switched default `README.md` to English with a top-level language switcher to `README_zh.md`, added a looping interactive showcase GIF (`docs/assets/demo.gif`) and `1280×640` GitHub Social Preview (`docs/assets/social-preview.png`), and upgraded `docs/agent-setup-prompt.md` to English + Simplified Chinese.
- **Open-source community governance & templates**: Added `CODE_OF_CONDUCT.md`, `.github/PULL_REQUEST_TEMPLATE.md`, structured YAML Issue Forms (`bug_report.yml`, `feature_request.yml`, `provider_request.yml`, `config.yml`), and `.github/dependabot.yml`.
- **Hardened CI & updated documentation**: Added least-privilege `permissions`, `gofmt` formatting gate, and Linux/macOS `-race` test checks to `.github/workflows/ci.yml`; expanded `CONTRIBUTING.md`, `SECURITY.md`, and `docs/ROADMAP.md`.

## [0.6.3] - 2026-12-22

### Fixed
- **macOS CGO export signature**: Matched `goMacTrayOnSelectCard(char *, char *)` in `tray_darwin.h` to Go's generated `_cgo_export.h` signature so `macos-15-intel` Universal `.dmg` builds cleanly.

## [0.6.2] - 2026-12-22

### Added
- **Native macOS frosted-glass `NSPopover` card panel**: Replaced the plain `NSMenu` quota list on macOS with a native AppKit `NSPopover` (`NSVisualEffectView`) featuring progress bars, hover highlights, in-place item detail drill-down (24h sparkline + ETA + exact reset times + `← 返回`), `?` help & `!` diagnostic views, and a right-click / `⋯` native action menu.
- **macOS launch & relaunch feedback**: Automatically reveals the menu-bar popover shortly after launching `AgentQuota.app`, and re-opening an already running instance (`applicationShouldHandleReopen:` or `SIGUSR1`) wakes and expands the popover instead of exiting silently.
- **Antigravity desktop detection & missing `agy` guidance**: Enriched macOS `PATH` automatically in `provider` `init()` (before `BuildFromConfig`, including login-shell fallback probe for `agy`), and surfaced an actionable in-panel guidance banner whenever Antigravity Desktop is installed without the `agy` CLI instead of silently hiding it.

## [0.6.1] - 2026-12-22

### Fixed
- **macOS CI/Release runner availability**: Switched GitHub Actions macOS runner from `macos-latest` to `macos-15-intel` to bypass hosted Apple Silicon runner pool starvation while still producing Universal (`arm64` + `amd64`) macOS builds.
- **macOS deployment target consistency**: Explicitly exported `MACOSX_DEPLOYMENT_TARGET=12.0` in `scripts/package_macos_app.sh` to match `LSMinimumSystemVersion` (`12.0`) in `Info.plist`.

## [0.6.0] - 2026-12-22

### Added
- **Dynamic crystal water-tank tray icon**: Replaced the static status dot with a DPI-native 2×2 supersampled round glass water-tank icon featuring dual-layer sloshing sine waves, aqua/amber/red status liquid, and smooth level transitions (5 FPS via zero-PNG Win32 `CreateDIBSection` + `CreateIconIndirect`).
- **Active agent binding & smart cycling**: Added cross-platform `ActivityTracker` that binds the tray icon to the most recently active agent (via quota consumption deltas and `Codex`/`Claude Code` local event `LastActivityAt`), smoothly cycling across all valid agents when idle. Added `tray_icon_style` (`"liquid"` | `"static"` | `"dot"`) and `tray_icon_mode` (`"active"` | `"cycle"` | `"worst"`) in `config.json`.
- **Smooth GPU-composited popup animations (Windows)**: Added cross-platform `popupAnimator` state machine and Win32 `WS_EX_LAYERED` 60fps fade + lift animation (140ms show / 110ms hide) with seamless interruptible reversal, instant dismiss on right-click menu, and `SPI_GETCLIENTAREAANIMATION` respect.
- **Native macOS menu-bar `.app` & Universal `.dmg`/`.zip`**: Added pure AppKit/Cocoa macOS menu-bar app (`NSStatusBar` with Retina 2× dynamic water-tank icon, live `NSMenu`, Finder `PATH` enrichment for `agy`/scripts, clipboard copy, LaunchAgent autostart, and `LSUIElement=true`), packaged as a Universal (`arm64` + `amd64`) ad-hoc signed `AgentQuota.app` in `.dmg` and `.zip`. Linux release switched to `.tar.gz` to preserve `+x` permissions.

### Fixed
- **Popup shrink drop-out on `?` and `← 返回`**: Added per-open-session height high-water mark (`sessionMinHeight`) and click grace-period refresh in `DetailPopup` so switching from `viewDetail` to `viewInfo` (`?`) or `viewList` (`← 返回`) never shrinks the top bar out from under the cursor.
- **macOS LaunchAgent XML safety**: Escaped special XML characters when writing `com.agent-quota.plist`.

## [0.5.0] - 2026-12-21

### Added
- **Multi-account & multi-source disambiguation (`v0.3`)**: Added optional `balance_accounts` array in `config.json` (backward-compatible with single-field settings), instance-level provider IDs, automatic disambiguation labels/source badges (`订阅` / `CLI` / `API` / `中转`), and sanitized source hints.
- **In-place item detail drill-down (`v0.3`)**: Hover highlights cards with `›` affordance; clicking any card switches in-place to its detail view (`← 返回`, exact reset timestamps, model descriptions, sanitized source, status/errors) with unified mutually-exclusive view state and stable bottom-anchored height.
- **Native low-quota notifications (`v0.4`)**: Windows system tray notifications (`NIF_INFO`) when any quota drops below `crit_threshold_percent` or currency balance reaches `<= 0`, with per-reset-window cooldown, hysteresis, and `enable_notifications` toggle.
- **Windows High-DPI support (`v0.4`)**: Enabled Per-Monitor V2 DPI awareness and proportional GDI scaling for 125% / 150% / 200% displays.
- **Config hot-reload (`v0.4`)**: Added "重载配置" to the tray right-click menu to atomically reload `config.json`, rebuild providers/scheduler, and update thresholds without restarting.
- **Local history sampling & GDI sparkline + ETA (`v0.5`)**: Added bounded local-first `history.jsonl` ring store (7-day retention, `<100KB`), burn-rate & reset-jump-resistant ETA analytics, and pure Win32 GDI 24h sparkline rendering inside the item detail view.
- **Popup trigger mode & smart auto-hide (`v0.5`)**: Added `popup_trigger` (`"hover"` | `"click"`) with tray right-click menu toggle (`悬停弹出 (Hover)` / `点击弹出 (Click)`) and `popup_auto_hide_seconds` (pauses countdown while cursor is inside or viewing detail/`?`/`!`).
- **Detailed 24h GDI sparkline & `?`/`!` UX polish**: Upgraded sparkline with horizontal gridlines, Y-axis min/max bounds, X-axis start/end timestamps, and net delta; clicking outside `?`/`!` content box returns to list while clicking the active icon keeps it open.
- **Agent-native self-check (`--doctor`) & built-in one-click setup prompt**: Added `agent-quota --doctor` validator, built-in clipboard copy button inside `?` panel and tray right-click menu, and [docs/agent-setup-prompt.md](docs/agent-setup-prompt.md).
- **Cross-platform CLI & OS parity**: Added `--once` / `--json` (Waybar/SwiftBar/tmux friendly), macOS/Linux low-quota notifications (`osascript`/`notify-send`), `SIGHUP` config hot-reload, macOS LaunchAgent & Linux XDG autostart, `macos-latest` CI matrix, Scoop manifest template, and repository-level [AGENTS.md](AGENTS.md).
- **Multi-path & cross-OS resilience**: Single-instance lock now displays the running instance path instead of exiting silently and supports `--replace` takeover; autostart automatically syncs to the current binary path on startup; `config.Save()` preserves unknown/future JSON fields; default local scan paths are omitted from `config.json` for cross-OS portability; `?` panel and `--doctor` display current version and binary path.

### Fixed
- Fix repository and Releases links in `docs/index.html` and `README.md` to point to `haoyinag/AgentQuota`.
- Fix self-deadlock on clicking popup items/buttons (switched `dpi` to `atomic.Uint32`), add `recover()` guards in Win32 window procs, and eliminate hover flicker with offscreen GDI double-buffering + `WM_ERASEBKGND` suppression.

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
