package tray

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/haoyinag/agent-quota/internal/config"
)

type runningInstanceInfo struct {
	PID     int    `json:"pid"`
	ExePath string `json:"exe_path"`
	Version string `json:"version"`
}

func instanceInfoPath() string {
	return filepath.Join(config.Dir(), "instance.json")
}

func writeRunningInstanceInfo() {
	exe, _ := os.Executable()
	info := runningInstanceInfo{
		PID:     os.Getpid(),
		ExePath: exe,
		Version: config.Version,
	}
	_ = os.MkdirAll(config.Dir(), 0o755)
	if data, err := json.Marshal(info); err == nil {
		_ = os.WriteFile(instanceInfoPath(), data, 0o600)
	}
}

func readRunningInstanceInfo() (runningInstanceInfo, bool) {
	var info runningInstanceInfo
	data, err := os.ReadFile(instanceInfoPath())
	if err != nil {
		return info, false
	}
	if err := json.Unmarshal(data, &info); err != nil || info.PID <= 0 {
		return info, false
	}
	return info, true
}

func clearRunningInstanceInfoIfOwned(pid int) {
	info, ok := readRunningInstanceInfo()
	if !ok {
		return
	}
	if pid <= 0 || info.PID == pid {
		_ = os.Remove(instanceInfoPath())
	}
}
