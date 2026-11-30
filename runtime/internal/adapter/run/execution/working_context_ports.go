package execution

import (
	"context"

	"github.com/Tangerg/flame/packages/go-sdk/identity"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	corechat "github.com/Tangerg/scope/core/chat"
)

type planReader interface {
	List(ctx context.Context, sessionID identity.SessionID) ([]plan.Step, error)
}

type goalReader interface {
	Current(ctx context.Context, sessionID identity.SessionID) (goal.Goal, bool, error)
}

type interactionModelContextState interface {
	CurrentSessionState(ctx context.Context, sessionID identity.SessionID) ([]corechat.Message, error)
}

type MemoryContext struct {
	Pinned   MemorySection
	Recalled MemorySection
}

type MemorySection struct {
	Text       string
	References []string
}

func (m MemorySection) sources(kind contextSourceKind) contextSources {
	sources := make(contextSources, len(m.References))
	for index, reference := range m.References {
		sources[index] = kind.source(reference)
	}
	return sources
}

type agentMemoryReader interface {
	Context(ctx context.Context, project, query string) (MemoryContext, error)
}
