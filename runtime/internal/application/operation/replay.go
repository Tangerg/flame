package operation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/keylock"

	"github.com/samber/lo"
)

var (
	ErrClaimLost       = errors.New("idempotency: claim is no longer available")
	ErrOutcomeConflict = errors.New("idempotency: completed outcome differs from the execution result")
	ErrInProgress      = errors.New("command outcome is not yet known; retain the original request identity")
	ErrOutcomePending  = errors.New("operation outcome persistence is still pending")
)

// An unresolved reservation cannot expire: elapsed time does not prove whether its
// business mutation committed.
const ReplayRetention = 24 * time.Hour

const settlementTimeout = 5 * time.Second

func settlementContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), settlementTimeout)
}

// Once a command has succeeded, the caller's lifetime no longer governs
// the receipt. This read must see the same durable evidence as recovery.
func (r *Replay) CommittedEvidence(ctx context.Context, key string) (CommandEvidence, error) {
	readCtx, cancel := settlementContext(ctx)
	defer cancel()
	record, found, err := r.store.InspectCommand(readCtx, key)
	if err != nil {
		return CommandEvidence{}, err
	}
	if !found {
		return CommandEvidence{}, ErrClaimLost
	}
	return record, nil
}

type ReplayRecord struct {
	Key         string
	Fingerprint string
	Payload     []byte
	Settlement  []byte
	Refusal     error
}

func (r ReplayRecord) Settled() bool { return len(r.Payload) != 0 || r.Refusal != nil }

// Only the owner that persisted the intent can interpret and recover it.
type SettlementOwner string

const (
	LocalSettlement    SettlementOwner = "local"
	PlanSettlement     SettlementOwner = "plan"
	WorkflowSettlement SettlementOwner = "workflow"
)

type ReplayClaim struct {
	Key         string
	Fingerprint string
	RunID       identity.RunID
}

type ReplayAdmission func(context.Context) error

func (a ReplayAdmission) check(ctx context.Context) error {
	if a != nil {
		return a(ctx)
	}
	return nil
}

type ReplayStore interface {
	// Publishing staged bytes and recording their receipt share a transaction.
	ContentStore
	CommandReader
	CommandsChanged()
	TrackDispatch(string) func()
	StoreIdentity() StoreIdentity
	Lookup(context.Context, string, string) (ReplayRecord, bool, error)
	PendingExternal(context.Context) ([]ReplayRecord, error)
	Transact(context.Context, func(context.Context) error) error
	// An existing claim never authorizes the business write to run again.
	Claim(context.Context, ReplayClaim, SettlementOwner) (ReplayRecord, bool, error)
	StageSettlement(context.Context, ReplayRecord) error
	Complete(context.Context, ReplayRecord) (ReplayRecord, error)
}

type Replay struct {
	store    ReplayStore
	inFlight *keylock.Set
}

func NewReplay(store ReplayStore) (*Replay, error) {
	if lo.IsNil(store) {
		return nil, errors.New("idempotency: durable store is required")
	}
	return &Replay{store: store, inFlight: keylock.NewSet()}, nil
}

// Serialize holds the scoped command through the observation of its receipt.
// The client's wait deadline must never govern the admitted transaction.
func (r *Replay) Serialize(ctx context.Context, key string, wait time.Duration) (func(), error) {
	release, err := r.inFlight.AcquireFor(ctx, key, wait)
	if errors.Is(err, keylock.ErrBusy) {
		return nil, ErrInProgress
	}
	return release, err
}

func (r *Replay) InvokeRecoverable(ctx context.Context, key, fingerprint string, admit ReplayAdmission, execute func(retained bool) error, refuse func(error) ([]byte, error)) ([]byte, error) {
	record, found, err := r.store.Lookup(ctx, key, fingerprint)
	if err != nil {
		return nil, err
	}
	if found && record.Settled() {
		return settledPayload(record)
	}
	if !found {
		if err := admit.check(ctx); err != nil {
			return nil, err
		}
	}
	workErr := execute(found)
	// The workflow can commit after the caller stops observing it. Only its
	// durable receipt may settle the original invocation.
	readCtx, cancel := settlementContext(ctx)
	defer cancel()
	record, found, err = r.store.Lookup(readCtx, key, fingerprint)
	if err != nil {
		return nil, settlementError(err)
	}
	if found && record.Settled() {
		return settledPayload(record)
	}
	if errors.Is(workErr, ErrOutcomePending) || errors.Is(workErr, ErrInProgress) || errors.Is(workErr, frame.ErrConflict) {
		return nil, workErr
	}
	if found {
		return nil, errors.Join(ErrOutcomePending, workErr)
	}
	if workErr == nil {
		return nil, ErrClaimLost
	}
	payload, _, err := r.commitOutcome(ctx, key, fingerprint, func(context.Context) ([]byte, error) {
		return refuse(workErr)
	})
	return payload, err
}

