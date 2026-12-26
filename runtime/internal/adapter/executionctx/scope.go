package executionctx

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
)

type scopeKey struct{}

type executionScope struct {
	target       runs.ExecutionScope
	capabilities run.Capabilities
	runID        identity.RunID
	toolItem     identity.ItemID
	toolOutput   func(string) bool
}

// A new scope carries caller provenance through the parent context, but its
// work belongs to no Run, also when a Run requested it.
func WithSessionScope(ctx context.Context, sessionID identity.SessionID, workspace string) context.Context {
	return context.WithValue(ctx, scopeKey{}, executionScope{
		target: runs.ExecutionScope{SessionID: sessionID, CWD: workspace, WorkspaceCWD: workspace},
	})
}

func WithRunScope(ctx context.Context, target runs.ExecutionScope, capabilities run.Capabilities) context.Context {
	return context.WithValue(ctx, scopeKey{}, executionScope{target: target, capabilities: capabilities.Normalized()})
}

func currentScope(ctx context.Context) executionScope {
	scope, _ := ctx.Value(scopeKey{}).(executionScope)
	return scope
}

// Scope is where the Run that a call belongs to works.
func Scope(ctx context.Context) runs.ExecutionScope { return currentScope(ctx).target }

// WithRun names the Run that owns the work of ctx. Its execution can hold more
// Runs than one.
func WithRun(ctx context.Context, id identity.RunID) context.Context {
	scope := currentScope(ctx)
	scope.runID = id
	return context.WithValue(ctx, scopeKey{}, scope)
}

func RunID(ctx context.Context) identity.RunID { return currentScope(ctx).runID }

func WithToolOutput(ctx context.Context, item identity.ItemID, publish func(string) bool) context.Context {
	scope := currentScope(ctx)
	scope.toolItem = item
	scope.toolOutput = publish
	return context.WithValue(ctx, scopeKey{}, scope)
}

func ToolItem(ctx context.Context) identity.ItemID { return currentScope(ctx).toolItem }

func ToolOutput(ctx context.Context) func(string) bool {
	return currentScope(ctx).toolOutput
}

func RunCapabilities(ctx context.Context) run.Capabilities {
	return currentScope(ctx).capabilities.Clone()
}

func CWD(ctx context.Context) (string, bool) {
	cwd := currentScope(ctx).target.CWD
	return cwd, cwd != ""
}

func WorkspaceCWD(ctx context.Context) (string, bool) {
	cwd := currentScope(ctx).target.WorkspaceCWD
	return cwd, cwd != ""
}

func Isolated(ctx context.Context) bool {
	return currentScope(ctx).target.Isolated()
}

func GoalIncarnationID(ctx context.Context) (goalref.IncarnationID, bool) {
	id := currentScope(ctx).target.GoalIncarnationID
	return id, !id.IsZero()
}

func SessionID(ctx context.Context) identity.SessionID {
	return currentScope(ctx).target.SessionID
}
