package operation

import (
	"context"
	json "encoding/json/v2"
	"errors"

	"github.com/google/uuid"
)

type externalPlan struct {
	WriterID uuid.UUID `json:"writerId"`
	Command  []byte    `json:"command"`
}

func (r *Replay) InvokePlannedExternal(
	ctx context.Context,
	key, fingerprint string,
	admit ReplayAdmission,
	writer ExternalWriter,
	prepare func(context.Context) ([]byte, error),
	refuse func(error) ([]byte, error),
) ([]byte, bool, error) {
	release, err := r.inFlight.Acquire(ctx, key)
	if err != nil {
		return nil, false, err
	}
	defer release()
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
		if err := json.Unmarshal(record.Settlement, &plan, json.RejectUnknownMembers(true)); err != nil {
			return nil, false, errors.Join(ErrInProgress, err)
		}
		if payload, err := r.receiveExternal(ctx, writer, plan.WriterID, record); len(payload) != 0 || err != nil {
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
		encoded, err := json.Marshal(plan)
		if err != nil {
			return nil, false, err
		}
		record, err = r.reserveExternal(ctx, key, fingerprint, encoded)
		if err != nil {
			return nil, false, err
		}
	}
	// Absence of a writer admission authorizes the original prepared command.
	// Its input has already been fixed even if the repository changed.
	payload, err := r.executeExternal(ctx, writer, plan.WriterID, record, func() error {
		return writer.Write(ctx, plan.WriterID, plan.Command)
	})
	if err != nil {
		return nil, false, errors.Join(ErrOutcomePending, err)
	}
	return payload, true, nil
}
