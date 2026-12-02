package terminal

import (
	"context"
	"errors"
	"fmt"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

func (r *runs) resumeInterrupts(review *interruptReview) {
	if !review.completed() {
		r.fail(errors.New("interrupt review is incomplete"))
		return
	}
	runID := r.execution.conversation.RunID()
	if err := r.execution.conversation.ValidateInterruptReview(runID, review.decisions.Interrupts()); err != nil {
		failure := fmt.Errorf("resume blocked: %w", err)
		review.ReportSubmissionFailure(failure)
		r.fail(failure)
		return
	}
	replayGuard, err := r.replayPolicy.NewGuard()
	if err != nil {
		failure := fmt.Errorf("resume blocked: %w", err)
		review.ReportSubmissionFailure(failure)
		r.fail(failure)
		return
	}
	pending := workbench.PendingResume{
		CommandID: mutation.NewCommandID(), RunID: runID,
		Decisions: review.decisions.Clone(), Replay: replayGuard,
	}
	if err := r.workbench.StagePendingResume(r.session.current.ID, pending); err != nil {
		failure := fmt.Errorf("resume blocked: save interrupt decisions: %w", err)
		review.ReportSubmissionFailure(failure)
		r.link.message(failure.Error())
		r.status.note("resume blocked · review preserved")
		if reopenErr := r.prompts.reopenCompletedInterruptReview(review); reopenErr != nil {
			r.fail(errors.Join(failure, reopenErr))
		}
		return
	}
	r.deliverInterruptResume(review, pending)
}

func (r *runs) deliverInterruptResume(review *interruptReview, pending workbench.PendingResume) {
	sessionID := r.session.current.ID
	r.status.active("resuming")
	r.followOpening(sessionID, func(ctx context.Context) (runworkflow.Opening, error) {
		opened, err := runworkflow.OpenPendingResume(ctx, r.runtime, r.workbench, pending, r.replayPolicy)
		if err != nil {
			return runworkflow.Opening{}, &resumeRunCallError{err: err}
		}
		return opened, nil
	}, streamOpeningObserver{
		accepted: func(opened runworkflow.Opening) streamOpeningDisposition {
			r.prompts.release()
			r.settleAcknowledgedResume(pending.CommandID)
			if r.execution.conversation.RunID() != opened.RunID() {
				r.followRecoveredSession()
				return rejectOpenedStream
			}
			return followOpenedStream
		},
		rejected: func(failure error) error {
			if errors.Is(failure, conversation.ErrOpeningRetired) {
				r.prompts.release()
				r.settleAcknowledgedResume(pending.CommandID)
				return failure
			}
			if mutation.OutcomeUnknown(failure) {
				r.report(workbenchResumeOutbox, pendingInputIssue(pending.CommandID, failure))
				return failure
			}
			return r.restoreRejectedInterruptReview(review, pending, failure)
		},
	})
}

func (r *runs) settleAcknowledgedResume(commandID authoring.CommandID) {
	if err := r.retireAcknowledgedResume(commandID); err != nil {
		r.report(workbenchResumeOutbox, err)
		r.link.message("could not settle acknowledged interrupt decisions: " + err.Error())
		r.retryAuthoringSettlement(
			resumeSettlementOperation,
			func() error { return r.retireAcknowledgedResume(commandID) },
			func() { r.report(workbenchResumeOutbox, nil) },
		)
		return
	}
	r.report(workbenchResumeOutbox, nil)
}

func (r *runs) retireAcknowledgedResume(commandID authoring.CommandID) error {
	if _, ok := r.workbench.PendingResume(r.session.current.ID); !ok {
		return nil
	}
	return r.workbench.RetirePendingResume(r.session.current.ID, commandID)
}

func (r *runs) restoreRejectedInterruptReview(review *interruptReview, pending workbench.PendingResume, failure error) error {
	callFailure, refused := errors.AsType[*resumeRunCallError](failure)
	if !refused || r.prompts.review != review ||
		r.execution.conversation.Phase() != conversation.Waiting || r.execution.conversation.RunID() != pending.RunID {
		return failure
	}
	if err := r.workbench.RetirePendingResume(r.session.current.ID, pending.CommandID); err != nil {
		return errors.Join(failure, fmt.Errorf("release refused interrupt decisions: %w", err))
	}
	if r.session.freshness == sessionStale {
		r.status.note("resume refused · refreshing session")
		r.sessions.refreshInvalidatedSession(refreshAfterChange)
		return nil
	}
	r.status.note("resume refused · review preserved")
	review.ReportSubmissionFailure(fmt.Errorf("resume refused: %w", callFailure.err))
	if err := r.prompts.reopenCompletedInterruptReview(review); err != nil {
		return errors.Join(failure, err)
	}
	return nil
}

func (r *runs) abortRun(reason string) {
	if runID := r.execution.conversation.RunID(); runID != "" {
		r.cancelRuntime(conversation.CancelRun{RunID: runID, Reason: reason})
	}
}

func (r *runs) openInterrupts(interrupts []conversation.Interrupt) {
	if pending, ok := r.workbench.PendingResume(r.session.current.ID); ok &&
		pending.RunID == r.execution.conversation.RunID() && conversation.InterruptsEqual(pending.Decisions.Interrupts(), interrupts) {
		return
	}
	if r.prompts.open(interrupts) {
		r.link.raiseAttention(interruptAttention(interrupts))
	}
}
