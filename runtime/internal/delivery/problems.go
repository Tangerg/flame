package delivery

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
)

func runtimeProduced(detail string, cause error) protocol.Failure {
	return protocol.NewFailure(protocol.ErrInternal, "the runtime produced "+detail, cause)
}

func projectError(err error) protocol.Failure {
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
	return protocol.ProjectError(dependencyError(err))
}

// A dependency's availability can affect any operation. Only plugin APIs
// expose the installation and release decisions behind that dependency.
func dependencyError(err error) error {
	switch {
	case errors.Is(err, sessions.ErrHistoryChanged):
		return protocol.ErrHistoryChanged
	case errors.Is(err, operation.ErrStagingFull):
		return protocol.ErrOperationLimited
	case errors.Is(err, plugin.ErrStale):
		return protocol.ErrConditionStale
	case errors.Is(err, plugin.ErrUnavailable), errors.Is(err, plugin.ErrDisabled), errors.Is(err, plugin.ErrInUse):
		return protocol.NewFailure(protocol.ErrUnavailable, "a required provider is unavailable", err)
	default:
		return err
	}
}
