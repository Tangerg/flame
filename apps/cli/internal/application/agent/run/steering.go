package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type steerRuntime interface {
	commandReader
	SteerRun(context.Context, authoring.SteerRun) (protocol.Delivery, error)
}

func StageSteer(
	store *workbench.Store,
	sessionID string,
	request authoring.SteerDraft,
	sourceDraft authoring.Message,
	policy mutation.ReplayPolicy,
	input *workbench.PreparedAttachments,
) (workbench.PendingSteer, error) {
	if store == nil {
		return workbench.PendingSteer{}, workbench.ErrUnavailable
	}
	stagedAt := policy.Now()
	guard, err := policy.NewGuardAt(stagedAt)
	if err != nil {
		return workbench.PendingSteer{}, err
	}
	pending, err := workbench.NewPendingSteer(sessionID, request, stagedAt, guard)
	if err != nil {
		return workbench.PendingSteer{}, err
	}
	staged, err := store.StagePendingSteer(pending, sourceDraft, input)
	if err != nil {
		return workbench.PendingSteer{}, fmt.Errorf("stage steer command: %w", err)
	}
	return staged, nil
}

type steerSettlement uint8

const (
	steerUnknown steerSettlement = iota
	steerRefused
	steerAccepted
	steerRetired
)

type SteerResult struct {
	Pending    workbench.PendingSteer
	settlement steerSettlement
	userItemID string
}

func (r SteerResult) Outcome() mutation.Outcome {
	switch r.settlement {
	case steerRefused:
		return mutation.Rejected
	case steerAccepted, steerRetired:
		return mutation.Confirmed
	default:
		return mutation.Unknown
	}
}

func (r SteerResult) UserItemID() string { return r.userItemID }

func (r SteerResult) Retired() bool { return r.settlement == steerRetired }

func (r SteerResult) withAcceptance(receipt admission) (SteerResult, error) {
	target := r.Pending.Target()
	if receipt.sessionID != r.Pending.SessionID() || receipt.rootID != target.RunID {
		return r, fmt.Errorf("%w: steer acceptance does not match the submitted session and root run", authoring.ErrCommandOutcomeUnknown)
	}
	if err := protocol.ValidateItemID(receipt.itemID); err != nil {
		return r, fmt.Errorf("%w: steer acceptance: %w", authoring.ErrCommandOutcomeUnknown, err)
	}
	r.settlement = steerAccepted
	if receipt.retired {
		r.settlement = steerRetired
	}
	r.userItemID = receipt.itemID
	return r, nil
}

func DeliverSteer(
	ctx context.Context,
	runtime steerRuntime,
	store *workbench.Store,
	pending workbench.PendingSteer,
	policy mutation.ReplayPolicy,
) (SteerResult, error) {
	result := SteerResult{Pending: pending}
	if store == nil {
		return result, workbench.ErrUnavailable
	}
	if runtime == nil {
		return result, errors.New("steer runtime is unavailable")
	}
	guard := pending.Replay()
	receipt, err := admit(ctx, runtime, "runs.steer", pending.CommandID(), guard, policy, func(ctx context.Context) (admission, error) {
		command, err := store.ReplaySteer(pending.SessionID(), pending.CommandID())
		if err != nil {
			return admission{}, err
		}
		delivery, err := runtime.SteerRun(ctx, command)
		return admission{sessionID: command.SessionID, rootID: delivery.RootRunID, itemID: delivery.UserItemID}, err
	})
	if err != nil {
		if !mutation.OutcomeUnknown(err) {
			result.settlement = steerRefused
		}
		return result, err
	}
	return result.withAcceptance(receipt)
}

func RecoverSteer(
	ctx context.Context,
	runtime steerRuntime,
	store *workbench.Store,
	sessionID string,
	policy mutation.ReplayPolicy,
) (SteerResult, error) {
	pending, exists := store.PendingSteer(sessionID)
	if !exists {
		return SteerResult{}, nil
	}
	result := SteerResult{Pending: pending}
	receipt, err := readAdmission(ctx, runtime, "runs.steer", pending.CommandID(), pending.Replay(), policy)
	if err != nil {
		return result, err
	}
	result, err = result.withAcceptance(receipt)
	if err != nil {
		return SteerResult{}, err
	}
	return result, store.AcknowledgePendingSteer(sessionID, pending.CommandID())
}
