package tray

import (
	"fmt"
	"os"

	"github.com/haoyinag/agent-quota/internal/config"
)

// BuildAgentSetupPrompt generates a self-contained prompt that users can paste directly
// into any AI Coding Agent to automatically detect and register its quota/balance into agent-quota.
func BuildAgentSetupPrompt() string {
	cfgPath := config.Path()
	scriptsDir := config.ScriptsDir()
	exePath := "agent-quota"
	if p, err := os.Executable(); err == nil && p != "" {
		exePath = p
	}
	return fmt.Sprintf(`请帮我把当前这个 AI 工具/平台的配额或余额监控接入本机的 agent-quota：
1. 先探测本机该工具是否有只读本地日志、官方 CLI 配额命令或官方余额 API（优先本地只读/CLI，严禁把任何 API Key 硬编码进脚本源码）。
2. 读取 agent-quota 配置文件：当前系统为 %s（若你在其他系统或 WSL 中，标准路径为 Windows: %%APPDATA%%\agent-quota\config.json | macOS: ~/Library/Application Support/agent-quota/config.json | Linux: ~/.config/agent-quota/config.json）。
3. 若属于内置余额平台（deepseek/openrouter/moonshot/siliconflow/oneapi），直接追加到 balance_accounts 数组；否则在配置目录的 scripts 子目录（%s）下创建一个轻量只读脚本（与程序安装目录解耦），并在 config.json 的 custom_providers 中注册（务必保留原有全部配置字段，以无 BOM UTF-8 写回）。
4. 自定义脚本 stdout 必须输出合法的 model.Snapshot JSON：
   {"provider_id":"<id>","provider_name":"<名称>","source_tag":"CLI|订阅|API|中转","groups":[{"id":"<gid>","name":"<分组名>","short_name":"<短名>","buckets":[{"window":"5h|weekly|balance|used|tokens","kind":"percent|currency|tokens","label":"<标签>","remaining_percent":85,"balance":12.5,"currency":"CNY"}]}]}
5. 完成后运行 "%s" --doctor 自检确认输出 [OK]，最后提醒我右键托盘图标点击「重载配置」（macOS/Linux 发送 SIGHUP）。`, cfgPath, scriptsDir, exePath)
}
