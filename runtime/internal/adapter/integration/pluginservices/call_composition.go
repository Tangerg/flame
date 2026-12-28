package pluginservices

import (
	"context"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
)

// CallComposition applies the contributions that a model call and a proposed
// Tool call pass through.
type CallComposition struct {
	calls *CommandCalls
	mu    sync.Mutex
	held  map[*heldExchange]struct{}
}

func NewCallComposition(calls *CommandCalls) *CallComposition {
	return &CallComposition{calls: calls, held: make(map[*heldExchange]struct{})}
}

// Reach lets work be refused before it starts, while a contribution that it was
// given cannot run.
func (o *CallComposition) Reach(ctx context.Context, sources []plugin.ContributionSource) error {
	for _, source := range sources {
		if err := reach(ctx, o.calls.backends, source); err != nil {
			return err
		}
	}
	return nil
}

// Pending names a backend of one of the releases that cannot run yet.
func (o *CallComposition) Pending(releases []plugin.Dependency) error {
	return o.calls.backends.Pending(releases)
}
