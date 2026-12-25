package run

import (
	"context"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type steerRuntime interface {
	commandLedger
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

// AcceptedSteer names the message that the Run is going to read.
type AcceptedSteer struct {
	UserItemID string
	// Retired reports that the Run has been removed since.
	Retired bool
}

func DeliverSteer(
	ctx context.Context,
	runtime steerRuntime,
	store *workbench.Store,
	pending workbench.PendingSteer,
	policy mutation.ReplayPolicy,
) (AcceptedSteer, error) {
	if store == nil {
		return AcceptedSteer{}, workbench.ErrUnavailable
	}
	intent := command{method: "runs.steer", key: pending.CommandID(), guard: pending.Replay()}
	receipt, err := intent.deliver(ctx, runtime, policy, func(ctx context.Context) (admission, error) {
		request, err := store.ReplaySteer(pending.SessionID(), pending.CommandID())
		if err != nil {
			return admission{}, err
		}
		delivery, err := runtime.SteerRun(ctx, request)
		return admission{sessionID: request.SessionID, rootID: delivery.RootRunID, itemID: delivery.UserItemID}, err
	})
	if err != nil {
		return AcceptedSteer{}, err
	}
	if receipt.sessionID != pending.SessionID() || receipt.rootID != pending.Target().RunID {
		return AcceptedSteer{}, fmt.Errorf("%w: steer acceptance does not match the submitted session and root run", authoring.ErrCommandOutcomeUnknown)
	}
	if err := protocol.ValidateItemID(receipt.itemID); err != nil {
		return AcceptedSteer{}, fmt.Errorf("%w: steer acceptance: %w", authoring.ErrCommandOutcomeUnknown, err)
	}
	return AcceptedSteer{UserItemID: receipt.itemID, Retired: receipt.retired}, nil
}
