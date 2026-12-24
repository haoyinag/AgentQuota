# Agent Quota (`agent-quota`)

<p align="center">
  <a href="README.md">English</a> | <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://github.com/haoyinag/AgentQuota/actions/workflows/ci.yml"><img src="https://github.com/haoyinag/AgentQuota/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/haoyinag/AgentQuota/releases"><img src="https://img.shields.io/github/v/release/haoyinag/AgentQuota" alt="Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-green.svg" alt="License: MIT"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.26+-00ADD8.svg" alt="Go 1.26+"></a>
</p>

轻量级多 AI Coding Agent 配额与余额监控工具（单文件原生 Go，无主窗口、零外部运行时/UI 依赖、零遥测、本地优先）。  
专为多 Agent 协同开发时的 **0.5 秒扫一眼决策** 打造，随时掌握各平台剩余配额、重置倒计时、消耗速率 ETA 与 API 余额。

<p align="center">
  <img src="docs/assets/demo.gif" alt="Agent Quota 演示动图 — 动态水晶水缸图标、配额总览与 24h 走势图原地钻取" width="840">
</p>

---

## 核心特性

- **原生轻量、零打扰**：
  - **Windows**：纯 Win32 系统托盘常驻，不占任务栏，支持 Per-Monitor V2 高 DPI 缩放、60fps GPU 合成渐入渐出动效，子进程静默执行（`CREATE_NO_WINDOW` 无黑框）。
  - **macOS**：原生 AppKit/Cocoa 菜单栏 `.app`（`NSStatusBar` + 毛玻璃 `NSPopover` 卡片浮窗，Universal 通用包兼容 Apple Silicon M1–M4 与 Intel）。
  - **Linux**：轻量 headless CLI 模式，支持 Waybar / SwiftBar / tmux 兼容的 `--once --json` 输出及 `notify-send` 提醒。
- **动态水晶水缸托盘图标**：根据剩余配额比例动态波动并切换液面颜色（`>=50%` 绿/青、`20%~49%` 黄、`<20%` 或余额耗尽 红、异常灰）；自动绑定最近活跃的 Agent，空闲时平滑轮播（支持 `liquid` / `static` / `dot` 三种样式）。
- **原地详情钻取 + 24h 走势图与 ETA**：点击任意卡片在当前浮窗内直接展开详情（精确重置时间、包含模型、脱敏来源、本地环形 `history.jsonl` 24 小时走势折线图与抗重置跳跃 ETA）。
- **多账号与多来源消歧**：通过 `balance_accounts` 同时监控同一平台的多个账号或中转站，自动附加来源微标（`订阅` / `CLI` / `API` / `中转`）与别名区分。
- **双速异步刷新 + 本地缓存**：本地数据源默认 12 秒刷新，远端数据源默认 60 秒后台异步拉取；自动缓存最新快照至 `cache.json`，重启秒开即见。
- **Auto-Discovery 自动探测 + 配置热重载**：启动时自动跳过本机未安装或未配置的 Agent；修改 `config.json` 后可通过托盘菜单「重载配置」（或 macOS/Linux 发送 `SIGHUP`）秒级生效。
- **原生低余量主动提醒**：配额低于 `crit_threshold_percent` 或余额 `<= 0` 时推送系统原生通知，内置同周期冷却与滞回机制避免刷屏。

---

## 支持的数据源

| Agent / 平台 | 采集方式 | 展示形态 | 凭证要求 |
| :--- | :--- | :--- | :--- |
| **Google Antigravity** | 静默调用 `agy usage --json` | 5h / 周剩余百分比 + 倒计时 | 无需配置（复用本机 `agy` 登录态） |
| **VS Code Codex** | 优先静默调用本机 `codex app-server` 实时拉取云端额度（跨设备同步）+ 本地 `~/.codex/sessions/**/*.jsonl` 兜底 | 5h / 周剩余百分比 + 倒计时 | 无需配置（复用本机 Codex / VS Code 登录态） |
| **Claude Code** | 只读扫描 `~/.claude/projects/**/*.jsonl`（近 7 天无用量自动隐藏） | 近 5h / 7d 本地 Token 消耗 | 纯本地只读，零鉴权 |
| **DeepSeek API** | 官方余额接口 `GET /user/balance` | CNY / USD 余额 | 可选填 `deepseek_api_key` 或 `DEEPSEEK_API_KEY` |
| **OpenRouter** | 官方余额接口 `GET /api/v1/credits` | USD 剩余额度 | 可选填 `openrouter_api_key` 或 `OPENROUTER_API_KEY` |
| **Moonshot (Kimi)** | 官方余额接口 `GET /v1/users/me/balance` | CNY 余额 | 可选填 `moonshot_api_key` 或 `MOONSHOT_API_KEY` |
| **SiliconFlow** | 官方余额接口 `GET /v1/user/info` | CNY 余额 | 可选填 `siliconflow_api_key` 或 `SILICONFLOW_API_KEY` |
| **One-API / New-API** | 兼容网关 `/v1/dashboard/billing/*` | 自定义币种余额 | 可选填 `oneapi_base_url` + `oneapi_api_key` |
| **Custom Provider** | 执行用户配置的外部命令并解析 `model.Snapshot` JSON | 百分比 / 余额 / Token | 由用户脚本自行控制 |

