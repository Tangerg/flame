package terminal

import (
	"context"
	"errors"
	"fmt"
	"strings"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
)

// answers are the decisions of a review that the Run still waits for.
func (review *interruptReview) answers(source conversation.View) (conversation.InterruptDecisions, error) {
	if !review.completed() {
		return nil, errors.New("interrupt review is incomplete")
	}
	current, _ := source.ActiveRun()
	if current.ID != review.decisions[0].Interrupt.Target().RootRunID || current.Status != protocol.RunStatusWaiting || !conversation.InterruptsEqual(source.Interrupts, review.decisions.Interrupts()) {
		return nil, errors.New("resume blocked: interrupt review no longer matches the waiting root")
	}
	return review.decisions, nil
}

func (r *runs) resumeInterrupts(review *interruptReview) {
	id, command := r.session.Info.ID, r.runtime.NewCommand()
	decisions, err := review.answers(r.session.View)
	if err == nil {
		err = r.workbench.StageAnswers(id, command, decisions)
	}
	if err != nil {
		r.reopenReview(review, "Not sent: "+err.Error())
		return
	}
	r.transcript().Follow()
	r.prompts.restoreDraftFocus()
	r.transcript().showAnswered()
	r.status.active(statusWorking)
	finish := func(_ runworkflow.Admission, failure error) {
		r.settleAnswers(command.ID)
		if failure == nil {
			// Keep the completed review until the watch closes its requests.
			return
		}
		reason := "Not sent: "
		if errors.Is(failure, mutation.ErrOutcomeUnknown) {
			reason = "It is not known whether they arrived: "
		}
		r.reopenReview(review, reason+failure.Error())
	}
	if !r.tasks.session(answerRunOperation, func(ctx context.Context) (runworkflow.Admission, error) {
		return runworkflow.Answer(ctx, r.runtime, command, decisions)
	}, finish) {
		finish(runworkflow.Admission{}, answerRunOperation.busy())
	}
	r.syncAnimation()
}

// Closed requests cannot take these answers again. Stop waiting for the
// old reply without assuming who resolved them.
func (r *runs) retireClosedAnswers(requests []conversation.Interrupt) {
	if !r.tasks.operations.Active(answerRunOperation) {
		return
	}
	pending, sent := r.workbench.PendingAnswers(r.session.Info.ID)
	if !sent {
		return
	}
	if _, current := pending.Decisions(requests); current {
		return
	}
	r.tasks.operations.Cancel(answerRunOperation)
	r.settleAnswers(pending.ID)
}

// reopenReview returns answers that did not reach the Run to the user. The
// requests may have closed meanwhile, which only the Runtime can tell.
func (r *runs) reopenReview(review *interruptReview, reason string) {
	review.submissionFailure = reason
	r.prompts.adopt(review)
	r.transcript().showAwaitedDecisions(r.session.Interrupts)
	r.status.note(statusWaitingForAnswers)
	r.syncAnimation()
	if err := r.prompts.reopenCompletedInterruptReview(review); err != nil {
		r.fail(err)
		return
	}
}

func (r *runs) settleAnswers(id mutation.CommandID) {
	retire := func() error { return r.workbench.RetireAnswers(r.session.Info.ID, id) }
	err := retire()
	r.report(workbenchResumeOutbox, err)
	if err != nil {
		r.retryAuthoringSettlement(resumeSettlementOperation, retire, func() { r.report(workbenchResumeOutbox, nil) })
	}
}

func (r *runs) abortRun(reason string) {
	r.prompts.restoreDraftFocus()
	if runID := r.session.runID(); runID != "" {
		r.cancelRuntime(r.session.CancelRequest(runID, reason))
	}
}

// awaitAnswers asks for what the Run waits for, unless a stop is about to end it.
func (r *runs) awaitAnswers() {
	if r.stopping() {
		r.prompts.suspend()
		r.status.active(statusStopping)
		return
	}
	if r.prompts.review.completed() && r.prompts.sheet() == nil {
		r.transcript().showAnswered()
		r.status.active(statusWorking)
		return
	}
	if r.prompts.review == nil {
		r.openInterrupts(r.session.Interrupts)
	}
	r.status.note(statusWaitingForAnswers)
}

