package delivery

import (
	"context"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type runSubmission[P any] func(*handler, context.Context, P, runs.CommandIdentity) (*runs.Cancellation, error)

// Start, Steer and Respond are complete at admission. Only a stop can
// leave the caller waiting for the Run to end.
func immediate[P any](accept func(*handler, context.Context, P, runs.CommandIdentity) error) runSubmission[P] {
	return func(h *handler, ctx context.Context, p P, intent runs.CommandIdentity) (*runs.Cancellation, error) {
		return nil, accept(h, ctx, p, intent)
	}
}

type runAdmission struct {
	submit runSubmission[any]
	result func(operation.CommandEvidence) (any, error)
}

// Direct delivery and commands.get project the same committed admission.
func (r *Registry) runCommand[P, R any](
	meta MethodMeta, op runs.CommandOperation,
	submit runSubmission[P],
	result func(operation.CommandEvidence) (R, error),
) {
	if r.byRun[op] != nil {
		panic(fmt.Sprintf("delivery: run command %q is registered twice", op))
	}
	method := r.add(meta, runCommand, unary[P, R](), nil)
	method.run = &runAdmission{
		submit: func(h *handler, ctx context.Context, p any, intent runs.CommandIdentity) (*runs.Cancellation, error) {
			return submit(h, ctx, p.(P), intent)
		},
		result: func(record operation.CommandEvidence) (any, error) {
			value, err := result(record)
			if err != nil {
				return nil, err
			}
			if err := method.Meta.ValidateResult(value); err != nil {
				return nil, runtimeProduced("an invalid response", err)
			}
			return value, nil
		},
	}
	r.byRun[op] = method
}

func (r *Registry) admittedRun(record operation.CommandEvidence) *Method {
	if record.RequestID == "" {
		return nil
	}
	return r.byRun[runs.CommandOperation(record.RunOperation)]
}

func (m *Method) runResult(scope, key string, record operation.CommandEvidence) protocol.OperationResult {
	if contract.admittedRun(record) != m {
		return failed(toFailure(operation.ErrOutcomeConflict))
	}
	if record.Removed {
		return failed(protocol.WithRegistration(toFailure(protocol.ErrHistoryChanged), true))
	}
	value, err := m.run.result(record)
	if err != nil {
		return failed(toFailure(err))
	}
	return protocol.OperationResult{Receipt: m.runReceipt(scope, key, record), Value: value}
}

// A replay must not consume input again or compare today's conditions to an
// earlier command. Only a stop can still have an outcome to wait for.
func (e *Endpoint) runEvidence(ctx context.Context, method *Method, params admittedParameters, key string, wait time.Duration, releaseKey func()) (operation.CommandEvidence, error) {
	record, found, err := e.target.Store.InspectCommand(ctx, key)
	if err != nil {
		return record, err
	}
	var stop *runs.Cancellation
	if found {
		if failure := checkCommandIntent(record, params.fingerprint); failure != nil {
			return record, failure
		}
		if record.Removed || runs.CommandOperation(record.RunOperation) != runs.CommandCancellation {
			return record, nil
		}
		stop = e.target.RunCancellations.Follow(ctx, record.CancelTarget, record.CancelReason)
		if stop == nil || wait == 0 {
			return record, nil
		}
	} else {
		if failure := e.enforceCapabilities(method.Meta, params.members); failure != nil {
			return record, failure
		}
		intent := runs.CommandIdentity{
			Key: key, Fingerprint: params.fingerprint, RequestID: operation.OriginatingCommand(ctx).RequestID,
		}
		stop, err = method.run.submit(e.target, ctx, params.value, intent)
		if err != nil {
			return record, err
		}
	}
	// Only admission is exclusive. A replay can now join the stop, even
	// while the original caller is waiting for it.
	releaseKey()
	if !found {
		e.target.Store.CommandsChanged()
	}
	if err := waitForStop(ctx, stop, wait); err != nil {
		return record, err
	}
	return e.idempotency.CommittedEvidence(ctx, key)
}

func (m *Method) runReceipt(scope, key string, record operation.CommandEvidence) *protocol.Receipt {
	receipt := commandReceipt(scope, key, record)
	receipt.Method = m.Meta.Name.String()
	receipt.Refs = []protocol.Ref{
		{Type: "Session", ID: record.SessionID},
		{Type: "History", ID: record.HistoryID},
		{Type: "Run", ID: record.RunID},
	}
	if record.UserItemID != "" {
		receipt.Refs = append(receipt.Refs, protocol.Ref{Type: "Item", ID: record.UserItemID})
	}
	return receipt
}

func (r *Registry) presentRunCommand(lookup *protocol.CommandLookup, record operation.CommandEvidence, scope string, include bool) error {
	method := r.admittedRun(record)
	if method == nil {
		return operation.ErrOutcomeConflict
	}
	receipt := method.runReceipt(scope, lookup.Key, record)
	lookup.State = protocol.LookupAccepted
	lookup.Outcome = protocol.DecisionDone
	lookup.Receipt = receipt
	lookup.Body = &protocol.CommandBody{State: protocol.BodyNotRequested, Refs: receipt.Refs}
	if record.Removed {
		lookup.Body.State = protocol.BodyExpired
		return nil
	}
	if !include {
		return nil
	}
	value, err := method.run.result(record)
	if err != nil {
		return err
	}
	lookup.Body.State = protocol.BodyIncluded
	lookup.Decision, err = CommandDecision(*receipt, value, nil)
	return err
}
