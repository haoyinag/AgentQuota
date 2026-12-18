package scheduler

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/haoyinag/agent-quota/internal/model"
)

func loadCache(path string) map[string]model.Snapshot {
	out := make(map[string]model.Snapshot)
	if path == "" {
		return out
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	var list []model.Snapshot
	if err := json.Unmarshal(data, &list); err != nil {
		return out
	}
	for _, s := range list {
		if s.ProviderID != "" && len(s.Groups) > 0 {
			s.Stale = true // Mark as cached until fresh fetch succeeds.
			s.Err = ""
			out[s.ProviderID] = s
		}
	}
	return out
}

func saveCache(path string, snapshots []model.Snapshot) {
	if path == "" {
		return
	}
	var valid []model.Snapshot
	for _, s := range snapshots {
		if len(s.Groups) > 0 {
			c := s
			c.Err = ""
			valid = append(valid, c)
		}
	}
	if len(valid) == 0 {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	data, err := json.Marshal(valid)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err == nil {
		_ = os.Rename(tmp, path)
	}
}
