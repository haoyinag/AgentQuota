package provider

import (
	"context"

	"github.com/haoyinag/agent-quota/internal/model"
)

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
