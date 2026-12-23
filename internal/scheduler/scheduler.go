package scheduler

import (
	"context"
	"sync"
	"time"

	"github.com/haoyinag/agent-quota/internal/model"
	"github.com/haoyinag/agent-quota/internal/provider"
)

// OnUpdateFunc is invoked whenever any provider snapshot changes.
type OnUpdateFunc func(snapshots []model.Snapshot)

// Scheduler coordinates dual-speed asynchronous polling (local vs remote).
type Scheduler struct {
	providers      []provider.Provider
	localInterval  time.Duration
	remoteInterval time.Duration
	cachePath      string
	onUpdate       OnUpdateFunc

	mu        sync.RWMutex
	snapshots map[string]model.Snapshot
	inFlight  map[string]bool
	order     []string
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

func New(providers []provider.Provider, localInterval, remoteInterval time.Duration, cachePath string, onUpdate OnUpdateFunc) *Scheduler {
	cached := loadCache(cachePath)
	order := make([]string, 0, len(providers))
	snaps := make(map[string]model.Snapshot, len(providers))
	deduped := make([]provider.Provider, 0, len(providers))
	seen := make(map[string]bool, len(providers))
	for _, p := range providers {
		if seen[p.ID()] {
			continue
		}
		seen[p.ID()] = true
		deduped = append(deduped, p)
		order = append(order, p.ID())
		if c, ok := cached[p.ID()]; ok {
			snaps[p.ID()] = c
		} else {
			snaps[p.ID()] = model.Snapshot{
				ProviderID:   p.ID(),
				ProviderName: p.Name(),
			}
		}
	}
	return &Scheduler{
		providers:      deduped,
		localInterval:  localInterval,
		remoteInterval: remoteInterval,
		cachePath:      cachePath,
		onUpdate:       onUpdate,
		snapshots:      snaps,
		inFlight:       make(map[string]bool),
		order:          order,
	}
}

// Start launches background polling loops and performs an initial non-blocking fetch.
func (s *Scheduler) Start(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel

	// Emit cached / loading placeholders immediately so UI shows all active providers at t=0.
	if s.onUpdate != nil {
		s.onUpdate(s.Snapshots())
	}

	// Initial fetch: local immediately, remote asynchronously.
	s.RefreshAll(ctx)

	s.wg.Add(2)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(s.localInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.refreshKind(ctx, provider.SourceLocal)
			}
		}
	}()

	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(s.remoteInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.refreshKind(ctx, provider.SourceRemote)
			}
		}
	}()
}

// Stop cancels all background polling and waits for goroutines to exit.
func (s *Scheduler) Stop() {
	if s.cancel != nil {
		s.cancel()
	}
	s.wg.Wait()
}

// RefreshAll triggers an immediate asynchronous refresh of all providers.
func (s *Scheduler) RefreshAll(ctx context.Context) {
	forceCtx := provider.WithForceRefresh(ctx)
	for _, p := range s.providers {
		s.triggerFetch(forceCtx, p)
	}
}

// Snapshots returns an ordered copy of the latest provider snapshots.
func (s *Scheduler) Snapshots() []model.Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Snapshot, 0, len(s.order))
	for _, id := range s.order {
		if snap, ok := s.snapshots[id]; ok {
			out = append(out, snap)
		}
	}
	return out
}

func (s *Scheduler) refreshKind(ctx context.Context, kind provider.SourceKind) {
	for _, p := range s.providers {
		if p.Kind() == kind {
			s.triggerFetch(ctx, p)
		}
	}
}

func (s *Scheduler) triggerFetch(ctx context.Context, p provider.Provider) {
	id := p.ID()
	s.mu.Lock()
	if s.inFlight[id] {
		s.mu.Unlock()
		return
	}
	s.inFlight[id] = true
	s.mu.Unlock()

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			s.inFlight[id] = false
			s.mu.Unlock()
		}()

		snap, err := p.Fetch(ctx)

		s.mu.Lock()
		prev := s.snapshots[id]
		if err != nil {
			// Preserve last valid groups if available, mark stale and record error.
			if len(prev.Groups) > 0 {
				prev.Err = err.Error()
				prev.Stale = true
				s.snapshots[id] = prev
			} else {
				snap.Err = err.Error()
				snap.Stale = false
				s.snapshots[id] = snap
			}
		} else {
			snap.Err = ""
			snap.Stale = false
			s.snapshots[id] = snap
		}
		s.mu.Unlock()

		snaps := s.Snapshots()
		if err == nil && s.cachePath != "" {
			saveCache(s.cachePath, snaps)
		}
		if s.onUpdate != nil {
			s.onUpdate(snaps)
		}
	}()
}
