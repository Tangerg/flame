package executionctx

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type scopeKey struct{}

type executionScope struct {
	target       runs.ExecutionScope
	capabilities run.Capabilities
	runID        identity.RunID
	toolItem     identity.ItemID
	toolOutput   func(string) bool
	callLifetime context.Context
}

// A new scope carries caller provenance through the parent context, but its
// work belongs to no Run, also when a Run requested it.
func WithSessionScope(ctx context.Context, sessionID identity.SessionID, workspace session.Workspace) context.Context {
	return context.WithValue(ctx, scopeKey{}, executionScope{
		target: runs.ExecutionScope{SessionID: sessionID, Workspace: workspace},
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

// WithCallLifetime gives a Tool call the lifetime of its Run. What the call
// leaves open while the Run waits for an answer ends with it.
func WithCallLifetime(ctx, lifetime context.Context) context.Context {
	scope := currentScope(ctx)
	scope.callLifetime = lifetime
	return context.WithValue(ctx, scopeKey{}, scope)
}

// CallLifetime is ctx itself for a call that no Run can wait with.
func CallLifetime(ctx context.Context) context.Context {
	if lifetime := currentScope(ctx).callLifetime; lifetime != nil {
		return lifetime
	}
	return ctx
}

func ToolOutput(ctx context.Context) func(string) bool {
	return currentScope(ctx).toolOutput
}

func RunCapabilities(ctx context.Context) run.Capabilities {
	return currentScope(ctx).capabilities.Clone()
}

func GoalIncarnationID(ctx context.Context) (goalref.IncarnationID, bool) {
	id := currentScope(ctx).target.GoalIncarnationID
	return id, !id.IsZero()
}

func SessionID(ctx context.Context) identity.SessionID {
	return currentScope(ctx).target.SessionID
}
