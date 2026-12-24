# Agent Quota (`agent-quota`)

<p align="center">
  <strong>English</strong> | <a href="README_zh.md">简体中文</a>
</p>

<p align="center">
  <a href="https://github.com/haoyinag/AgentQuota/actions/workflows/ci.yml"><img src="https://github.com/haoyinag/AgentQuota/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/haoyinag/AgentQuota/releases"><img src="https://img.shields.io/github/v/release/haoyinag/AgentQuota" alt="Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-green.svg" alt="License: MIT"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.26+-00ADD8.svg" alt="Go 1.26+"></a>
</p>

A lightweight, native multi-AI Coding Agent quota and balance monitor written in pure Go — **single binary, zero external UI/runtime dependencies, zero telemetry, local-first**.  
Designed for **0.5-second glance decisions** when working across multiple AI coding agents, giving you instant visibility into remaining quotas, reset countdowns, burn-rate ETAs, and API balances.

<p align="center">
  <img src="docs/assets/demo.gif" alt="Agent Quota Demo — Dynamic Water-Tank Icon, Overview Cards, and 24h Sparkline Drill-Down" width="840">
</p>

---

## Key Features

- **Native & Distraction-Free**:
  - **Windows**: Native Win32 system tray app with no main window or taskbar footprint, Per-Monitor V2 High-DPI support, GPU-composited fade/lift animations, and silent subprocess execution (`CREATE_NO_WINDOW`).
  - **macOS**: Native AppKit/Cocoa menu-bar `.app` (`NSStatusBar` + frosted-glass `NSPopover` card panel, Universal binary for Apple Silicon M1–M4 & Intel).
  - **Linux**: Lightweight headless CLI mode with Waybar / SwiftBar / tmux-friendly `--once --json` output and `notify-send` alerts.
- **Dynamic Crystal Water-Tank Tray Icon**: DPI-native animated glass water-tank icon reflecting remaining quota levels (`>=50%` aqua/green, `20%–49%` amber, `<20%` or zero balance red, error gray). Automatically binds to your most recently active agent or cycles when idle (`liquid` / `static` / `dot` styles).
- **In-Place Detail Drill-Down & 24h Sparkline**: Click any quota card to inspect exact reset timestamps, included models, sanitized data source, a 24-hour local history sparkline (`history.jsonl`, 7-day ring buffer `<100KB`), and reset-aware burn-rate ETA.
- **Multi-Account & Source Disambiguation**: Monitor multiple accounts or relay gateways for the same provider side by side via `balance_accounts` with automatic labels and source badges (`Sub` / `CLI` / `API` / `Relay`).
- **Dual-Speed Async Refresh & Instant Startup**: Local sources refresh every 12s and remote APIs every 60s in the background; latest snapshots are cached to `cache.json` for instant display on launch.
- **Auto-Discovery & Hot-Reload**: Automatically skips uninstalled or unconfigured agents on startup. Reload `config.json` live from the tray menu (or via `SIGHUP` on macOS/Linux) without restarting.
- **Proactive Low-Quota Notifications**: Native OS notifications when quota drops below `crit_threshold_percent` or currency balance reaches `<= 0`, with per-reset-window cooldown and hysteresis.

---

## Supported Providers

| Agent / Platform | Collection Method | Display Format | Credentials Required |
| :--- | :--- | :--- | :--- |
| **Google Antigravity** | Silent `agy usage --json` | 5h / weekly remaining `%` + reset countdown | None (reuses local `agy` CLI session) |
| **VS Code Codex** | Live `codex app-server` quota query (cross-device real-time) + local `~/.codex/sessions/**/*.jsonl` fallback | 5h / weekly remaining `%` + reset countdown | None (reuses local Codex / VS Code session) |
| **Claude Code** | Read-only scan of `~/.claude/projects/**/*.jsonl` (auto-hidden if inactive for 7d) | 5h / 7d local token usage | Local read-only, zero auth |
| **DeepSeek API** | Official `GET /user/balance` | CNY / USD balance | Optional `deepseek_api_key` or `DEEPSEEK_API_KEY` |
| **OpenRouter** | Official `GET /api/v1/credits` | USD remaining credits | Optional `openrouter_api_key` or `OPENROUTER_API_KEY` |
| **Moonshot (Kimi)** | Official `GET /v1/users/me/balance` | CNY balance | Optional `moonshot_api_key` or `MOONSHOT_API_KEY` |
| **SiliconFlow** | Official `GET /v1/user/info` | CNY balance | Optional `siliconflow_api_key` or `SILICONFLOW_API_KEY` |
| **One-API / New-API** | Compatible gateway `/v1/dashboard/billing/*` | Custom currency balance | Optional `oneapi_base_url` + `oneapi_api_key` |
| **Custom Provider** | External command outputting `model.Snapshot` JSON | Percent / balance / tokens | Managed by your own script |

