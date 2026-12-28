package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestExecuteUninstall_KeepConfig(t *testing.T) {
	var quitCalled, autostartDisabled, shortcutRemoved, removedDir bool
	rep := executeUninstall(
		uninstallOptions{Purge: false},
		uninstallDeps{
			QuitRunning: func(time.Duration) (bool, bool) {
				quitCalled = true
				return true, true
			},
			DisableAutostart: func(appName string) error {
				autostartDisabled = true
				return nil
			},
			RemoveShortcut: func() (bool, error) {
				shortcutRemoved = true
				return true, nil
			},
			RemoveConfigDir: func(dir string) error {
				removedDir = true
				return nil
			},
			ConfigDir: "/tmp/test-config",
			ExePath:   "/usr/local/bin/agent-quota",
		},
	)

	if rep.HasError {
		t.Fatalf("expected no error, got report:\n%s", rep.Text())
	}
	if !quitCalled || !autostartDisabled || !shortcutRemoved {
		t.Fatalf("expected quitCalled=%v, autostartDisabled=%v, shortcutRemoved=%v to all be true", quitCalled, autostartDisabled, shortcutRemoved)
	}
	if removedDir {
		t.Fatalf("expected config dir to be preserved when Purge=false")
	}
	if !strings.Contains(rep.Text(), "快捷方式：已从开始菜单") {
		t.Fatalf("expected report to confirm shortcut removal, got:\n%s", rep.Text())
	}
	if !strings.Contains(rep.Text(), "已保留") || !strings.Contains(rep.Text(), "--purge") {
		t.Fatalf("expected report to mention preserved config dir, got:\n%s", rep.Text())
	}
}

func TestExecuteUninstall_Purge(t *testing.T) {
	var purgedPath string
	rep := executeUninstall(
		uninstallOptions{Purge: true},
		uninstallDeps{
			QuitRunning:      func(time.Duration) (bool, bool) { return false, false },
			DisableAutostart: func(string) error { return nil },
			RemoveConfigDir: func(dir string) error {
				purgedPath = dir
				return nil
			},
			ConfigDir: "/tmp/test-purge-dir",
			ExePath:   "/usr/local/bin/agent-quota",
		},
	)

	if rep.HasError {
		t.Fatalf("expected no error, got report:\n%s", rep.Text())
	}
	if purgedPath != "/tmp/test-purge-dir" {
		t.Fatalf("expected RemoveConfigDir to be called with /tmp/test-purge-dir, got %q", purgedPath)
	}
	if !strings.Contains(rep.Text(), "已彻底删除") {
		t.Fatalf("expected report to confirm purge, got:\n%s", rep.Text())
	}
}

func TestExecuteUninstall_PartialFailureContinuesCleanup(t *testing.T) {
	var autostartDisabled, removedDir bool
	rep := executeUninstall(
		uninstallOptions{Purge: true},
		uninstallDeps{
			QuitRunning: func(time.Duration) (bool, bool) { return false, true },
			DisableAutostart: func(string) error {
				autostartDisabled = true
				return errors.New("registry locked")
			},
			RemoveConfigDir: func(string) error {
				removedDir = true
				return nil
			},
			ConfigDir: "/tmp/test-config",
		},
	)

	if !rep.HasError {
		t.Fatalf("expected HasError=true when quit and autostart cleanup fail")
	}
	if !autostartDisabled || !removedDir {
		t.Fatalf("expected remaining cleanup steps to still run after earlier error")
	}
}
