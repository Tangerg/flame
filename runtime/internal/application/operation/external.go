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

// ExternalWriter carries out a plan in a process that can outlive this one. An
// ID names one plan, which takes effect once however often it is written.
type ExternalWriter interface {
	// ErrInProgress says that the plan was admitted and has not ended. Any
	// other error says that it was never admitted, so nothing happened.
	Write(ctx context.Context, id uuid.UUID, plan []byte) ([]byte, error)
	RetireReceipt(uuid.UUID) error
}

type External struct {
	Writer ExternalWriter
	Refuse func(error) ([]byte, error)
	// Project commits what the receipt changed together with it, and Changed
	// follows if there was anything.
	Project func(context.Context, []byte) (bool, error)
	Changed func()
}

// CommitPlan accepts the complete plan of a command and carries it out.
type CommitPlan func(context.Context, []byte) error

// The reservation owns the plan, so whoever finds it can still carry it out.
type plannedWrite struct {
	ID   uuid.UUID `json:"id"`
	Plan []byte    `json:"plan"`
}

func (r *Replay) InvokeExternal(ctx context.Context, key, fingerprint string, admit ReplayAdmission, dispatch Dispatch, external External, prepare func(CommitPlan) error) ([]byte, error) {
	record, found, err := r.store.Lookup(ctx, key, fingerprint)
	if err != nil {
		return nil, err
	}
	if found {
		if record.Settled() {
			return settledPayload(record)
		}
		return r.carryOut(dispatch(), external, record)
	}
	if err := admit.check(ctx); err != nil {
		return nil, err
	}
	var payload []byte
	accepted := false
	err = prepare(func(ctx context.Context, plan []byte) error {
		id, err := uuid.NewRandom()
		if err != nil {
			return err
		}
		settlement, err := json.Marshal(plannedWrite{ID: id, Plan: plan})
		if err != nil {
			return err
		}
		record, err := r.reserve(ctx, key, fingerprint, PlanSettlement, settlement)
		if err != nil {
			return err
		}
		accepted = true
		payload, err = r.carryOut(dispatch(), external, record)
		return err
	})
	if accepted || err != nil && ctx.Err() != nil {
		return payload, err
	}
	if err == nil {
		return nil, ErrClaimLost
	}
	payload, _, err = r.commitOutcome(ctx, key, fingerprint, func(context.Context) ([]byte, error) { return external.Refuse(err) })
	return payload, err
}

func (r *Replay) carryOut(ctx context.Context, external External, record ReplayRecord) ([]byte, error) {
	var write plannedWrite
	if err := json.Unmarshal(record.Settlement, &write, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	payload, err := external.Writer.Write(ctx, write.ID, write.Plan)
	if errors.Is(err, ErrInProgress) {
		return nil, err
	}
	if err != nil {
		if payload, err = external.Refuse(err); err != nil {
			return nil, err
		}
	}
	record.Payload = payload
	settling, cancel := settlementContext(ctx)
	defer cancel()
	changed := false
	if err := r.store.Transact(settling, func(ctx context.Context) (err error) {
		if changed, err = external.Project(ctx, payload); err != nil {
			return err
		}
		_, err = r.store.Complete(ctx, record)
		return err
	}); err != nil {
		return nil, errors.Join(ErrOutcomePending, err)
	}
	if changed {
		external.Changed()
	}
	if err := external.Writer.RetireReceipt(write.ID); err != nil {
		slog.ErrorContext(ctx, "retire projected external receipt", "error", err)
	}
	return payload, nil
}

// InvokeOnce runs an effect that nothing but this process can report. A record
// that outlives its process is therefore lost, and never permits a second run.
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
	record, err = r.reserve(ctx, key, fingerprint, ProcessSettlement, nil)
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

func (r *Replay) reserve(ctx context.Context, key, fingerprint string, owner SettlementOwner, settlement []byte) (ReplayRecord, error) {
	record, claimed, err := r.store.Claim(ctx, ReplayClaim{Key: key, Fingerprint: fingerprint}, owner, settlement)
	if err == nil && !claimed {
		err = ErrInProgress
	}
	return record, err
}

// Recover ends the commands that a stopped Runtime had accepted.
func (r *Replay) Recover(ctx context.Context, external External, lost []byte) error {
	planned, err := r.store.Pending(ctx, PlanSettlement)
	if err != nil {
		return err
	}
	for _, record := range planned {
		if _, err := r.carryOut(ctx, external, record); err != nil && !errors.Is(err, ErrInProgress) {
			return err
		}
	}
	unanswered, err := r.store.Pending(ctx, ProcessSettlement)
	if err != nil {
		return err
	}
	for _, record := range unanswered {
		record.Payload = lost
		if _, err := r.finishRecord(ctx, record); err != nil {
			return err
		}
	}
	return nil
}