---

## 下载与使用

### 方式 1：直接下载预编译包（推荐）

前往 [GitHub Releases](https://github.com/haoyinag/AgentQuota/releases) 下载对应平台安装包（每次发布均附带 `SHA256SUMS.txt` 校验文件）：

#### Windows
- 下载 `agent-quota-windows-amd64.exe`，双击直接运行即可（无需安装任何运行时）。
- 也可使用 [Scoop 清单](packaging/scoop/agent-quota.json) 进行原地安装与覆盖升级。

#### macOS（兼容 M1~M4 与 Intel）
- **通过 Homebrew 一键安装（推荐）**：
  ```bash
  brew install --cask haoyinag/tap/agent-quota
  ```
- **或手动 DMG 安装**：
  1. 下载 **`AgentQuota-macos-universal.dmg`**（通用包，无需区分芯片架构，亦提供 `.zip`）。
  2. 双击 `.dmg`，将 **`AgentQuota.app`** 拖入右侧 **`Applications`（应用程序）** 文件夹。
  3. 在「应用程序」中双击打开 **AgentQuota**，右上角菜单栏即出现动态水缸图标（点击图标展开毛玻璃配额浮窗与操作菜单）。

> **首次打开若提示“无法验证开发者 / 已损坏”**（因开源免费项目未购买 Apple 商业公证证书）：  
> 打开 macOS「终端」，复制运行这一行命令即可永久放行并自动启动：
> ```bash
> xattr -cr /Applications/AgentQuota.app && open /Applications/AgentQuota.app
> ```

#### Linux
- 下载 `agent-quota-linux-amd64.tar.gz`，解压后直接运行：
  ```bash
  tar -xzf agent-quota-linux-amd64.tar.gz && ./agent-quota --doctor
  ```

> **安装与升级建议（避免多路径旧版冲突）**：
> - 推荐将程序固定存放在单一目录（如 `D:\Tools\agent-quota\agent-quota.exe`）或使用 Scoop 原地覆盖升级；
> - 若启动新版时提示已有旧实例在运行，可先右键托盘退出旧进程，或直接执行 `agent-quota --replace` 自动接管旧进程；
> - 若已开启开机自启，程序每次启动时会自动将自启路径对齐到当前可执行文件位置。

### 常用 CLI 命令

```powershell
agent-quota --doctor               # 校验 config.json、列出活跃数据源并试跑 custom_providers
agent-quota --once                 # 拉取一次配额摘要并退出
agent-quota --once --json          # 输出兼容 Waybar / SwiftBar / tmux 的标准 JSON
agent-quota --replace              # 优雅结束正在运行的旧实例并切换为当前路径的新版本
agent-quota --quit                 # 向后台实例发送优雅退出信号（干净移除托盘图标）
agent-quota --uninstall            # 优雅退出后台进程并移除开机自启项（保留配置与历史）
agent-quota --uninstall --purge    # 彻底清理：退出进程 + 移除自启项 + 删除配置与缓存目录
agent-quota --version              # 查看当前版本号
```

### 升级与卸载

> **手动检查更新（零后台遥测）**：右键系统托盘 / 菜单栏图标点击 **「检查更新」**，仅在手动点击时查询 GitHub Releases 最新版本，若有新版支持一键打开下载页。

#### Windows
- **标准升级**：直接双击新版 `agent-quota.exe`，若检测到旧版正在后台运行，点击确认弹窗中的 **「是」** 即可自动优雅关闭旧版（不留幽灵托盘图标）并启动新版；若通过 Scoop 安装，直接执行 `scoop update agent-quota`。
- **彻底卸载**：
  ```powershell
  # 仅停止进程并清理开机自启（保留 config.json 与历史数据）：
  .\agent-quota.exe --uninstall

  # 彻底清理（连同 %APPDATA%\agent-quota 配置与缓存一并删除）：
  .\agent-quota.exe --uninstall --purge
  ```
  完成后直接删除 `agent-quota.exe` 即可（Scoop 用户直接执行 `scoop uninstall agent-quota`）。

#### macOS
- **标准升级**：
  - Homebrew：`brew update && brew upgrade --cask haoyinag/tap/agent-quota`
  - 手动 DMG：先从菜单栏退出（或执行 `/Applications/AgentQuota.app/Contents/MacOS/agent-quota --quit`），再将新版 `AgentQuota.app` 拖入「应用程序」覆盖即可。
- **彻底卸载**：
  - Homebrew：`brew uninstall --cask --zap haoyinag/tap/agent-quota`
  - 手动安装：
    ```bash
    /Applications/AgentQuota.app/Contents/MacOS/agent-quota --uninstall --purge
    rm -rf /Applications/AgentQuota.app
    ```

#### Linux
- **标准升级**：执行 `./agent-quota --quit` 停止旧进程后覆盖二进制，或直接 `./agent-quota --replace` 无缝接管。
- **彻底卸载**：
  ```bash
  ./agent-quota --uninstall --purge
  rm -f /path/to/agent-quota
  ```

### 方式 2：从源码构建

需要 **Go 1.26+**：

```powershell
# Windows 一键测试并构建
.\build.ps1
.\dist\agent-quota.exe
```

```bash
# macOS（原生 Cocoa 菜单栏应用，需安装 Xcode Command Line Tools）
CGO_ENABLED=1 go build -ldflags "-s -w" -o dist/agent-quota ./cmd/agent-quota
./dist/agent-quota

# Linux
go build -ldflags "-s -w" -o dist/agent-quota ./cmd/agent-quota
./dist/agent-quota --once
```

---

## 配置文件

首次启动会自动生成配置文件（Windows / macOS 可通过托盘右键「打开配置目录」快速访问）：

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

### 关键配置项

- **`popup_trigger`**：`"hover"`（默认，悬停即看）或 `"click"`（左键点击托盘图标展示，避免鼠标路过误触）。
- **`popup_auto_hide_seconds`**：设为正整数（如 `5`）时，在点击展示模式下光标移出弹窗且停留在总览页超过指定秒数自动隐藏（光标在窗内或查看详情/`?`/`!` 时自动暂停倒计时）；默认 `0` 表示手动点外部/按 `Esc` 关闭。
- **`tray_icon_style`**：`"liquid"`（默认动态水缸）、`"static"`（静态水缸）或 `"dot"`（经典状态圆点）。
- **`tray_icon_mode`**：`"active"`（默认绑定最近活跃 Agent）、`"cycle"`（依次轮播）或 `"worst"`（始终展示最低余量）。
- **修改配置后热生效**：无需退出重启，右键托盘图标点击 **「重载配置」**（或 macOS/Linux 发送 `SIGHUP`）即可。

### 多账号配置示例（`balance_accounts`）

同时监控同一平台的多个账号或 One-API / New-API 中转站：

```json
"balance_accounts": [
  {
    "provider": "deepseek",
    "label": "公司",
    "api_key": "sk-xxx"
  },
  {
    "provider": "oneapi",
    "label": "团队中转",
    "endpoint": "https://relay.example.com",
    "api_key": "sk-yyy",
    "currency": "USD"
  }
]
```

### 一句话让你的 AI Agent 自动接入新平台

不想手写脚本和 JSON？直接点击浮窗 `?` 面板底部按钮（或托盘右键菜单）一键复制提示词，也可参考 [docs/agent-setup-prompt.md](docs/agent-setup-prompt.md) 复制模板发给任意 Coding Agent，配合内置自检命令 `agent-quota --doctor` 即可自动探测、写入配置并校验通过。

### 自定义 Provider 示例

在 `custom_providers` 中配置任意外部命令，只要向 stdout 输出符合 `model.Snapshot` 结构的 JSON 即可接入：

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

## 文档与资源

- [更新日志（CHANGELOG）](CHANGELOG.md) — 完整版本发布记录
- [路线图（Roadmap）](docs/ROADMAP.md) — 版本规划与 UX 架构设计说明
- [AI Agent 一键接入提示词](docs/agent-setup-prompt.md) — 自动接入新平台的提示词与协议速查
- [贡献指南（CONTRIBUTING）](CONTRIBUTING.md) — 如何新增数据源与提交 PR
- [行为准则（Code of Conduct）](CODE_OF_CONDUCT.md) — 开源社区行为规范
- [安全与隐私策略（SECURITY）](SECURITY.md) — 零遥测、本地优先承诺与漏洞上报方式

---

## 隐私、免责声明与开源协议

- **零遥测、本地优先**：`agent-quota` 不收集任何统计、崩溃日志或用户凭证，详见 [SECURITY.md](SECURITY.md)。
- **免责声明**：本项目为独立开源工具，与 Google、OpenAI、Anthropic、DeepSeek、OpenRouter、Moonshot、SiliconFlow 等厂商无官方关联。
- 本项目基于 [MIT License](LICENSE) 开源。
