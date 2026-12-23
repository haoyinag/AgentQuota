# One-Liner AI Coding Agent Integration Guide

<p align="center">
  <a href="#english">English</a> | <a href="#简体中文">简体中文</a>
</p>

---

## English

You don't need to write scripts or edit JSON by hand. Click the copy-prompt button inside the `?` help panel (or tray right-click menu → **Copy Setup Prompt** — which automatically fills in your local config directory, `scripts/` path, and binary path), or copy the universal prompt below and send it to any AI Coding Agent (Cursor, Claude Code, Codex, Gemini CLI, Windsurf, etc.):

### One-Click Prompt

```text
Please help me integrate this AI tool/platform's quota or balance monitoring into my local agent-quota:
1. First detect whether this tool exposes local read-only logs, an official CLI quota command, or an official balance API (prefer local read-only/CLI; never hardcode any API key into a script).
2. Read the agent-quota config file (Windows: %APPDATA%\agent-quota\config.json; macOS: ~/Library/Application Support/agent-quota/config.json; Linux: ~/.config/agent-quota/config.json).
3. If it is a built-in balance platform (deepseek/openrouter/moonshot/siliconflow/oneapi), append an entry to balance_accounts; otherwise create a lightweight read-only script inside the config scripts directory and register it under custom_providers in config.json (preserving all existing fields, saved as UTF-8 without BOM).
4. The script must write valid model.Snapshot JSON to stdout:
   {"provider_id":"<id>","provider_name":"<Name>","source_tag":"CLI|Sub|API|Relay","groups":[{"id":"<gid>","name":"<Group>","short_name":"<Short>","buckets":[{"window":"5h|weekly|balance|used|tokens","kind":"percent|currency|tokens","label":"<Label>","remaining_percent":85,"balance":12.5,"currency":"USD"}]}]}
5. Run `agent-quota --doctor` to verify it returns [OK], then remind me to click "Reload Config" from the tray menu.
```

### Protocol Quick Reference

1. **Config Paths** (save as **UTF-8 without BOM**):
   - **Windows**: `%APPDATA%\agent-quota\config.json`
   - **macOS**: `~/Library/Application Support/agent-quota/config.json`
   - **Linux**: `~/.config/agent-quota/config.json`
2. **Security & Verification**:
   - Store API keys only in `config.json` or environment variables — never hardcode secrets in scripts.
   - Verify with `agent-quota --doctor` and hot-reload via the tray menu (or `SIGHUP` on macOS/Linux).

---

## 简体中文

无需手写脚本或研究配置文件格式。你可以直接在程序内一键复制接入提示词（点击浮窗 `?` 面板底部按钮，或右键托盘「复制接入新 Agent 提示词」，会自动填入你本机的配置目录、`scripts/` 子目录与程序路径），也可以直接复制下面通用模板发给目标 AI Coding Agent（Cursor / Claude Code / Codex / Gemini CLI / Windsurf / 其他）：

### 一键复制提示词

```text
请帮我把当前这个 AI 工具/平台的配额或余额监控接入本地的 agent-quota：
1. 先探测本机该工具是否有只读本地日志、官方 CLI 配额命令或官方余额 API（优先本地只读/CLI，不要硬编码任何 API Key 到脚本里）。
2. 读取 agent-quota 配置文件（Windows: %APPDATA%\agent-quota\config.json；macOS: ~/Library/Application Support/agent-quota/config.json；Linux: ~/.config/agent-quota/config.json）。
3. 如果属于内置余额平台（deepseek/openrouter/moonshot/siliconflow/oneapi），优先追加到 balance_accounts 数组；否则在配置目录下创建一个轻量只读脚本并在 config.json 的 custom_providers 中注册（保留原有全部配置字段，以无 BOM UTF-8 写回）。
4. 脚本 stdout 必须输出合法的 model.Snapshot JSON，格式：
   {"provider_id":"<id>","provider_name":"<名称>","source_tag":"CLI|订阅|API|中转","groups":[{"id":"<gid>","name":"<分组名>","short_name":"<短名>","buckets":[{"window":"5h|weekly|balance|used|tokens","kind":"percent|currency|tokens","label":"<标签>","remaining_percent":85,"balance":12.5,"currency":"CNY"}]}]}
5. 完成后运行 `agent-quota --doctor` 自检确认返回 [OK]，最后提醒我右键托盘图标点击「重载配置」。
```

### 协议规范速查

#### 1. 配置文件路径
- **Windows**：`%APPDATA%\agent-quota\config.json`（务必使用**无 BOM UTF-8**）
- **macOS**：`~/Library/Application Support/agent-quota/config.json`
- **Linux**：`~/.config/agent-quota/config.json`

#### 2. 多账号余额配置示例（`balance_accounts`）
```json
"balance_accounts": [
  {
    "provider": "deepseek",
    "label": "公司",
    "api_key": "sk-xxx"
  },
  {
    "provider": "oneapi",
    "label": "公益站",
    "endpoint": "https://relay.example.com",
    "api_key": "sk-yyy",
    "currency": "USD"
  }
]
```

#### 3. 自定义外部命令示例（`custom_providers`）
```json
"custom_providers": [
  {
    "id": "my-agent",
    "name": "My Agent",
    "command": "powershell",
    "args": ["-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "C:\\Users\\you\\AppData\\Roaming\\agent-quota\\my-agent.ps1"],
    "kind": "local",
    "timeout_seconds": 10,
    "enabled": true
  }
]
```

#### 4. 安全与验收闭环
- **零密钥泄漏**：API Key 仅可存放在 `config.json` 或系统环境变量，严禁硬编码到脚本源码中。
- **自检命令**：
  ```powershell
  .\agent-quota.exe --doctor
  ```
- **热生效**：确认 `--doctor` 输出 `[OK]` 后，右键托盘图标点击 **「重载配置」** 即可秒生效，无需重启程序。
