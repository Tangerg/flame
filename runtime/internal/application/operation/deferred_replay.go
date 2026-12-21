package operation

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/Tangerg/flame/sdk/go/identity"
)

type DeferredCompletion struct {
	replay   *Replay
	record   ReplayRecord
	reserved atomic.Bool
}

func (c *DeferredCompletion) ReserveForRun(ctx context.Context, runID identity.RunID) error {
	if runID.IsZero() {
		return errors.New("idempotency: deferred live work requires its original Run")
	}
	if err := c.claim(ctx, runID, LocalSettlement); err != nil {
		return err
	}
	c.reserved.Store(true)
	return nil
}

func (c *DeferredCompletion) Stage(ctx context.Context, owner SettlementOwner, write func(context.Context) ([]byte, error)) error {
	return c.replay.store.Transact(ctx, func(tx context.Context) error {
		if !c.reserved.Load() {
			if err := c.claim(tx, identity.RunID{}, owner); err != nil {
				return err
			}
		}
		staged := c.record
		var err error
		staged.Settlement, err = write(tx)
		if err != nil {
			return err
		}
		return c.replay.store.StageSettlement(tx, staged)
	})
}

func (c *DeferredCompletion) Complete(ctx context.Context, payload []byte) (ReplayRecord, error) {
	if !c.reserved.Load() {
		return ReplayRecord{}, ErrClaimLost
	}
	if len(payload) == 0 {
		return ReplayRecord{}, errors.New("idempotency: reserved completion requires an outcome")
	}
	record := c.record
	record.Payload = payload
	return c.replay.persistOutcome(ctx, record)
}

func (c *DeferredCompletion) claim(ctx context.Context, runID identity.RunID, owner SettlementOwner) error {
	record, claimed, err := c.replay.store.Claim(ctx, ReplayClaim{
		Key: c.record.Key, Fingerprint: c.record.Fingerprint, RunID: runID,
	}, owner)
	if err != nil {
		return fmt.Errorf("idempotency: reserve settlement: %w", err)
	}
	if claimed {
		return nil
	}
	if record.Settled() {
		return errAtomicResultExists
	}
	return ErrInProgress
}

func (r *Replay) atomicResult(ctx context.Context, key, fingerprint string) ([]byte, error) {
	previous, found, err := r.store.Lookup(ctx, key, fingerprint)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrClaimLost
	}
	return settledPayload(previous)
}

func (r *Replay) InvokeDeferred(
	ctx context.Context,
	key, fingerprint string,
	admit ReplayAdmission,
	execute func(*DeferredCompletion) ([]byte, error),
	settle func(data []byte, recoverPending bool) ([]byte, error),
) ([]byte, error) {
	previous, found, err := r.store.Lookup(ctx, key, fingerprint)
	if err != nil {
		return nil, err
	}
	if found {
		if len(previous.Settlement) == 0 {
			return settledPayload(previous)
		}
		previous.Payload, err = settle(previous.Settlement, true)
		if err != nil {
			return nil, err
		}
		return r.finishRecord(ctx, previous)
	}

	if err := admit.check(ctx); err != nil {
		return nil, err
	}
	completion := &DeferredCompletion{
		replay: r, record: ReplayRecord{Key: key, Fingerprint: fingerprint},
	}
	payload, err := execute(completion)
	if errors.Is(err, errAtomicResultExists) {
		return r.atomicResult(ctx, key, fingerprint)
	}
	workErr := err
	// A live owner can still hold the transaction after its caller's wait
	// expires. A second synchronous lookup here would restart that wait.
	if errors.Is(workErr, ErrInProgress) || workErr != nil && !completion.reserved.Load() {
		return nil, workErr
	}
	// The business transaction can run on the Run owner and can roll back
	// after staging. Only the committed record may advance acknowledgement.
	readCtx, cancel := settlementContext(ctx)
	defer cancel()
	committed, found, err := r.store.Lookup(readCtx, key, fingerprint)
	if err != nil {
		return nil, settlementError(err)
	}
	if !found {
		if completion.reserved.Load() || len(payload) == 0 {
			return nil, ErrClaimLost
		}
		outcome, _, err := r.commitOutcome(ctx, key, fingerprint, func(context.Context) ([]byte, error) { return payload, nil })
		return outcome, err
	}
	if committed.Settled() {
		return settledPayload(committed)
	}
	if workErr != nil {
		return nil, workErr
	}
	if len(committed.Settlement) == 0 {
		return nil, ErrInProgress
	}
	payload, err = settle(committed.Settlement, false)
	if err != nil {
		return nil, err
	}
	committed.Payload = payload
	return r.finishRecord(ctx, committed)
}