---

## Installation & Quick Start

### Option 1: Download Prebuilt Releases (Recommended)

Download the latest release for your platform from [GitHub Releases](https://github.com/haoyinag/AgentQuota/releases) (all releases include `SHA256SUMS.txt` for verification):

#### Windows
- Download `agent-quota-windows-amd64.exe` and double-click to run — no runtime or installer required.
- Or install/upgrade in place using the [Scoop manifest](packaging/scoop/agent-quota.json).

#### macOS (Universal: Apple Silicon M1–M4 & Intel)
- **Via Homebrew (Recommended)**:
  ```bash
  brew install --cask haoyinag/tap/agent-quota
  ```
- **Or Manual DMG Install**:
  1. Download **`AgentQuota-macos-universal.dmg`** (or `.zip`).
  2. Open the `.dmg` and drag **`AgentQuota.app`** into **`Applications`**.
  3. Launch **AgentQuota** from Applications — the dynamic water-tank icon will appear in your menu bar (click to open the frosted-glass quota panel).

> **First-launch Gatekeeper notice ("cannot be verified" / "damaged")**:  
> Because this is a free, open-source project without a paid Apple Developer notarization certificate, run this one-liner in Terminal to clear the quarantine attribute and launch:
> ```bash
> xattr -cr /Applications/AgentQuota.app && open /Applications/AgentQuota.app
> ```

#### Linux
- Download `agent-quota-linux-amd64.tar.gz`, extract, and run:
  ```bash
  tar -xzf agent-quota-linux-amd64.tar.gz && ./agent-quota --doctor
  ```

> **Upgrade & Multi-Path Tips**:
> - Keep the binary in a single fixed directory (e.g., `D:\Tools\agent-quota\agent-quota.exe`) to avoid stale-version conflicts.
> - If an older instance is already running, quit it from the tray menu or run `agent-quota --replace` to take over seamlessly.
> - When autostart is enabled, `agent-quota` automatically aligns the autostart entry to the current executable path on launch.

### Common CLI Commands

```powershell
agent-quota --doctor               # Validate config.json, list active providers, and test custom_providers
agent-quota --once                 # Fetch a one-shot quota summary and exit
agent-quota --once --json          # Output standard JSON for Waybar / SwiftBar / tmux
agent-quota --replace              # Gracefully stop an existing running instance and launch this binary instead
agent-quota --quit                 # Gracefully stop the background running instance (removes tray icon cleanly)
agent-quota --uninstall            # Stop background instance and remove OS autostart entry (keeps config)
agent-quota --uninstall --purge    # Stop instance, remove autostart entry, and delete config/cache directory
agent-quota --version              # Print current version
```

### Upgrading & Uninstalling

> **Manual Update Check (Zero Background Telemetry)**: Right-click the tray/menu-bar icon and choose **Check for Updates (检查更新)** to query GitHub Releases on demand and open the download page if a newer version is available.

#### Windows
- **Upgrade**: Double-click the new `agent-quota.exe` — if an older instance is running, click **Yes** on the prompt to gracefully close the old instance (no ghost tray icon) and launch the new version. If installed via Scoop, run `scoop update agent-quota`.
- **Clean Uninstall**:
  ```powershell
  # Keep config.json & history, remove autostart and stop background process:
  .\agent-quota.exe --uninstall

  # Full purge (also deletes %APPDATA%\agent-quota):
  .\agent-quota.exe --uninstall --purge
  ```
  Then delete `agent-quota.exe` (or run `scoop uninstall agent-quota`).

#### macOS
- **Upgrade**:
  - Homebrew: `brew update && brew upgrade --cask haoyinag/tap/agent-quota`
  - Manual DMG: Quit from the menu bar (or run `/Applications/AgentQuota.app/Contents/MacOS/agent-quota --quit`), then drag the new `AgentQuota.app` into `/Applications` to replace it.
- **Clean Uninstall**:
  - Homebrew: `brew uninstall --cask --zap haoyinag/tap/agent-quota`
  - Manual:
    ```bash
    /Applications/AgentQuota.app/Contents/MacOS/agent-quota --uninstall --purge
    rm -rf /Applications/AgentQuota.app
    ```

#### Linux
- **Upgrade**: Stop the running instance (`./agent-quota --quit`) or overwrite the binary and launch with `./agent-quota --replace`.
- **Clean Uninstall**:
  ```bash
  ./agent-quota --uninstall --purge
  rm -f /path/to/agent-quota
  ```

### Option 2: Build from Source

Requires **Go 1.26+**:

```powershell
# Windows (runs tests and builds dist/agent-quota.exe)
.\build.ps1
.\dist\agent-quota.exe
```

```bash
# macOS (native Cocoa menu-bar binary, requires Xcode Command Line Tools)
CGO_ENABLED=1 go build -ldflags "-s -w" -o dist/agent-quota ./cmd/agent-quota
./dist/agent-quota

# Linux
go build -ldflags "-s -w" -o dist/agent-quota ./cmd/agent-quota
./dist/agent-quota --once
```

---

## Configuration

A default `config.json` is automatically created on first launch (on Windows/macOS, open it quickly via the tray right-click menu → **Open Config Folder**):

- **Windows**: `%APPDATA%\agent-quota\config.json`
- **macOS**: `~/Library/Application Support/agent-quota/config.json`
- **Linux**: `~/.config/agent-quota/config.json`

```json
{
  "local_refresh_seconds": 12,
  "remote_refresh_seconds": 60,
  "warn_threshold_percent": 50,
  "crit_threshold_percent": 20,
  "enable_notifications": true,
  "popup_trigger": "hover",
  "popup_auto_hide_seconds": 0,
  "tray_icon_style": "liquid",
  "tray_icon_mode": "active",
  "enable_antigravity": true,
  "enable_codex": true,
  "enable_claude_code": true,
  "enable_deepseek": true,
  "deepseek_api_key": "",
  "balance_accounts": [],
  "custom_providers": []
}
```

### Key Options

- **`popup_trigger`**: `"hover"` (default, show on hover) or `"click"` (click tray icon to show, preventing accidental hover popups).
- **`popup_auto_hide_seconds`**: Set to a positive integer (e.g. `5`) in click mode to auto-hide after the cursor leaves the overview panel (countdown pauses while hovering inside or viewing detail/`?`/`!`). Default `0` means manual close (click outside or press `Esc`).
- **`tray_icon_style`**: `"liquid"` (default animated water-tank), `"static"` (static water-tank), or `"dot"` (classic status dot).
- **`tray_icon_mode`**: `"active"` (default, tracks most recently used agent), `"cycle"` (cycles through active agents), or `"worst"` (always shows lowest remaining quota).
- **Hot-Reload**: Edit `config.json` and click **Reload Config** in the tray menu (or send `SIGHUP` on macOS/Linux) — no restart required.

### Multi-Account Configuration (`balance_accounts`)

Monitor multiple accounts or One-API/New-API relays side by side:

```json
"balance_accounts": [
  {
    "provider": "deepseek",
    "label": "Work",
    "api_key": "sk-xxx"
  },
  {
    "provider": "oneapi",
    "label": "Team Relay",
    "endpoint": "https://relay.example.com",
    "api_key": "sk-yyy",
    "currency": "USD"
  }
]
```

### One-Liner AI Agent Integration

Don't want to write scripts or JSON by hand? Click the copy-prompt button inside the `?` help panel (or tray menu) — or see [docs/agent-setup-prompt.md](docs/agent-setup-prompt.md) — and paste the prompt into any AI Coding Agent. Combined with `agent-quota --doctor`, your agent can auto-detect, configure, and verify new platforms automatically.

### Custom Provider Example

Register any external command in `custom_providers` that writes a valid `model.Snapshot` JSON payload to `stdout`:

```json
{
  "id": "my-agent",
  "name": "My Internal Agent",
  "command": "python",
  "args": ["C:\\scripts\\fetch_quota.py"],
  "kind": "remote",
  "timeout_seconds": 15,
  "enabled": true
}
```

---

## Documentation & Resources

- [Changelog](CHANGELOG.md) — Full release history
- [Roadmap](docs/ROADMAP.md) — Version milestones and UX architecture notes
- [AI Agent Setup Prompt](docs/agent-setup-prompt.md) — One-liner prompt for integrating new platforms
- [Contributing Guide](CONTRIBUTING.md) — How to add providers and submit PRs
- [Code of Conduct](CODE_OF_CONDUCT.md) — Community standards
- [Security & Privacy Policy](SECURITY.md) — Local-first guarantees and vulnerability reporting

---

## Privacy, Disclaimer & License

- **Zero Telemetry & Local-First**: `agent-quota` never sends analytics, crash reports, or credentials to any third-party server. See [SECURITY.md](SECURITY.md).
- **Disclaimer**: `agent-quota` is an independent open-source project and is not affiliated with Google, OpenAI, Anthropic, DeepSeek, OpenRouter, Moonshot, or SiliconFlow.
- Released under the [MIT License](LICENSE).
