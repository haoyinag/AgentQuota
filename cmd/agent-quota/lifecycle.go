package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/haoyinag/agent-quota/internal/autostart"
	"github.com/haoyinag/agent-quota/internal/config"
	"github.com/haoyinag/agent-quota/internal/shortcut"
	"github.com/haoyinag/agent-quota/internal/tray"
)

type uninstallOptions struct {
	Purge  bool
	Silent bool
}

type uninstallDeps struct {
	QuitRunning      func(timeout time.Duration) (stopped bool, found bool)
	DisableAutostart func(appName string) error
	RemoveShortcut   func() (bool, error)
	RemoveConfigDir  func(dir string) error
	ConfigDir        string
	ExePath          string
}

type uninstallReport struct {
	Lines    []string
	HasError bool
}

func (r uninstallReport) Text() string {
	return strings.Join(r.Lines, "\n")
}

func runQuit(silent bool) int {
	con := attachParentConsole()
	defer con.Close()

	stopped, found := tray.RequestQuitRunningInstance(2 * time.Second)
	var msg string
	code := 0
	switch {
	case !found:
		msg = "[agent-quota] 未检测到正在运行的后台实例。"
	case stopped:
		msg = "[agent-quota] 已优雅退出正在运行的后台实例。"
	default:
		msg = "[agent-quota] 未能停止正在运行的后台实例，请尝试手动退出托盘图标。"
		code = 1
	}
	if !silent {
		con.Print(msg, true)
		if !con.hasConsole && code != 0 {
			notifyLifecycleSummary("Agent Quota", msg, con.hasConsole, silent)
		}
	}
	return code
}

func runUninstall(purge bool, silent bool) int {
	con := attachParentConsole()
	defer con.Close()

	exePath, _ := os.Executable()
	report := executeUninstall(
		uninstallOptions{Purge: purge, Silent: silent},
		uninstallDeps{
			QuitRunning: tray.RequestQuitRunningInstance,
			DisableAutostart: func(appName string) error {
				return autostart.SetEnabled(appName, false)
			},
			RemoveShortcut:  shortcut.Remove,
			RemoveConfigDir: os.RemoveAll,
			ConfigDir:       config.Dir(),
			ExePath:         exePath,
		},
	)

	text := report.Text()
	if !silent {
		con.Print(text, true)
		notifyLifecycleSummary("Agent Quota 卸载清理", text, con.hasConsole, silent)
	}
	if report.HasError {
		return 1
	}
	return 0
}

func executeUninstall(opts uninstallOptions, deps uninstallDeps) uninstallReport {
	var rep uninstallReport
	rep.Lines = append(rep.Lines, fmt.Sprintf("Agent Quota (%s) 卸载清理结果：", config.Version))

	// 1. Gracefully stop any running background instance.
	stopped, found := deps.QuitRunning(2 * time.Second)
	switch {
	case !found:
		rep.Lines = append(rep.Lines, "- 后台进程：未运行")
	case stopped:
		rep.Lines = append(rep.Lines, "- 后台进程：已优雅退出")
	default:
		rep.Lines = append(rep.Lines, "- 后台进程：停止失败（请先手动退出托盘图标）")
		rep.HasError = true
	}

	// 2. Remove OS autostart registration.
	if err := deps.DisableAutostart(config.AppName); err != nil {
		rep.Lines = append(rep.Lines, fmt.Sprintf("- 开机自启：清理失败 (%v)", err))
		rep.HasError = true
	} else {
		rep.Lines = append(rep.Lines, "- 开机自启：已移除")
	}

	// 2.5 Remove Start Menu / desktop launcher shortcut if managed by agent-quota.
	if deps.RemoveShortcut != nil {
		if removed, err := deps.RemoveShortcut(); err != nil {
			rep.Lines = append(rep.Lines, fmt.Sprintf("- 快捷方式：清理失败 (%v)", err))
			rep.HasError = true
		} else if removed {
			rep.Lines = append(rep.Lines, "- 快捷方式：已从开始菜单/应用列表移除")
		}
	}

	// 3. Optionally purge config, cache, and history directory.
	if opts.Purge {
		if deps.ConfigDir == "" {
			rep.Lines = append(rep.Lines, "- 配置与缓存：未定位到配置目录，已跳过")
		} else if err := deps.RemoveConfigDir(deps.ConfigDir); err != nil {
			rep.Lines = append(rep.Lines, fmt.Sprintf("- 配置与缓存：清理失败 (%v)", err))
			rep.HasError = true
		} else {
			rep.Lines = append(rep.Lines, fmt.Sprintf("- 配置与缓存：已彻底删除 (%s)", deps.ConfigDir))
		}
	} else {
		rep.Lines = append(rep.Lines, fmt.Sprintf("- 配置与缓存：已保留 (%s)，如需一并删除请追加 --purge", deps.ConfigDir))
	}

	// 4. Remind user to delete the binary itself.
	if deps.ExePath != "" {
		rep.Lines = append(rep.Lines, fmt.Sprintf("\n清理完成，现在可直接删除程序文件：\n%s", deps.ExePath))
	} else {
		rep.Lines = append(rep.Lines, "\n清理完成，现在可直接删除程序文件。")
	}

	return rep
}
