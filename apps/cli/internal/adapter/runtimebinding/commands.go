package runtimebinding

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) deliver[T any](ctx context.Context, mode mutation.Delivery, method string, options protocol.CommandOptions, submit func() (*T, error)) (*T, error) {
	switch mode {
	case mutation.Initial:
	case mutation.Resume, mutation.ObserveOnly, mutation.RetireIfAbsent:
		value, absent, err := r.lookup[T](ctx, method, options)
		if !absent {
			return value, err
		}
		switch mode {
		case mutation.ObserveOnly:
			return nil, authoring.ErrCommandOutcomeUnknown
		case mutation.RetireIfAbsent:
			_, err := r.RetireCommand(ctx, protocol.RetireCommandRequest{Key: options.IdempotencyKey}, mutation.NewCommandID())
			if err != nil {
				return nil, errors.Join(authoring.ErrCommandOutcomeUnknown, err)
			}
			return nil, protocol.WithRegistration(protocol.ProjectError(protocol.ErrCommandRetired), true)
		}
	default:
		return nil, authoring.ErrCommandNotDispatched
	}
	value, err := submit()
	if err == nil {
		return value, nil
	}
	err = classifyError(err)
	if _, accepted := errors.AsType[*protocol.CommandError](err); accepted || errors.Is(err, authoring.ErrCommandNotDispatched) {
		return nil, err
	}
	if failure, ok := errors.AsType[protocol.Failure](err); ok && failure.Recorded() {
		return nil, err
	}
	if mutation.AcknowledgementUncertain(err) && ctx.Err() == nil && !errors.Is(err, protocol.ErrKeyConflict) && !errors.Is(err, protocol.ErrScopeMismatch) {
		recovered, absent, lookupErr := r.lookup[T](ctx, method, options)
		if !absent {
			return recovered, lookupErr
		}
	}
	if mode == mutation.Resume {
		return nil, errors.Join(authoring.ErrCommandOutcomeUnknown, err)
	}
	return nil, err
}

// Only a verified absence may authorize an explicit same-intent retry.
// A lookup refusal or a missing body says nothing about the original write.
func (r *Connection) lookup[T any](ctx context.Context, method string, options protocol.CommandOptions) (value *T, absent bool, err error) {
	key := options.IdempotencyKey
	evidence, err := r.GetCommand(ctx, protocol.GetCommandRequest{Key: key})
	if err != nil {
		return nil, false, errors.Join(authoring.ErrCommandOutcomeUnknown, err)
	}
	if evidence.State == protocol.LookupAbsent {
		return nil, true, nil
	}
	value, err = evidence.Result[T](options.IdempotencyNamespace, method, key)
	if err == nil {
		return value, false, nil
	}
	if failure, ok := errors.AsType[protocol.Failure](err); ok && failure.Recorded() {
		return nil, false, classifyError(err)
	}
	return nil, false, errors.Join(authoring.ErrCommandOutcomeUnknown, classifyError(err))
}
