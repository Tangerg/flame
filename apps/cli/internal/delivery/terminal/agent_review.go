package terminal

import (
	"context"
	"errors"
	"fmt"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
)

// A catalog refresh can reorder or replace the selected row while a form is
// open. Its decisions belong only to the waiting root that supplied the form.
type agentReview struct {
	browser   *sessionBrowser
	sessionID string
	runID     string
	cancel    func(string, string)
}

func (a *app) reviewAgentInterrupts(d *agentDashboard) {
	b := a.sessions
	if b.pane.previewID == d.currentID {
		b.dismissCatalog()
		if parked := a.prompts.shortcut().dialog; parked != nil {
			a.prompts.returnToForm(parked)
		}
		return
	}
	if slot := agentReviewOperation.forTarget(b.pane.previewID); b.tasks.operations.Active(slot) {
		b.warn(slot.busy().Error())
		return
	}
	if len(d.waiting) == 0 || d.activeRunID == "" {
		b.refreshPreview()
		return
	}
	if _, pending := b.workbench.PendingAnswers(b.pane.previewID); pending {
		b.warn("open this session to review your saved answers")
		return
	}
	session, selected := b.pane.picker.List().PresentedCurrent()
	if !selected || session.ID != b.pane.previewID {
		b.refreshPreview()
		return
	}
	target := &agentReview{browser: b, sessionID: session.ID, runID: d.activeRunID, cancel: func(runID, reason string) { a.stopAgentRun(session, runID, reason) }}
	b.review = a.interruptForms(target, target, func() *transcriptHistory { return &d.waitingRuns }, b.closeAgentReview)
	b.review.open(d.waiting)
}

func (b *sessionBrowser) closeAgentReview() {
	if b.review != nil {
		b.review.suspend()
		b.review = nil
	}
}

func (r *agentReview) tell(message string) { r.browser.tell(message) }

func (r *agentReview) warn(message string) { r.browser.warn(message) }

func (r *agentReview) fail(err error) {
	r.browser.closeAgentReview()
	warnFailed(r, "review the request", err)
}

func (r *agentReview) abortRun(reason string) {
	r.browser.closeAgentReview()
	r.cancel(r.runID, reason)
}

func (r *agentReview) resumeInterrupts(review *interruptReview) {
	b := r.browser
	b.closeAgentReview()
	slot := agentReviewOperation.forTarget(r.sessionID)
	if !b.tasks.announcing(r, "sending your decisions").application(slot, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, r.submit(ctx, review)
	}, func(_ struct{}, err error) {
		if err != nil {
			warnFailed(r, "send your decisions", err)
		} else {
			r.tell("")
		}
		b.refreshOpenCatalog()
	}) {
		r.warn(slot.busy().Error())
	}
}

func (r *agentReview) submit(ctx context.Context, review *interruptReview) error {
	b := r.browser
	snapshot, err := b.runtime.GetSession(ctx, r.sessionID)
	if err != nil {
		return err
	}
	source := conversation.New()
	if err := source.RestoreSnapshot(snapshot); err != nil {
		return err
	}
	decisions, err := review.answers(source, r.runID)
	if err != nil {
		return err
	}
	command := b.runtime.NewCommand()
	if err := b.workbench.StageAnswers(r.sessionID, command, decisions); err != nil {
		return fmt.Errorf("save interrupt decisions: %w", err)
	}
	_, err = runworkflow.Answer(ctx, b.runtime, command, decisions)
	if errors.Is(err, mutation.ErrOutcomeUnknown) {
		return err
	}
	return errors.Join(err, b.workbench.RetireAnswers(r.sessionID, command.ID))
}
