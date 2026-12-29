package delivery

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/telemetry"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
)

func runtimeProduced(detail string, cause error) protocol.Failure {
	return protocol.NewFailure(protocol.ErrInternal, "the runtime produced "+detail, cause)
}

// logDefect says why Runtime itself failed. A client only learns that it did.
func logDefect(ctx context.Context, method Name, failure protocol.Failure) {
	if failure == nil || failure.Problem().Code != protocol.ProblemInternalError {
		return
	}
	slog.ErrorContext(ctx, "delivery: request failed",
		telemetry.RPCMethod(method.String()), telemetry.RequestID(operation.RequestID(ctx)), telemetry.Error(errors.Unwrap(failure)))
}

func toFailure(err error) protocol.Failure {
	if errors.Is(err, frame.ErrConflict) {
		return protocol.NewFailure(protocol.ErrKeyConflict, "idempotency key already binds a different command", err)
	}
	if _, found := errors.AsType[protocol.Failure](err); found {
		return protocol.ProjectError(err)
	}
	if errors.Is(err, context.Canceled) {
		return protocol.NewFailure(protocol.ErrInterrupted, "the request was interrupted", err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return protocol.NewFailure(protocol.ErrDeadline, "the request deadline passed", err)
	}
	return protocol.ProjectError(wireDependencyError(err))
}

// Any operation can need a plugin or an MCP server that cannot serve now.
func wireDependencyError(err error) error {
	if disconnected, known := errors.AsType[*mcpserver.NotConnectedError](err); known {
		return protocol.NewFailure(protocol.ErrServerUnavailable, disconnected.Server.String()+" is not connected", err)
	}
	switch {
	case errors.Is(err, sessions.ErrHistoryChanged):
		return protocol.ErrHistoryChanged
	case errors.Is(err, operation.ErrStagingFull):
		return protocol.ErrOperationLimited
	case errors.Is(err, plugin.ErrStale):
		return protocol.ErrConditionStale
	case errors.Is(err, plugin.ErrUnavailable):
		return missingPlugin(protocol.ErrPluginUnavailable, err)
	default:
		return err
	}
}

// missingPlugin says which plugin is in the way, if its error knows.
func missingPlugin(kind protocol.ProblemKind, err error) protocol.Failure {
	var reason string
	if unavailable, known := errors.AsType[*plugin.UnavailableError](err); known {
		reason = unavailable.Reason()
	}
	return protocol.NewFailure(kind, reason, err)
}
