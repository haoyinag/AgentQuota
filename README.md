# Agent Quota (`agent-quota`)

[![CI](https://github.com/haoyinag/AgentQuota/actions/workflows/ci.yml/badge.svg)](https://github.com/haoyinag/AgentQuota/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/haoyinag/AgentQuota)](https://github.com/haoyinag/AgentQuota/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

轻量级多 AI Coding Agent 配额与余额监控工具（单文件原生 Go，无主窗口、零外部依赖、零遥测）。  
帮助你在多 Agent 协同开发时，随时一眼掌握各平台剩余配额与重置倒计时，合理分配任务。

---

## 核心特性

- **无主界面、零打扰**：Windows 下仅常驻系统托盘，不占任务栏，子进程静默执行（`CREATE_NO_WINDOW` 无黑框）。
- **Hover 即看详情浮窗**：鼠标悬停托盘图标直接弹出暗色无边框置顶浮窗（展示进度条、剩余比例、重置倒计时与 API 余额），移开自动隐藏。
- **动态状态图标**：根据最低余量自动切换托盘图标颜色（`>=50%` 绿、`20%~49%` 黄、`<20%` 或余额耗尽 红、异常灰）。
- **双速异步刷新 + 本地缓存**：本地数据源默认 12 秒刷新，远端数据源默认 60 秒后台异步拉取；自动缓存最新快照至 `cache.json`，重启秒开即见。
- **Auto-Discovery 自动探测**：启动时自动跳过本机未安装或未配置的 Agent，开箱即用。
- **跨平台架构**：核心采集与调度 100% 跨平台（Windows 原生托盘浮窗，macOS / Linux 提供轻量 headless CLI 模式）。

---

## 支持的数据源

| Agent / 平台 | 采集方式 | 展示形态 | 凭证要求 |
| :--- | :--- | :--- | :--- |
| **Google Antigravity** | 静默调用 `agy usage --json` | 5h / 周剩余百分比 + 倒计时 | 无需配置（复用本机 `agy` 登录态） |
| **VS Code Codex** | 只读扫描 `~/.codex/sessions/**/*.jsonl`（按真实事件时间戳取最新） | 5h / 周剩余百分比 + 倒计时 | 纯本地只读，零鉴权 |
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
前往 [GitHub Releases](https://github.com/haoyinag/AgentQuota/releases) 下载对应平台安装包：

#### Windows
- 下载 `agent-quota-windows-amd64.exe`，双击直接运行即可（无需安装任何运行时）。

#### macOS（极简 3 步，兼容 M1~M4 与 Intel）
1. 下载 **`AgentQuota-macos-universal.dmg`**（通用包，无需区分芯片架构）。
2. 双击 `.dmg`，将 **`AgentQuota.app`** 拖入右侧 **`Applications`（应用程序）** 文件夹。
3. 在「应用程序」中双击打开 **AgentQuota**，右上角菜单栏即出现动态水缸图标（点击图标查看全部 Agent 配额与操作菜单）。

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
> - 推荐将程序固定存放在单一目录（如 `D:\Tools\agent-quota\agent-quota.exe`）或使用 [Scoop 清单](packaging/scoop/agent-quota.json) 原地覆盖升级；
> - 若启动新版时提示已有旧实例在运行，可先右键托盘退出旧进程，或直接执行 `agent-quota.exe --replace` 自动接管旧进程；
> - 若已开启开机自启，程序每次启动时会自动将自启路径对齐到当前可执行文件位置。

### 常用 CLI 命令
```powershell
agent-quota --doctor        # 校验 config.json、列出活跃数据源并试跑 custom_providers
agent-quota --once          # 拉取一次配额摘要并退出
agent-quota --once --json   # 输出兼容 Waybar / SwiftBar / tmux 的标准 JSON
agent-quota --replace       # 结束正在运行的旧实例并切换为当前路径的新版本
```

### 方式 2：从源码构建
需要 Go 1.24+：
```powershell
# Windows 一键测试并构建
.\build.ps1
.\dist\agent-quota.exe
```

```bash
# macOS / Linux
go build -ldflags "-s -w" -o dist/agent-quota ./cmd/agent-quota
./dist/agent-quota
```

---

## 配置文件

首次启动会自动生成配置文件（Windows 可通过托盘右键「打开配置目录」快速访问）：
- Windows: `%APPDATA%\agent-quota\config.json`
- macOS: `~/Library/Application Support/agent-quota/config.json`
- Linux: `~/.config/agent-quota/config.json`

```json
{
  "local_refresh_seconds": 12,
  "remote_refresh_seconds": 60,
  "warn_threshold_percent": 50,
  "crit_threshold_percent": 20,
  "enable_notifications": true,
  "popup_trigger": "hover",
  "popup_auto_hide_seconds": 0,
  "enable_antigravity": true,
  "enable_codex": true,
  "enable_claude_code": true,
  "enable_deepseek": true,
  "deepseek_api_key": "",
  "balance_accounts": [],
  "custom_providers": []
}
```

- **`popup_trigger`**：`"hover"`（默认，悬停即看）或 `"click"`（左键点击托盘图标展示，避免鼠标路过误触）。
- **`popup_auto_hide_seconds`**：设为正整数（如 `5`）时，在点击展示模式下光标移出弹窗且停留在总览页超过指定秒数自动隐藏（光标在窗内或查看详情/`?`/`!` 时自动暂停倒计时）；默认 `0` 表示手动点外部/按 `Esc` 关闭。
- **修改配置后热生效**：无需退出重启，右键托盘图标点击 **「重载配置」** 即可。

### 一句话让你的 AI Agent 自动接入新平台
不想手写脚本和 JSON？直接参考 [docs/agent-setup-prompt.md](docs/agent-setup-prompt.md) 复制一句话发给任意 Coding Agent，配合内置自检命令 `agent-quota --doctor` 即可自动探测、写入配置并校验通过。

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

## 隐私与开源协议

- 详见 [SECURITY.md](SECURITY.md)（零遥测、本地优先）与 [CONTRIBUTING.md](CONTRIBUTING.md)。
- 本项目基于 [MIT License](LICENSE) 开源。
