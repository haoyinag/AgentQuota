package provider

import (
	"context"

	"github.com/haoyinag/agent-quota/internal/model"
)

type forceRefreshCtxKey struct{}

// WithForceRefresh returns a context signaling providers with internal caches to bypass TTL and fetch live data.
func WithForceRefresh(ctx context.Context) context.Context {
	return context.WithValue(ctx, forceRefreshCtxKey{}, true)
}

// IsForceRefresh reports whether the context requests bypassing internal provider caches.
func IsForceRefresh(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(forceRefreshCtxKey{}).(bool)
	return v
}

// SourceKind distinguishes fast local providers from slower remote providers.
type SourceKind int

const (
	SourceLocal SourceKind = iota
	SourceRemote
)

// Provider is the extensible interface for any AI coding agent quota source.
type Provider interface {
	ID() string
	Name() string
	Kind() SourceKind
	Fetch(ctx context.Context) (model.Snapshot, error)
}

// Detectable is an optional interface for Auto-Discovery.
// Providers returning false are skipped cleanly at startup when not installed/configured.
type Detectable interface {
	Available() bool
}

// IsAvailable returns true if p is ready to be polled on this machine.
func IsAvailable(p Provider) bool {
	if d, ok := p.(Detectable); ok {
		return d.Available()
	}
	return true
}
