package delivery

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Waiting governs delivery only. A zero budget stops at the reservation,
// and no observer can cancel the admitted work.
func awaitDispatch[T any](ctx context.Context, wait time.Duration, result <-chan T) (T, bool) {
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case value := <-result:
			return value, true
		case <-ctx.Done():
		case <-timer.C:
		}
	}
	var zero T
	return zero, false
}

func checkCommandIntent(record operation.CommandEvidence, fingerprint string) protocol.Failure {
	if record.Retired() {
		return protocol.WithRegistration(projectError(protocol.ErrCommandRetired), true)
	}
	if record.Expired || record.Fingerprint != fingerprint {
		return protocol.WithRegistration(projectError(protocol.ErrKeyConflict), true)
	}
	return nil
}

// A concurrent delivery may still own the key while waiting on the
// admitted work. Only a committed reservation can turn contention into
// an accepted decision, and only for the very same intent.
func (e *Endpoint) busyCommand(ctx context.Context, method *Method, publicKey, fingerprint string) protocol.OperationResult {
	result := failed(protocol.NewFailure(protocol.ErrCommandProcessing, operation.ErrInProgress.Error()))
	key := operation.ScopedKey(ctx, publicKey)
	record, found, err := e.target.Store.InspectCommand(ctx, key)
	if err != nil {
		return failed(projectError(err))
	}
	if !found {
		return result
	}
	if failure := checkCommandIntent(record, fingerprint); failure != nil {
		return failed(failure)
	}
	if method.Meta.Kind() == kindUnary && e.target.Store.ActiveDispatch(record.AwaitedDispatch(key)) != nil {
		result.Receipt = commandReceipt(e.Scope(ctx), publicKey, record)
	}
	return result
}

// Serialize protects the handoff. After it returns, the durable reservation
// and live dispatch jointly prove progress to duplicate calls and lookups.
func (e *Endpoint) observeExternal(ctx context.Context, call keyedCall, parameters any, wait time.Duration) protocol.OperationResult {
	key := call.key
	previous, found, err := e.target.Store.InspectCommand(ctx, key)
	if err != nil {
		return failed(projectError(err))
	}
	if found {
		if failure := checkCommandIntent(previous, call.fingerprint); failure != nil {
			return failed(failure)
		}
		if len(previous.Payload) != 0 {
			return call.result(ctx, previous.Payload, nil)
		}
		if done := e.target.Store.ActiveDispatch(previous.AwaitedDispatch(key)); done != nil {
			if _, completed := awaitDispatch(ctx, wait, done); !completed {
				return failed(projectError(protocol.ErrCommandProcessing))
			}
			record, err := e.idempotency.CommittedEvidence(ctx, key)
			if err != nil {
				return failed(projectError(err))
			}
			if len(record.Payload) == 0 {
				return failed(projectError(protocol.ErrDispatchUnconfirmed))
			}
			return call.result(ctx, record.Payload, nil)
		}
	}
	work, release, err := e.invocations.attach(context.WithoutCancel(ctx))
	if err != nil {
		return failed(projectError(err))
	}
	admitted := make(chan struct{})
	done := make(chan protocol.OperationResult, 1)
	var finish func()
	if !found {
		finish = e.target.Store.TrackDispatch(key)
	}
	dispatched := false
	call.dispatch = func() context.Context {
		dispatched = true
		if finish == nil {
			finish = e.target.Store.TrackDispatch(key)
		}
		e.target.Store.CommandsChanged()
		close(admitted)
		return work
	}
	go func() {
		defer release()
		result := call.method.ownedReplay(e.target, ctx, parameters, call)
		if dispatched && errors.Is(result.Failure, protocol.ErrCommandProcessing) {
			result = failed(projectError(protocol.ErrDispatchUnconfirmed))
		}
		if finish != nil {
			finish()
		}
		done <- result
	}()
	select {
	case result := <-done:
		return result
	case <-admitted:
	}
	if result, completed := awaitDispatch(ctx, wait, done); completed {
		return result
	}
	return failed(projectError(protocol.ErrCommandProcessing))
}
