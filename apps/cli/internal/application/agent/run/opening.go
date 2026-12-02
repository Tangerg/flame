package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type Opening struct {
	segment conversation.SegmentStream
}

func (o Opening) RunID() string { return o.segment.RunID }

func (o Opening) Stream() (conversation.SegmentStream, bool) {
	return o.segment, o.segment.Events != nil
}

type OpeningSource interface {
	runAcceptanceReader
	StartRun(context.Context, authoring.StartRun) (conversation.SegmentStream, error)
	ResumeRun(context.Context, conversation.ResumeRun) (conversation.SegmentStream, error)
}

func OpenPendingStart(ctx context.Context, source OpeningSource, store *workbench.Store, pending workbench.PendingRun, policy mutation.ReplayPolicy) (Opening, error) {
	if store == nil {
		return Opening{}, workbench.ErrUnavailable
	}
	if pending.Dispatch == nil {
		return Opening{}, fmt.Errorf("queued prompt %q has no dispatch", pending.EntryID)
	}
	return openStartCommand(ctx, source, pending.Command.RunStartParameters, pending.Dispatch.Replay, policy, dispatchPending(store, func(ctx context.Context) (conversation.SegmentStream, error) {
		command, err := pending.ReplayCommand()
		if err != nil {
			return conversation.SegmentStream{}, err
		}
		return source.StartRun(ctx, command)
	}))
}

// RecoverPendingStart only observes the original command, including after its replay window.
func RecoverPendingStart(ctx context.Context, source OpeningSource, pending workbench.PendingRun, policy mutation.ReplayPolicy) (Opening, error) {
	if pending.Dispatch == nil {
		return Opening{}, fmt.Errorf("queued prompt %q has no dispatch", pending.EntryID)
	}
	return openStartCommand(ctx, source, pending.Command.RunStartParameters, pending.Dispatch.Replay, policy, nil)
}

func RecoverPendingResume(ctx context.Context, source OpeningSource, pending workbench.PendingResume, policy mutation.ReplayPolicy) (Opening, error) {
	return openResumeCommand(ctx, source, pending.CommandID, pending.RunID, pending.Replay, policy, nil)
}

func dispatchPending(store *workbench.Store, send func(context.Context) (conversation.SegmentStream, error)) func(context.Context) (conversation.SegmentStream, error) {
	return func(ctx context.Context) (conversation.SegmentStream, error) {
		if err := store.DispatchReady(); err != nil {
			return conversation.SegmentStream{}, err
		}
		return send(ctx)
	}
}

func openStartCommand(ctx context.Context, source OpeningSource, command authoring.RunStartParameters, guard authoring.ReplayGuard, policy mutation.ReplayPolicy, dispatch func(context.Context) (conversation.SegmentStream, error)) (Opening, error) {
	return openCommand(ctx, source, protocol.RunCommandStart, command.CommandID, guard, policy, func(receipt protocol.RunAcceptance) error {
		if receipt.SessionID != command.SessionID || !command.MatchesRunID(receipt.RunID) || receipt.UserItemID == "" {
			return fmt.Errorf("start receipt does not match the submitted session and opening input")
		}
		return nil
	}, dispatch, conversation.SegmentStream.ValidateStart)
}

func OpenPendingResume(ctx context.Context, source OpeningSource, store *workbench.Store, pending workbench.PendingResume, policy mutation.ReplayPolicy) (Opening, error) {
	if store == nil {
		return Opening{}, workbench.ErrUnavailable
	}
	return openResumeCommand(ctx, source, pending.CommandID, pending.RunID, pending.Replay, policy, dispatchPending(store, func(ctx context.Context) (conversation.SegmentStream, error) {
		return source.ResumeRun(ctx, pending.Command())
	}))
}

