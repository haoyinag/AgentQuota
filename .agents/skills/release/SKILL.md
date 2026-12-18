---
name: release
description: |
  agent-quota 仓库专用一键发版技能。当用户输入“发布”、“发版”、“release”、“打 tag”或“发新版”时激活。
  自动检查重复版本/空改动防线、同步 CHANGELOG.md、向用户确认版本号后调用 release.ps1 完成测试门禁、提交、打 Tag 与推送触发 GitHub Release。
---

# `agent-quota` 一键发版流程

## 执行步骤

1. **检查版本与改动状态（防重复发版）**：
   - 运行只读命令查看最新本地/远端 tag、未提交改动及自上次 tag 以来的 commit：
     ```powershell
     git status -s; git describe --tags --abbrev=0 2>$null; git log --oneline -n 10
     ```
   - **拦截条件**：若工作区干净且 `HEAD` 已存在版本 tag，直接告知用户“当前无新改动，无需重复发版”并停止。
2. **推算版本号与更新 `CHANGELOG.md`**：
   - 基于上一个 tag（如 `v0.1.0`）与本次改动性质（仅修复 → patch `v0.1.1`；新增功能/Provider → minor `v0.2.0`）推算目标版本号。
   - 若 `CHANGELOG.md` 尚未包含该版本条目，先补充简洁准确的变更说明。
3. **发版前确认（防误操作）**：
   - 简要向用户展示：**拟发布版本号**、**本次核心变更（2–4 条）**，确认后再执行推送（若用户本轮已明确指定版本号并要求直接发布，可直接执行）。
4. **执行确定性发版脚本**：
   - 调用仓库根目录脚本：
     ```powershell
     .\release.ps1 <Version> "<commit-message>"
     ```
   - `release.ps1` 会自动校验本地/远端无同名 tag、执行 `go vet` + `go test -count=1` 门禁、提交改动、打 tag 并推送触发 `.github/workflows/release.yml`。
5. **收尾反馈**：
   - 汇报已推送的分支与 tag，并附上 GitHub Actions / Releases 链接供用户验收下载包。
