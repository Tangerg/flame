package operation

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
)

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
func (r *Replay) InvokeOnce(ctx context.Context, key, fingerprint string, admit ReplayAdmission, execute func() ([]byte, error)) ([]byte, error) {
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
	finish := r.store.TrackDispatch(key)
	defer finish()
	record, err = r.reserveExternal(ctx, key, fingerprint, []byte(OriginatingCommand(ctx).Method))
	if err != nil {
		return nil, err
	}
	record.Payload, err = execute()
	if err != nil {
		return nil, errors.Join(ErrOutcomePending, err)
	}
	return r.finishRecord(ctx, record)
}

func (r *Replay) InvokeOwnedExternal(
	ctx context.Context,
	key, fingerprint string,
	admit ReplayAdmission,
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
		id, err = uuid.FromBytes(record.Settlement)
		if err != nil {
			return nil, ErrInProgress
		}
		if payload, err := r.receiveExternal(ctx, receipts, id, record); len(payload) != 0 || err != nil {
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
			reserved, err := r.reserveExternal(ctx, key, fingerprint, reservedID[:])
			if err != nil {
				return nil, err
			}
			id, record = reservedID, reserved
		}
		work := context.WithoutCancel(ctx)
		var err error
		payload, err = r.executeExternal(work, receipts, id, record, func() error { return start(work, id, success) })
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

func (r *Replay) reserveExternal(ctx context.Context, key, fingerprint string, settlement []byte) (ReplayRecord, error) {
	var record ReplayRecord
	err := r.store.Transact(ctx, func(tx context.Context) error {
		reserved, claimed, err := r.store.Claim(tx, ReplayClaim{Key: key, Fingerprint: fingerprint})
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

func (r *Replay) executeExternal(ctx context.Context, receipts ExternalReceipts, id uuid.UUID, record ReplayRecord, start func() error) ([]byte, error) {
	startErr := start()
	payload, readErr := r.receiveExternal(context.WithoutCancel(ctx), receipts, id, record)
	if len(payload) != 0 {
		return payload, nil
	}
	if readErr == nil && startErr == nil {
		return nil, ErrClaimLost
	}
	return nil, errors.Join(readErr, startErr)
}

func (r *Replay) receiveExternal(ctx context.Context, receipts ExternalReceipts, id uuid.UUID, record ReplayRecord) ([]byte, error) {
	payload, err := receipts.ReadReceipt(id)
	if len(payload) == 0 || err != nil {
		return nil, err
	}
	record.Payload = payload
	projected, err := r.finishRecord(ctx, record)
	if err != nil {
		slog.ErrorContext(ctx, "project external receipt into the replay journal", "error", err)
		return payload, nil
	}
	if err := receipts.RetireReceipt(id); err != nil {
		slog.ErrorContext(ctx, "retire projected external receipt", "error", err)
	}
	return projected, nil
}
