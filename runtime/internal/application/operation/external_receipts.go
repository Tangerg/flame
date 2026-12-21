package operation

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"log/slog"

	"github.com/google/uuid"
)

// Dispatch hands an admitted operation to the Runtime lifetime. The
// caller's cancellation continues to govern every step up to reservation.
type Dispatch func() context.Context

// A workflow calls Dispatch only after committing both its intent and receipt.
type WorkflowSubmission struct {
	Receipt  ReplayClaim
	Dispatch Dispatch
}

type ExternalExecution func(context.Context, uuid.UUID, []byte) error

type ExternalReply[T any] func(context.Context, T, ExternalExecution) (bool, error)

type ExternalCompletion func(context.Context, ExternalExecution, []byte) ([]byte, error)

type ExternalReceipts interface {
	// Absence means no writer started the operation. An admitted writer with
	// no receipt returns ErrInProgress.
	ReadReceipt(uuid.UUID) ([]byte, error)
	RetireReceipt(uuid.UUID) error
}

type ExternalWriter interface {
	ExternalReceipts
	Write(context.Context, uuid.UUID, []byte) error
}

// InvokeOnce reserves the dispatch before crossing a boundary that has no
// independent receipt service. A reservation survives both interruption and
// restart. It never gives another invocation permission to dispatch.
func (r *Replay) InvokeOnce(ctx context.Context, key, fingerprint string, admit ReplayAdmission, dispatch Dispatch, execute func(context.Context) ([]byte, error)) ([]byte, error) {
	record, found, err := r.store.Lookup(ctx, key, fingerprint)
	if err != nil {
		return nil, err
	}
	if found {
		if !record.Settled() {
			return nil, ErrOutcomePending
		}
		return settledPayload(record)
	}
	if err := admit.check(ctx); err != nil {
		return nil, err
	}
	record, err = r.reserveExternal(ctx, key, fingerprint, externalPlan{})
	if err != nil {
		return nil, err
	}
	work := dispatch()
	record.Payload, err = execute(work)
	if err != nil {
		return nil, errors.Join(ErrOutcomePending, err)
	}
	return r.finishRecord(work, record)
}

func (r *Replay) InvokeOwnedExternal(
	ctx context.Context,
	key, fingerprint string,
	admit ReplayAdmission,
	dispatch Dispatch,
	receipts ExternalReceipts,
	prepare func(ExternalCompletion) error,
	refuse func(error) ([]byte, error),
) ([]byte, error) {
	record, found, err := r.store.Lookup(ctx, key, fingerprint)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	if found {
		if record.Settled() {
			return settledPayload(record)
		}
		plan, err := record.externalPlan()
		if err != nil {
			return nil, err
		}
		if plan.WriterID == uuid.Nil || plan.Command != nil {
			return nil, ErrOutcomeConflict
		}
		id = plan.WriterID
		if payload, err := r.receiveExternal(ctx, receipts, id, record, nil); len(payload) != 0 || err != nil {
			return payload, err
		}
	}
	if err := admit.check(ctx); err != nil {
		return nil, err
	}

	var payload []byte
	invoked := false
	err = prepare(func(ctx context.Context, start ExternalExecution, success []byte) ([]byte, error) {
		invoked = true
		if id == uuid.Nil {
			reservedID, err := uuid.NewRandom()
			if err != nil {
				return nil, err
			}
			reserved, err := r.reserveExternal(ctx, key, fingerprint, externalPlan{WriterID: reservedID})
			if err != nil {
				return nil, err
			}
			id, record = reservedID, reserved
		}
		work := dispatch()
		var err error
		payload, err = r.executeExternal(work, receipts, id, record, nil, func() error { return start(work, id, success) })
		return payload, err
	})
	if invoked || ctx.Err() != nil {
		return payload, err
	}
	if err == nil {
		return nil, ErrClaimLost
	}
	if id == uuid.Nil {
		payload, _, err = r.commitOutcome(ctx, key, fingerprint, func(context.Context) ([]byte, error) {
			return refuse(err)
		})
		return payload, err
	}
	record.Payload, err = refuse(err)
	if err != nil {
		return nil, err
	}
	return r.finishRecord(ctx, record)
}

func (r *Replay) reserveExternal(ctx context.Context, key, fingerprint string, plan externalPlan) (ReplayRecord, error) {
	var record ReplayRecord
	settlement, err := json.Marshal(plan)
	if err != nil {
		return record, err
	}
	err = r.store.Transact(ctx, func(tx context.Context) error {
		reserved, claimed, err := r.store.Claim(tx, ReplayClaim{Key: key, Fingerprint: fingerprint}, PlanSettlement)
		if err != nil {
			return err
		}
		if !claimed {
			return ErrInProgress
		}
		reserved.Settlement = settlement
		record = reserved
		return r.store.StageSettlement(tx, record)
	})
	return record, err
}

func (r *Replay) executeExternal(ctx context.Context, receipts ExternalReceipts, id uuid.UUID, record ReplayRecord, project ProjectReceipt, start func() error) ([]byte, error) {
	startErr := start()
	payload, readErr := r.receiveExternal(context.WithoutCancel(ctx), receipts, id, record, project)
	if len(payload) != 0 {
		return payload, nil
	}
	if readErr == nil && startErr == nil {
		return nil, ErrClaimLost
	}
	return nil, errors.Join(readErr, startErr)
}

func (r *Replay) receiveExternal(ctx context.Context, receipts ExternalReceipts, id uuid.UUID, record ReplayRecord, project ProjectReceipt) ([]byte, error) {
	payload, err := receipts.ReadReceipt(id)
	if len(payload) == 0 || err != nil {
		return nil, err
	}
	record.Payload = payload
	writeCtx, cancel := settlementContext(ctx)
	defer cancel()
	err = r.store.Transact(writeCtx, func(tx context.Context) error {
		if project != nil {
			if err := project(tx, payload); err != nil {
				return err
			}
		}
		_, err := r.store.Complete(tx, record)
		return err
	})
	if err != nil {
		return nil, errors.Join(ErrOutcomePending, err)
	}
	if err := receipts.RetireReceipt(id); err != nil {
		slog.ErrorContext(ctx, "retire projected external receipt", "error", err)
	}
	return payload, nil
}
