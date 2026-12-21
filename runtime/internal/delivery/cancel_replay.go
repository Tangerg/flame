package delivery

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type cancellationSettlement struct {
	SessionID  string         `json:"sessionId"`
	RootRunID  string         `json:"rootRunId"`
	ExecutorID string         `json:"executorId"`
	Outcome    jsontext.Value `json:"outcome"`
}

type cancellationReceipt struct {
	key        string
	method     *Method
	completion *operation.DeferredCompletion
}

func (r *cancellationReceipt) Key() string { return r.key }

func (r *cancellationReceipt) ReserveForRun(ctx context.Context, runID identity.RunID) error {
	return r.completion.ReserveForRun(ctx, runID)
}

func (r *cancellationReceipt) SettleRefusal(ctx context.Context, reason error) error {
	payload, err := encodeStoredOutcome(failed(projectError(wireCancellationError(reason))))
	if err != nil {
		return &runs.CancellationSettlementError{Cause: err}
	}
	recorded, err := r.completion.Complete(ctx, payload)
	if err != nil {
		return &runs.CancellationSettlementError{Cause: err}
	}
	if recorded.Refusal != nil {
		return recorded.Refusal
	}
	return reason
}

func (r *cancellationReceipt) Stage(ctx context.Context, ref runs.ExecutorRef, commit func(context.Context) (runs.CancelResult, error)) error {
	err := r.completion.Stage(ctx, operation.LocalSettlement, func(tx context.Context) ([]byte, error) {
		result, err := commit(tx)
		if err != nil {
			return nil, err
		}
		outcome, err := encodeAtomicResult(r.method, presentCancelResult(result))
		if err != nil {
			return nil, err
		}
		return json.Marshal(cancellationSettlement{SessionID: ref.SessionID.String(), RootRunID: result.Run.Lineage().TreeRootID(result.Run.ID()).String(), ExecutorID: ref.ExecutorID, Outcome: outcome})
	})
	if err != nil {
		return &runs.CancellationSettlementError{Cause: err}
	}
	return nil
}

func (s *Handler) replayCancellation(ctx context.Context, in protocol.CancelRunRequest, call keyedCall) protocol.OperationResult {
	// A retained receipt no longer needs a live Run. The signed address still
	// determines which authority is required to read the original outcome.
	command, err := s.cancellationCommand(ctx, in)
	if err != nil {
		return failed(projectError(err))
	}
	method := call.method
	payload, err := call.replay.InvokeDeferred(ctx, call.key, call.fingerprint, call.admit, func(complete *operation.DeferredCompletion) ([]byte, error) {
		command.Receipt = &cancellationReceipt{key: call.key, method: method, completion: complete}
		result, err := s.runCancellations.Cancel(ctx, command)
		if errors.Is(err, runs.ErrCancellationPending) {
			return nil, operation.ErrInProgress
		}
		if err != nil {
			return nil, err
		}
		return encodeAtomicResult(method, presentCancelResult(result))
	}, func(data []byte, recoverPending bool) ([]byte, error) {
		pending, err := s.decodeCancellationSettlement(ctx, method, in, data)
		if err != nil {
			return nil, err
		}
		if recoverPending {
			if err := s.settleStagedCancellation(ctx, pending, command.RunID); err != nil {
				return nil, err
			}
		}
		return pending.Outcome, nil
	})
	if refusal, ok := errors.AsType[*operation.StoredRefusal](err); ok {
		return failed(protocol.WithRegistration(projectError(wireCancellationError(refusal.Cause)), true))
	}
	return call.result(ctx, payload, wireCancellationError(err))
}

func (s *Handler) decodeCancellationSettlement(ctx context.Context, method *Method, request protocol.CancelRunRequest, data []byte) (cancellationSettlement, error) {
	var pending cancellationSettlement
	if err := decodeStoredJSON(data, &pending); err != nil {
		return pending, fmt.Errorf("idempotency: decode cancellation settlement: %w", err)
	}
	reply := replayOutcome(ctx, s.content, method, pending.Outcome)
	if reply.Failure != nil {
		return pending, fmt.Errorf("idempotency: invalid cancellation outcome: %w", reply.Failure)
	}
	result, ok := reply.Value.(*protocol.Cancellation)
	if !ok || pending.ExecutorID == "" || pending.SessionID != request.SessionID || result.RunID != request.RunID ||
		result.Outcome == nil || result.Outcome.Kind != runoutcome.Canceled {
		return pending, errors.New("idempotency: invalid cancellation settlement")
	}
	return pending, nil
}

func (s *Handler) settleStagedCancellation(ctx context.Context, pending cancellationSettlement, runID identity.RunID) error {
	sessionID, err := identity.ParseSession(pending.SessionID)
	if err != nil {
		return fmt.Errorf("idempotency: cancellation settlement Session: %w", err)
	}
	ref := runs.ExecutorRef{SessionID: sessionID, ExecutorID: pending.ExecutorID}
	rootRunID, err := identity.ParseRun(pending.RootRunID)
	if err != nil {
		return fmt.Errorf("idempotency: cancellation settlement root Run: %w", err)
	}
	if runID == rootRunID {
		return s.runCancellations.SettleRootCancellation(ctx, ref, runID)
	}
	return s.runCancellations.SettleAcceptedSubtreeCancellation(ctx, ref, rootRunID, runID)
}
