package delivery

import (
	"context"
	"errors"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

func pluginProviderErrors(other ...string) []string {
	return append([]string{protocol.ErrPluginUnavailable.Error(), protocol.ErrSourceChanged.Error()}, other...)
}

func runtimeProduced(detail string, cause error) protocol.Failure {
	return protocol.NewFailure(protocol.ErrInternalError, "the runtime produced "+detail, cause)
}

func projectError(err error) protocol.Failure {
	if errors.Is(err, frame.ErrConflict) {
		return protocol.NewFailure(protocol.ErrIdempotencyConflict, "idempotency key already binds a different command", err)
	}
	if _, found := errors.AsType[protocol.Failure](err); found {
		return protocol.ProjectError(err)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return protocol.ProjectError(err)
	}
	return protocol.ProjectError(wirePluginError(err))
}
