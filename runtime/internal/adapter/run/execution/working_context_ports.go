package execution

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"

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

type compactionHook interface {
	BeforeCompaction(ctx context.Context, sessionID identity.SessionID, cwd string) (bool, error)
}

// PluginContext is what one plugin adds to a Run.
type PluginContext struct {
	Plugin string
	pluginsdk.RunContext
}

type runContextPlugins interface {
	ContributeRunContext(ctx context.Context, scope runs.ExecutionScope, message string) ([]PluginContext, error)
}
