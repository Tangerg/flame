package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/retry"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type steerRuntime interface {
	runAcceptanceReader
	SteerRun(context.Context, authoring.SteerRun) (protocol.SteerRunResponse, error)
}

var ErrSteerReplayUnavailable = errors.New("steer replay guarantee is unavailable")

func StageSteer(
	store *workbench.Store,
	sessionID string,
	request authoring.SteerRun,
	sourceDraft authoring.Message,
	policy mutation.ReplayPolicy,
	input *workbench.PreparedInput,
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

func (r SteerResult) withAcceptance(receipt protocol.RunAcceptance) (SteerResult, error) {
	command := r.Pending.Command()
	if receipt.SessionID != r.Pending.SessionID() || receipt.RunID != command.RunID || receipt.SegmentID != command.SegmentID {
		return r, fmt.Errorf("%w: steer acceptance does not match the submitted session, run and segment", authoring.ErrCommandOutcomeUnknown)
	}
	if err := protocol.ValidateItemID(receipt.UserItemID); err != nil {
		return r, fmt.Errorf("%w: steer acceptance: %w", authoring.ErrCommandOutcomeUnknown, err)
	}
	switch receipt.Type {
	case protocol.RunAcceptanceAccepted:
		r.settlement = steerAccepted
	case protocol.RunAcceptanceRetired:
		r.settlement = steerRetired
	default:
		return r, fmt.Errorf("%w: unknown steer acceptance type %q", authoring.ErrCommandOutcomeUnknown, receipt.Type)
	}
	r.userItemID = receipt.UserItemID
	return r, nil
}

func DeliverSteer(
	ctx context.Context,
	runtime steerRuntime,
	store *workbench.Store,
	pending workbench.PendingSteer,
	policy mutation.ReplayPolicy,
	backoff retry.Backoff,
) (SteerResult, error) {
	result := SteerResult{Pending: pending}
	if store == nil {
		return result, workbench.ErrUnavailable
	}
	if runtime == nil {
		return result, errors.New("steer runtime is unavailable")
	}
	guard := pending.Replay()
	lookup := func() (protocol.RunAcceptance, error) {
		return readRunAcceptance(ctx, runtime, protocol.RunCommandSteer, pending.CommandID(), guard, policy)
	}
	acceptance, err := lookup()
	if err != nil {
		return result, err
	}
	if acceptance.Type != protocol.RunAcceptanceNotRecorded {
		return result.withAcceptance(acceptance)
	}
	admit := mutation.ReplayAdmission(policy, guard)
	if err := admit(); err != nil {
		return result, err
	}
	command, err := pending.ReplayCommand()
	if err != nil {
		return result, err
	}
	receipt, err := mutation.ConfirmAdmitted(ctx, backoff, admit, func(ctx context.Context) (protocol.SteerRunResponse, error) {
		if err := store.DispatchReady(); err != nil {
			return protocol.SteerRunResponse{}, err
		}
		return runtime.SteerRun(ctx, command)
	})
	if err == nil {
		result.settlement, result.userItemID = steerAccepted, receipt.UserItemID
		return result, nil
	}
	invalidReceipt := errors.Is(err, conversation.ErrSteerReceiptUnavailable) || errors.Is(err, protocol.ErrInvalidResponse)
	if invalidReceipt || errors.Is(err, authoring.ErrCommandOutcomeUnknown) || errors.Is(err, mutation.ErrReplayGuaranteeUnavailable) {
		acceptance, lookupErr := lookup()
		if lookupErr != nil {
			return result, errors.Join(err, lookupErr)
		}
		if acceptance.Type != protocol.RunAcceptanceNotRecorded {
			return result.withAcceptance(acceptance)
		}
	}
	if invalidReceipt || mutation.OutcomeUnknown(err) {
		return result, fmt.Errorf("%w: %w", authoring.ErrCommandOutcomeUnknown, err)
	}
	result.settlement = steerRefused
	return result, err
}

type SteerRecovery struct {
	accepted SteerResult
	refusal  error
}

func (r SteerRecovery) Accepted() (SteerResult, bool) {
	return r.accepted, r.accepted.Outcome() == mutation.Confirmed
}

func (r SteerRecovery) Refusal() error { return r.refusal }

func RecoverSteer(
	ctx context.Context,
	runtime steerRuntime,
	store *workbench.Store,
	sessionID string,
	policy mutation.ReplayPolicy,
	backoff retry.Backoff,
) (SteerRecovery, error) {
	pending, exists := store.PendingSteer(sessionID)
	if !exists {
		return SteerRecovery{}, nil
	}
	result, err := DeliverSteer(ctx, runtime, store, pending, policy, backoff)
	switch result.Outcome() {
	case mutation.Confirmed:
		return SteerRecovery{accepted: result}, store.AcknowledgePendingSteer(sessionID, pending.CommandID())
	case mutation.Rejected:
		draft, _ := store.Draft(sessionID)
		if _, rejectErr := store.RejectPendingSteer(sessionID, pending.CommandID(), draft); rejectErr != nil {
			return SteerRecovery{}, errors.Join(err, rejectErr)
		}
		return SteerRecovery{refusal: err}, nil
	case mutation.Unknown:
		if errors.Is(err, authoring.ErrCommandInputUnavailable) || errors.Is(err, mutation.ErrReplayGuaranteeUnavailable) {
			err = errors.Join(ErrSteerReplayUnavailable, err)
		}
		return SteerRecovery{}, err
	default:
		return SteerRecovery{}, errors.New("steer settlement returned an invalid outcome")
	}
}