func openResumeCommand(ctx context.Context, source OpeningSource, commandID authoring.CommandID, runID string, guard authoring.ReplayGuard, policy mutation.ReplayPolicy, dispatch func(context.Context) (conversation.SegmentStream, error)) (Opening, error) {
	return openCommand(ctx, source, protocol.RunCommandResume, commandID, guard, policy, func(receipt protocol.RunAcceptance) error {
		if receipt.RunID != runID || receipt.UserItemID != "" {
			return fmt.Errorf("resume receipt does not match the submitted interrupt decisions")
		}
		return nil
	}, dispatch, func(stream conversation.SegmentStream) error {
		return stream.ValidateResume(runID)
	})
}

func openCommand(
	ctx context.Context,
	source OpeningSource,
	operation protocol.RunCommandOperation,
	key authoring.CommandID,
	guard authoring.ReplayGuard,
	policy mutation.ReplayPolicy,
	corresponds func(protocol.RunAcceptance) error,
	dispatch func(context.Context) (conversation.SegmentStream, error),
	validate func(conversation.SegmentStream) error,
) (Opening, error) {
	lookup := func() (protocol.RunAcceptance, error) {
		return readRunAcceptance(ctx, source, operation, key, guard, policy)
	}
	if dispatch == nil {
		receipt, err := lookup()
		if err != nil {
			return Opening{}, err
		}
		if receipt.Type == protocol.RunAcceptanceNotRecorded {
			return Opening{}, fmt.Errorf("%w: Runtime has not recorded the original %s", authoring.ErrCommandOutcomeUnknown, operation)
		}
		return recordedOpening(receipt, corresponds)
	}
	if err := policy.Admit(guard); err != nil {
		return Opening{}, err
	}

	observationCtx, release := context.WithCancel(ctx)
	stream, err := dispatch(observationCtx)
	if err == nil {
		err = validate(stream)
		if err == nil {
			return Opening{segment: releaseWhenDone(stream, release)}, nil
		}
		err = errors.Join(conversation.ErrInvalidOpeningObservation, err)
	}
	release()
	if !mutation.AcknowledgementUncertain(err) && !errors.Is(err, conversation.ErrInvalidOpeningObservation) && !errors.Is(err, protocol.ErrInvalidResponse) {
		return Opening{}, err
	}
	// Losing the stream or its acknowledgement can only be resolved by the original receipt.
	receipt, lookupErr := lookup()
	if lookupErr != nil {
		return Opening{}, errors.Join(lookupErr, err)
	}
	if receipt.Type == protocol.RunAcceptanceNotRecorded {
		return Opening{}, fmt.Errorf("%w: original %s command %s: %w", authoring.ErrCommandOutcomeUnknown, operation, key, err)
	}
	return recordedOpening(receipt, corresponds)
}

func recordedOpening(receipt protocol.RunAcceptance, corresponds func(protocol.RunAcceptance) error) (Opening, error) {
	if err := corresponds(receipt); err != nil {
		return Opening{}, fmt.Errorf("%w: %w", authoring.ErrCommandOutcomeUnknown, err)
	}
	switch receipt.Type {
	case protocol.RunAcceptanceAccepted:
		if err := errors.Join(protocol.ValidateRunID(receipt.RunID), protocol.ValidateSegmentID(receipt.SegmentID)); err != nil {
			return Opening{}, errors.Join(authoring.ErrCommandOutcomeUnknown, err)
		}
		if receipt.UserItemID != "" {
			if err := protocol.ValidateItemID(receipt.UserItemID); err != nil {
				return Opening{}, errors.Join(authoring.ErrCommandOutcomeUnknown, err)
			}
		}
		return Opening{segment: conversation.SegmentStream{RunID: receipt.RunID, SegmentID: receipt.SegmentID, UserItemID: receipt.UserItemID}}, nil
	case protocol.RunAcceptanceRetired:
		return Opening{}, conversation.ErrOpeningRetired
	default:
		return Opening{}, fmt.Errorf("%w: unknown run acceptance type %q", authoring.ErrCommandOutcomeUnknown, receipt.Type)
	}
}
