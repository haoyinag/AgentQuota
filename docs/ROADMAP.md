# Agent Quota Roadmap (`v0.3` – `v1.0`)

本文档记录 `agent-quota` 的版本演进与 UX 设计约束，坚持 **Local-first、零遥测、原生轻量单文件、0.5 秒扫一眼决策** 的核心原则。

---

## v0.3 – v0.6（已实现）

- [x] **v0.3 多账号/多方式消歧**：支持 `balance_accounts` 多实例配置、同类型自动消歧别名与来源微标（`订阅`/`CLI`/`API`/`中转`）。
- [x] **v0.3 点击单窗口原地详情页**：Hover 高亮 + Click 原地钻取（`← 返回`、精确重置时间、包含模型、脱敏来源、独立错误），单一互斥视图状态机与底部锚定防收缩。
- [x] **v0.4 主动感知 & 高 DPI & 热重载**：低余量 Windows 原生通知（带同周期冷却与滞回防打扰）、PerMonitorV2 高 DPI 缩放适配、托盘右键「重载配置」热切换调度器。
- [x] **v0.5 轻量本地采样 & GDI 走势图/ETA & 跨端 CLI 闭环**：本地环形 `history.jsonl`（7 天保留、`<100KB`）、抗重置跳跃 ETA、详细 24h GDI 折线图（网格/刻度/时间轴/净变化）、右键 `Hover/Click` 切换、`?`/`!` 点击空白返回、双入口一键复制接入提示词、`--doctor` / `--once` / `--json`（Waybar/SwiftBar/tmux 兼容）、macOS/Linux 原生通知 + `SIGHUP` 热重载 + LaunchAgent/XDG 自启、仓库级 `AGENTS.md` 契约与多端 CI。
- [x] **v0.6 动态水晶水缸图标 & 原生 macOS 菜单栏 `.app`**：DPI 原生动态水晶水缸托盘图标 + 活跃 Agent 自动绑定/空闲轮播（`tray_icon_style` / `tray_icon_mode`）、Windows 60fps `WS_EX_LAYERED` 渐入渐出动效、纯 AppKit/Cocoa 原生 macOS 菜单栏应用（`NSStatusBar` + 毛玻璃 `NSPopover` 卡片浮窗 + Universal `.dmg`/`.zip`）、Antigravity Desktop 检测与缺失 `agy` 引导。

---

## v1.0（后续可选收官项）

- [x] Windows Scoop 清单模板（`packaging/scoop/agent-quota.json`），后续可同步提报 Winget / Homebrew Tap Cask。
- [x] README 视觉演示素材（动态演示 GIF `docs/assets/demo.gif` 与 `1280×640` GitHub 社交封面 `docs/assets/social-preview.png`）。
- [ ] 按社区实际反馈增量扩展新 Coding Agent 数据源，之后进入长期低频维护态。

---

## 历史设计归档（v0.3 / v0.4 决策依据）

### 1. 同厂商 / 多方式 / 多账号区分展示
- **设计原则**：
  - 以**独立配额池 / 账号**为卡片行单位，不跨计费形态（如订阅 5h 百分比 vs 按量余额）强行合并，避免掩盖单个账号耗尽告警。
  - 保持扁平列表，不做 `350px` 浮窗内的多级树形折叠；同厂商多条在顺序上相邻呈现。
- **标题消歧规范（默认零噪音，冲突自动消歧）**：
  - 唯一实例时保持极简标题（如 `DeepSeek`、`Codex`）。
  - 同厂商/同类型存在 ≥ 2 个实例时，主标题后追加低对比度微标（超长 `DT_END_ELLIPSIS`，不挤压右侧主数值）：
    - **来源/方式微标（Source Badge）**：极简 1 词区分计费形态（如 `CLI` / `订阅` / `API` / `中转`）。
    - **账号别名（Label）**：优先显示用户配置的 `label`（如 `公司` / `个人`）；未填写时自动兜底为 Key 尾 4 位或 Endpoint 域名。
- **配置演进（向后兼容）**：
  - 保留现有单字段配置（如 `deepseek_api_key`），新增可选多实例列表（`balance_accounts`），每项含 `provider`、`label`、`api_key`、`endpoint`、`currency`、`enabled`。
  - `Scheduler` 去重键升级为实例级唯一 ID（如 `deepseek:work`），支持同类型多账号并行调度与独立缓存。

### 2. Hover 高亮 + 点击单窗口原地详情页（In-place Drill-down）
- **明确不做的方案**：不采用 Hover 弹出独立二级子窗口（Flyout），避免 Win32 托盘场景下的 Safe Triangle 误隐、多屏/溢出区越界、双 HWND 焦点冲突及鼠标路过闪烁干扰。
- **交互设计**：
  - **Hover item**：仅轻量高亮行背景 + 光标切换为手型（`IDC_HAND`）+ 右侧微弱 `›` 提示，不自动弹窗。
  - **Click item**：在**同一个弹窗 HWND 内**原地切换为该 item 详情视图，顶栏提供 `← 返回` + 条目标题 + 来源微标。
- **防互斥与防遗漏状态机**：
  - 统一 `activeView` 单一枚举（`viewList` / `viewInfo` / `viewError` / `viewDetail`），与 `?` / `!` 互斥切换，任意时刻仅渲染一个视图。
  - 保持 `height = max(listH, viewH)` 底部锚定防收缩，防止点击切换后窗口下跳导致鼠标落空误隐。
  - Hover 呼出进入详情后仍保持移出自动隐藏；左键固定（`pinned`）呼出进入详情后保持固定（`Esc` 或点击外部关闭）；隐藏窗口时统一重置回 `viewList`。
  - 后台 `wmUserRefresh` 到达时，若当前停留在 `viewDetail` 且目标仍存在则原地热更新；若目标已被移除则自动回退到 `viewList`。
- **详情页展示内容**：
  - 完整配额/余额拆解（剩余、充值、赠金、已用、各币种）与**精确重置时间点**（如 `今天 22:30`）。
  - 该分组包含的模型/订阅说明（从全局 `?` 面板下放至具体 item）。
  - 数据来源、最近刷新时间及该项独立报错详情（如有）。

---

## v0.4：轻量本地历史采样 & 极简趋势图（Sparkline + ETA）

- **前置前提**：主流余额 API（DeepSeek / OpenRouter / Moonshot / SiliconFlow / One-API）仅返回瞬时余额快照，无历史趋势接口，不画空壳假图。
- **本地环形采样存储**：
  - 在配置目录下新增轻量 `history.jsonl`（仅在数值变化或每隔 15 分钟追加采样点，自动滚动保留 7 天，体积 `< 100KB`）。
  - Codex / Claude Code 可直接按小时聚合本地 `.jsonl` 会话日志。
- **纯 GDI 极简趋势渲染**：
  - 在 `viewDetail` 下半区使用原生 Win32 GDI（`Polyline` / 细矩形柱）绘制 24h 剩余走势迷你图，并附带 `近 1h 消耗 / 预计剩余可用时长（ETA）`。
  - 采样点 `< 2` 时隐藏空坐标系，显示轻量提示 `历史趋势采集中...`。
