package operation

import (
	"context"
	json "encoding/json/v2"
	"errors"

	"github.com/google/uuid"
)

type externalPlan struct {
	WriterID uuid.UUID `json:"writerId"`
	Command  []byte    `json:"command,omitzero"`
}

type ProjectReceipt func(context.Context, []byte) error

func (record ReplayRecord) externalPlan() (externalPlan, error) {
	var plan externalPlan
	if err := json.Unmarshal(record.Settlement, &plan, json.RejectUnknownMembers(true)); err != nil {
		return plan, err
	}
	return plan, nil
}

// The writer has joined all operations from the previous process. Read
// only its original receipts. A missing answer can never start a write.
func (r *Replay) RecoverExternal(ctx context.Context, receipts ExternalReceipts, project ProjectReceipt) error {
	pending, err := r.store.PendingExternal(ctx)
	if err != nil {
		return err
	}
	for _, record := range pending {
		plan, err := record.externalPlan()
		if err != nil {
			return err
		}
		if plan.WriterID == uuid.Nil {
			continue
		}
		var apply ProjectReceipt
		if plan.Command != nil {
			apply = project
		}
		if _, err := r.receiveExternal(ctx, receipts, plan.WriterID, record, apply); err != nil && !errors.Is(err, ErrInProgress) {
			return err
		}
	}
	return nil
}

func (r *Replay) InvokePlannedExternal(
	ctx context.Context,
	key, fingerprint string,
	admit ReplayAdmission,
	dispatch Dispatch,
	writer ExternalWriter,
	project ProjectReceipt,
	prepare func(context.Context) ([]byte, error),
	refuse func(error) ([]byte, error),
) ([]byte, bool, error) {
	record, found, err := r.store.Lookup(ctx, key, fingerprint)
	if err != nil {
		return nil, false, err
	}
	var plan externalPlan
	if found {
		if record.Settled() {
			payload, err := settledPayload(record)
			return payload, false, err
		}
		plan, err = record.externalPlan()
		if err != nil {
			return nil, false, err
		}
		if plan.WriterID == uuid.Nil || len(plan.Command) == 0 {
			return nil, false, ErrOutcomeConflict
		}
		if payload, err := r.receiveExternal(ctx, writer, plan.WriterID, record, project); len(payload) != 0 || err != nil {
			return payload, false, err
		}
	}
	if err := admit.check(ctx); err != nil {
		return nil, false, err
	}
	if !found {
		command, err := prepare(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil, false, err
			}
			payload, _, err := r.commitOutcome(ctx, key, fingerprint, func(context.Context) ([]byte, error) {
				return refuse(err)
			})
			return payload, false, err
		}
		id, err := uuid.NewRandom()
		if err != nil {
			return nil, false, err
		}
		plan = externalPlan{WriterID: id, Command: command}
		record, err = r.reserveExternal(ctx, key, fingerprint, plan)
		if err != nil {
			return nil, false, err
		}
	}
	// Absence of a writer admission authorizes the original prepared command.
	// Its input has already been fixed even if the repository changed.
	work := dispatch()
	payload, err := r.executeExternal(work, writer, plan.WriterID, record, project, func() error {
		return writer.Write(work, plan.WriterID, plan.Command)
	})
	if err != nil {
		return nil, false, errors.Join(ErrOutcomePending, err)
	}
	return payload, true, nil
}
