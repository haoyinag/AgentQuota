# Agent Quota (`agent-quota`)

[![CI](https://github.com/haoyinag/agent-quota/actions/workflows/ci.yml/badge.svg)](https://github.com/haoyinag/agent-quota/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/haoyinag/agent-quota)](https://github.com/haoyinag/agent-quota/releases)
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
前往 [GitHub Releases](https://github.com/haoyinag/agent-quota/releases) 下载对应平台的可执行文件，双击运行即可（Windows 无需安装任何运行时）。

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
  "enable_antigravity": true,
  "enable_codex": true,
  "enable_claude_code": true,
  "enable_deepseek": true,
  "deepseek_api_key": "",
  "custom_providers": []
}
```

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
