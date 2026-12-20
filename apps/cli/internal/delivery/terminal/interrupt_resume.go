package terminal

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (review *interruptReview) pending(source *conversation.Conversation, runID string, policy mutation.ReplayPolicy) (workbench.PendingResume, error) {
	if !review.completed() {
		return workbench.PendingResume{}, errors.New("interrupt review is incomplete")
	}
	if err := source.ValidateInterruptReview(runID, review.decisions.Interrupts()); err != nil {
		return workbench.PendingResume{}, fmt.Errorf("resume blocked: %w", err)
	}
	guard, err := policy.NewGuard()
	if err != nil {
		return workbench.PendingResume{}, fmt.Errorf("resume blocked: %w", err)
	}
	return workbench.PendingResume{
		CommandID: mutation.NewCommandID(), RunID: runID,
		Decisions: review.decisions.Clone(), Replay: guard,
	}, nil
}

func (r *runs) resumeInterrupts(review *interruptReview) {
	pending, err := review.pending(r.conversation(), r.conversation().RunID(), r.replayPolicy)
	if err != nil {
		review.ReportSubmissionFailure(err)
		r.fail(err)
		return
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
	r.transcript().Follow()
	r.prompts.restoreDraftFocus()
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
			if r.execution.conversation.RunID() != opened.RootRunID {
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
	r.prompts.restoreDraftFocus()
	if runID := r.execution.conversation.RunID(); runID != "" {
		r.cancelRuntime(conversation.CancelRun{SessionKey: r.session.current.Key(), RunID: runID, Reason: reason})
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

func (a *app) previewApproval(prompts *interruptPrompts, answer conversation.ApprovalAnswer, accept func(*protocol.ApprovalPreview)) {
	approval := prompts.approval
	form := prompts.approvalPane.form
	if !a.tasks.sessionFence(approvalPreviewOperation, func(ctx context.Context) (*protocol.ApprovalPreview, error) {
		return a.runtime.PreviewApproval(ctx, *approval, answer)
	}, func(preview *protocol.ApprovalPreview, err error) {
		if err != nil {
			prompts.run.message("approval preview: " + err.Error())
			return
		}
		if prompts.approval != approval || prompts.approvalPane.form != form {
			return
		}
		if len(preview.Conflicts) > 0 {
			prompts.run.message("conflicting approval rules: " + strings.Join(preview.Conflicts, ", "))
			return
		}
		proposal := preview.Proposal
		content := fmt.Sprintf("%s · %s\nTarget: %s\nRisk: %s · %s\nArguments:\n%s",
			preview.Decision, proposal.Tool.Name, proposal.TargetLabel, proposal.Risk.Level, approvalReasons(proposal.Risk.Reasons), proposal.Arguments)
		if preview.Rule != nil {
			rule, err := json.Marshal(preview.Rule, json.Deterministic(true))
			if err != nil {
				prompts.run.message(err.Error())
				return
			}
			content += "\nRemembered rule:\n" + string(rule)
		}
		a.confirm.ask("Approval preview", "Apply this decision and its effects?", "Confirm", content, func() { accept(preview) })
	}) {
		prompts.run.message(approvalPreviewOperation.busy().Error())
	}
}
