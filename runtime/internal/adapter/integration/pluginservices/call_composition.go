package pluginservices

import (
	"context"
	"errors"
	"sync"

	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"

	framehost "github.com/Tangerg/frame/runtime/host"
)

// CallComposition applies the contributions that a model call and a proposed
// Tool call pass through.
type CallComposition struct {
	calls     *CommandCalls
	admission framehost.Admission
	mu        sync.Mutex
	held      map[*heldExchange]struct{}
}

func NewCallComposition(calls *CommandCalls, admission framehost.Admission) (*CallComposition, error) {
	if calls == nil || !admission.Valid() {
		return nil, errors.New("model composition: installed calls and admission are required")
	}
	return &CallComposition{calls: calls, admission: admission, held: make(map[*heldExchange]struct{})}, nil
}

// Reach lets work be refused before it starts, while a contribution that it was
// given cannot run.
func (o *CallComposition) Reach(ctx context.Context, bindings []plugins.ContributionBinding) error {
	for _, binding := range bindings {
		if err := reach(ctx, o.calls.backends, binding); err != nil {
			return err
		}
	}
	return nil
}

// Pending names a backend of one of the releases that cannot run yet.
func (o *CallComposition) Pending(releases []plugin.Dependency) error {
	return o.calls.backends.Pending(releases)
}
