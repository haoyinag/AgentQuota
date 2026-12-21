package history

import (
	"bufio"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
)

const (
	maxRetention   = 7 * 24 * time.Hour
	maxSamples     = 2000
	minSampleGap   = 15 * time.Minute
	minValueDelta  = 0.1
	compactEvery   = 200
)

// Sample represents a single lightweight metric data point stored in history.jsonl.
type Sample struct {
	TS         int64            `json:"ts"`
	ProviderID string           `json:"p"`
	GroupID    string           `json:"g"`
	Window     model.WindowType `json:"w"`
	Kind       model.MetricKind `json:"k"`
	Currency   string           `json:"c,omitempty"`
	Value      float64          `json:"v"`
}

// Store maintains a bounded, local-first rolling ring of metric samples.
type Store struct {
	mu           sync.RWMutex
	path         string
	samples      []Sample
	lastBySeries map[string]Sample
	appendsSince int
}

// Open loads existing samples from path (ignoring missing or malformed lines) and prunes old entries.
func Open(path string) *Store {
	s := &Store{
		path:         path,
		lastBySeries: make(map[string]Sample),
	}
	if path == "" {
		return s
	}
	f, err := os.Open(path)
	if err != nil {
		return s
	}
	defer f.Close()

	cutoff := time.Now().Add(-maxRetention).Unix()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var item Sample
		if err := json.Unmarshal(sc.Bytes(), &item); err != nil {
			continue
		}
		if item.TS < cutoff || item.ProviderID == "" || item.GroupID == "" {
			continue
		}
		s.samples = append(s.samples, item)
	}
	s.trimLocked(time.Now())
	return s
}

func seriesKey(providerID, groupID string, win model.WindowType) string {
	return providerID + "\x00" + groupID + "\x00" + string(win)
}

// SelectPrimaryBucket picks the most actionable bucket for trend tracking (5h % > balance > weekly %).
func SelectPrimaryBucket(buckets []model.Bucket) (model.Bucket, bool) {
	for _, b := range buckets {
		if b.EffectiveKind() == model.MetricPercent && b.Window == model.Window5H {
			return b, true
		}
	}
	for _, b := range buckets {
		if b.EffectiveKind() == model.MetricCurrency && b.Window == model.WindowBalance {
			return b, true
		}
	}
	for _, b := range buckets {
		if b.EffectiveKind() == model.MetricPercent && b.Window == model.WindowWeekly {
			return b, true
		}
	}
	return model.Bucket{}, false
}

// Record appends new samples for snapshots whose primary metric changed or passed the heartbeat interval.
func (s *Store) Record(snaps []model.Snapshot, now time.Time) {
	if s == nil {
		return
	}
	nowUnix := now.Unix()
	var added []Sample

	s.mu.Lock()
	for _, snap := range snaps {
		if snap.Stale || snap.FetchedAt.IsZero() {
			continue
		}
		for _, g := range snap.Groups {
			b, ok := SelectPrimaryBucket(g.Buckets)
			if !ok {
				continue
			}
			val := b.RemainingPercent
			if b.EffectiveKind() == model.MetricCurrency {
				val = b.Balance
			}
			key := seriesKey(snap.ProviderID, g.ID, b.Window)
			if prev, exists := s.lastBySeries[key]; exists {
				dt := time.Duration(nowUnix-prev.TS) * time.Second
				if math.Abs(val-prev.Value) < minValueDelta && dt < minSampleGap {
					continue
				}
			}
			item := Sample{
				TS:         nowUnix,
				ProviderID: snap.ProviderID,
				GroupID:    g.ID,
				Window:     b.Window,
				Kind:       b.EffectiveKind(),
				Currency:   b.Currency,
				Value:      val,
			}
			s.samples = append(s.samples, item)
			s.lastBySeries[key] = item
			added = append(added, item)
		}
	}

	if len(added) == 0 {
		s.mu.Unlock()
		return
	}

	s.appendsSince += len(added)
	needCompact := len(s.samples) > maxSamples || s.appendsSince >= compactEvery
	if needCompact {
		s.trimLocked(now)
		s.appendsSince = 0
		snapshotCopy := append([]Sample(nil), s.samples...)
		path := s.path
		s.mu.Unlock()
		writeAllSamples(path, snapshotCopy)
		return
	}

	path := s.path
	s.mu.Unlock()
	appendSamples(path, added)
}

// Query returns chronological samples for a specific provider/group within the trailing window.
func (s *Store) Query(providerID, groupID string, window time.Duration, now time.Time) []Sample {
	if s == nil {
		return nil
	}
	cutoff := now.Add(-window).Unix()
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []Sample
	for _, item := range s.samples {
		if item.TS < cutoff {
			continue
		}
		if item.ProviderID == providerID && item.GroupID == groupID {
			out = append(out, item)
		}
	}
	return out
}

func (s *Store) trimLocked(now time.Time) {
	cutoff := now.Add(-maxRetention).Unix()
	kept := s.samples[:0]
	for _, item := range s.samples {
		if item.TS >= cutoff {
			kept = append(kept, item)
		}
	}
	if len(kept) > maxSamples {
		kept = kept[len(kept)-maxSamples:]
	}
	s.samples = append([]Sample(nil), kept...)
	s.lastBySeries = make(map[string]Sample, len(s.lastBySeries))
	for _, item := range s.samples {
		s.lastBySeries[seriesKey(item.ProviderID, item.GroupID, item.Window)] = item
	}
}

func appendSamples(path string, items []Sample) {
	if path == "" || len(items) == 0 {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	for _, item := range items {
		if b, err := json.Marshal(item); err == nil {
			_, _ = f.Write(append(b, '\n'))
		}
	}
}

func writeAllSamples(path string, items []Sample) {
	if path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return
	}
	w := bufio.NewWriter(f)
	for _, item := range items {
		if b, err := json.Marshal(item); err == nil {
			_, _ = w.Write(b)
			_ = w.WriteByte('\n')
		}
	}
	_ = w.Flush()
	_ = f.Close()
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}