func (r *Replay) finishRecord(ctx context.Context, record ReplayRecord) ([]byte, error) {
	settled, err := r.persistOutcome(ctx, record)
	if err != nil {
		return nil, err
	}
	return settledPayload(settled)
}

func (r *Replay) persistOutcome(ctx context.Context, record ReplayRecord) (ReplayRecord, error) {
	writeCtx, cancel := settlementContext(ctx)
	defer cancel()
	settled, err := r.store.Complete(writeCtx, record)
	if err != nil {
		return ReplayRecord{}, settlementError(err)
	}
	return settled, nil
}

type Reply[T any] func(ctx context.Context, write func(context.Context) (T, error)) error

func DirectReply[T any](reply *T) Reply[T] {
	return func(ctx context.Context, write func(context.Context) (T, error)) error {
		value, err := write(ctx)
		if err != nil {
			return err
		}
		*reply = value
		return nil
	}
}

type AtomicCompletion struct {
	commit    func(context.Context, func(context.Context) ([]byte, error)) error
	attempted bool
}

func (c *AtomicCompletion) Commit(ctx context.Context, write func(context.Context) ([]byte, error)) error {
	if c.attempted {
		return errors.New("idempotency: atomic completion was already attempted")
	}
	c.attempted = true
	return c.commit(ctx, write)
}

func (c *AtomicCompletion) Attempted() bool { return c.attempted }

var errAtomicResultExists = errors.New("idempotency: another writer committed the outcome")

func (r *Replay) InvokeAtomic(ctx context.Context, key, fingerprint string, admit ReplayAdmission, execute func(*AtomicCompletion) error) ([]byte, error) {
	previous, found, err := r.store.Lookup(ctx, key, fingerprint)
	if err != nil {
		return nil, err
	}
	if found {
		return settledPayload(previous)
	}
	if err := admit.check(ctx); err != nil {
		return nil, err
	}
	var payload []byte
	completion := &AtomicCompletion{commit: func(ctx context.Context, write func(context.Context) ([]byte, error)) error {
		outcome, replayed, err := r.commitOutcome(ctx, key, fingerprint, write)
		if err != nil {
			return err
		}
		payload = outcome
		if replayed {
			return errAtomicResultExists
		}
		return nil
	}}
	err = execute(completion)
	if err != nil && !errors.Is(err, errAtomicResultExists) {
		return nil, err
	}
	if len(payload) == 0 {
		return nil, errors.New("idempotency: atomic command omitted completion")
	}
	return payload, nil
}

func (r *Replay) commitOutcome(ctx context.Context, key, fingerprint string, write func(context.Context) ([]byte, error)) (payload []byte, replayed bool, err error) {
	err = r.store.Transact(ctx, func(tx context.Context) error {
		record, claimed, err := r.store.Claim(tx, ReplayClaim{Key: key, Fingerprint: fingerprint}, LocalSettlement)
		if err != nil {
			return err
		}
		if !claimed {
			replayed = true
			payload, err = settledPayload(record)
			return err
		}
		record.Payload, err = write(tx)
		if err != nil {
			return err
		}
		settled, err := r.store.Complete(tx, record)
		if err != nil {
			return err
		}
		payload, err = settledPayload(settled)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return payload, replayed, nil
}

// A refusal restored from a matching record has a different meaning from
// declining an attempt before its key has been claimed.
type StoredRefusal struct{ Cause error }

func (r *StoredRefusal) Error() string { return r.Cause.Error() }
func (r *StoredRefusal) Unwrap() error { return r.Cause }

func settledPayload(record ReplayRecord) ([]byte, error) {
	if record.Refusal != nil {
		return nil, &StoredRefusal{Cause: record.Refusal}
	}
	if len(record.Payload) == 0 {
		return nil, ErrInProgress
	}
	return bytes.Clone(record.Payload), nil
}

func settlementError(err error) error {
	if errors.Is(err, frame.ErrConflict) || errors.Is(err, ErrClaimLost) || errors.Is(err, ErrOutcomeConflict) {
		return fmt.Errorf("idempotency: persist execution outcome: %w", err)
	}
	return errors.Join(ErrOutcomePending, err)
}