func (r *runs) openInterrupts(interrupts []conversation.Interrupt) {
	if pending, found := r.workbench.PendingAnswers(r.session.Info.ID); found {
		if _, given := pending.Decisions(interrupts); given {
			return
		}
	}
	if r.prompts.open(interrupts) {
		r.link.raiseAttention(interruptAttention(interrupts))
	}
}

func (a *app) previewApproval(prompts *interruptPrompts, answer conversation.ApprovalAnswer, id base.SubmissionID) bool {
	approval, review, form := prompts.approval, prompts.review, prompts.approvalPane.form
	shown := prompts.approvalDialog.Presentation()
	current := func() bool {
		if prompts.approval != approval || prompts.review != review || prompts.approvalPane.form != form {
			return false
		}
		attempt := form.Controller().Submission()
		return attempt.ID == id && attempt.Current
	}
	return a.tasks.sessionFence(approvalPreviewOperation, func(ctx context.Context) (*protocol.ApprovalPreview, error) {
		return a.runtime.PreviewApproval(ctx, *approval, answer)
	}, func(preview *protocol.ApprovalPreview, err error) {
		if !current() {
			form.Controller().Settle(id, base.SubmissionOutcome{Cancelled: true})
			return
		}
		content, problem := approvalPreviewContent(preview, answer.ArgumentOverride != nil, err)
		if !form.Controller().Settle(id, base.SubmissionOutcome{Err: problem}) || problem != nil {
			return
		}
		if !shown.Valid() || !prompts.approvalDialog.Foreground() {
			return
		}
		question := "Run the edited request?"
		if preview.Rule != nil {
			question = "Remember this decision?"
		}
		a.confirm.askWhile(question, prompts.approvalPane.decision().String(), content, current, func() {
			answer.Preview = &preview.Preview
			prompts.acceptAnswer(answer)
		})
	})
}

type approvalPreviewError struct{ cause error }

func (e approvalPreviewError) Unwrap() error { return e.cause }

func (e approvalPreviewError) Error() string {
	if errors.Is(e.cause, protocol.ErrEditForbidden) {
		return "only the values in the editable fields can be changed"
	}
	return "could not preview this decision: " + statusLineText(e.cause.Error())
}

func approvalPreviewContent(preview *protocol.ApprovalPreview, edited bool, err error) (string, error) {
	switch {
	case err != nil:
		return "", approvalPreviewError{err}
	case len(preview.Conflicts) > 0:
		return "", fmt.Errorf("conflicting approval rules · %s", statusLineText(strings.Join(preview.Conflicts, ", ")))
	}
	proposal := preview.Proposal
	arguments := prettyJSON(proposal.Arguments)
	paragraphs := []string{approvalRisk(proposal.Risk.Level) + "  " + format.ApprovalReasons(proposal.Risk.Reasons)}
	if rule := preview.Rule; rule != nil {
		effect, subject := rememberedRule(*rule, arguments)
		paragraphs = append(paragraphs, effect, subject)
		edited = edited && subject != arguments
	}
	if edited {
		paragraphs = append(paragraphs, "Edited arguments\n"+arguments)
	}
	return strings.Join(nonEmptyStrings(paragraphs), "\n\n"), nil
}

// rememberedRule says what a rule will decide from now on, and for what.
func rememberedRule(rule protocol.RuleSpec, arguments string) (effect, subject string) {
	verb := "Allow"
	if rule.Decision == protocol.ApprovalRuleDecisionDeny {
		verb = "Deny"
	}
	what := "every " + rule.Tool.Name + " call"
	if rule.Subject.Kind != protocol.ApprovalSubjectAll {
		subject = rule.Subject.Value
		switch rule.Subject.Field {
		case protocol.MatchTools:
			what, subject = "calls to these tools", strings.Join(rule.Subject.Names, "\n")
		case protocol.MatchArguments:
			what, subject = rule.Tool.Name+" with these arguments", arguments
		case protocol.MatchCommand, protocol.MatchPath:
			what = "this " + string(rule.Subject.Field)
			if rule.Subject.Kind == protocol.ApprovalSubjectGlob {
				what = "any " + string(rule.Subject.Field) + " that matches"
			}
			what = rule.Tool.Name + " for " + what
		}
	}
	return fmt.Sprintf("%s %s without asking again %s.", verb, what, rememberedSpan(rule.Scope)), subject
}
