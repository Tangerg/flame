package delivery

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
)

type cancellationSettlement struct {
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
	err := r.completion.Stage(ctx, func(tx context.Context) ([]byte, error) {
		result, err := commit(tx)
		if err != nil {
			return nil, err
		}
		outcome, err := encodeAtomicResult(r.method, presentCancelResult(result))
		if err != nil {
			return nil, err
		}
		return json.Marshal(cancellationSettlement{ExecutorID: ref.ExecutorID, Outcome: outcome})
	})
	if err != nil {
		return &runs.CancellationSettlementError{Cause: err}
	}
	return nil
}

func (s *Handler) settleReplayedCancellation(ctx context.Context, method *Method, runID string, data []byte, recoverPending bool) ([]byte, error) {
	pending, response, err := decodeCancellationSettlement(method, runID, data)
	if err != nil {
		return nil, err
	}
	if response.RootRun != nil && !s.requestCanUseFeature(ctx, protocol.FeatureChildRuns) {
		return nil, runs.ErrChildRunNotAllowed
	}
	if recoverPending {
		if err := s.settleStagedCancellation(ctx, pending.ExecutorID, response); err != nil {
			return nil, err
		}
	}
	return pending.Outcome, nil
}

func (s *Handler) replayCancellation(ctx context.Context, in protocol.CancelRunRequest, call keyedCall) protocol.OperationResult {
	method := call.method
	payload, err := call.replay.InvokeDeferred(ctx, call.key, call.fingerprint, call.admit, func(complete *operation.DeferredCompletion) ([]byte, error) {
		receipt := &cancellationReceipt{key: call.key, method: method, completion: complete}
		_, err := s.cancelRun(ctx, in, receipt)
		return nil, err
	}, func(data []byte, recoverPending bool) ([]byte, error) {
		return s.settleReplayedCancellation(ctx, method, in.RunID, data, recoverPending)
	})
	replayed := call.result(ctx, payload, wireCancellationError(err))
	if replayed.Failure != nil {
		return replayed
	}
	response, ok := replayed.Value.(*protocol.CancelRunResponse)
	if !ok {
		return failed(projectError(errors.New("idempotency: replayed cancellation has an unexpected result")))
	}
	if response.RootRun != nil && !s.requestCanUseFeature(ctx, protocol.FeatureChildRuns) {
		return failed(projectError(wireCancellationError(runs.ErrChildRunNotAllowed)))
	}
	return replayed
}

func decodeCancellationSettlement(method *Method, runID string, data []byte) (cancellationSettlement, *protocol.CancelRunResponse, error) {
	var pending cancellationSettlement
	if err := decodeStoredJSON(data, &pending); err != nil {
		return pending, nil, fmt.Errorf("idempotency: decode cancellation settlement: %w", err)
	}
	reply := replayOutcome(method, pending.Outcome)
	if reply.Failure != nil {
		return pending, nil, fmt.Errorf("idempotency: invalid cancellation outcome: %w", reply.Failure)
	}
	result, ok := reply.Value.(*protocol.CancelRunResponse)
	if !ok || pending.ExecutorID == "" || result.Run.ID != runID ||
		result.Run.Outcome == nil || result.Run.Outcome.Type != runoutcome.Canceled {
		return pending, nil, errors.New("idempotency: invalid cancellation settlement")
	}
	return pending, result, nil
}

func (s *Handler) settleStagedCancellation(ctx context.Context, executorID string, response *protocol.CancelRunResponse) error {
	sessionID, err := identity.ParseSession(response.Run.SessionID)
	if err != nil {
		return fmt.Errorf("idempotency: cancellation settlement Session: %w", err)
	}
	ref := runs.ExecutorRef{SessionID: sessionID, ExecutorID: executorID}
	runID, err := identity.ParseRun(response.Run.ID)
	if err != nil {
		return fmt.Errorf("idempotency: cancellation settlement Run: %w", err)
	}
	if response.RootRun == nil {
		return s.runCancellations.SettleRootCancellation(ctx, ref, runID)
	}
	rootRunID, err := identity.ParseRun(response.RootRun.ID)
	if err != nil {
		return fmt.Errorf("idempotency: cancellation settlement root Run: %w", err)
	}
	return s.runCancellations.SettleAcceptedSubtreeCancellation(ctx, ref, rootRunID, runID)
}
