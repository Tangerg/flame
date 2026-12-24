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
	if b.tasks.operations.Active(sessionCenterOperation) {
		b.catalogNotice(sessionCenterOperation.busy().Error())
		return
	}
	if len(d.waiting) == 0 || d.activeRunID == "" {
		b.catalogNotice("refreshing pending decisions")
		b.refreshPreview()
		return
	}
	if _, pending := b.workbench.PendingResume(b.pane.previewID); pending {
		b.catalogNotice("open the agent to reconcile its previous answers")
		return
	}
	session, selected := b.pane.picker.List().PresentedCurrent()
	if !selected || session.ID != b.pane.previewID {
		b.refreshPreview()
		return
	}
	target := &agentReview{browser: b, sessionID: session.ID, runID: d.activeRunID, cancel: func(runID, reason string) { a.stopAgentRun(session, runID, reason) }}
	b.review = a.interruptForms(target, b.theme, func() *transcriptHistory { return &d.waitingRuns }, b.closeAgentReview)
	b.review.open(d.waiting)
}

func (b *sessionBrowser) closeAgentReview() {
	if b.review != nil {
		b.review.dismiss()
		b.review = nil
	}
}

func (r *agentReview) message(label string) { r.browser.catalogNotice(label) }

func (r *agentReview) fail(err error) {
	r.browser.closeAgentReview()
	r.message("agent review failed · " + err.Error())
}

func (r *agentReview) abortRun(reason string) {
	r.browser.closeAgentReview()
	r.cancel(r.runID, reason)
}

func (r *agentReview) resumeInterrupts(review *interruptReview) {
	b := r.browser
	b.closeAgentReview()
	r.message("submitting decisions · " + shortIdentity(r.sessionID))
	if !b.tasks.application(sessionCenterOperation, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, r.submit(ctx, review)
	}, func(_ struct{}, err error) {
		if err != nil {
			r.message("agent review · " + err.Error())
		} else {
			r.message("decisions submitted · " + shortIdentity(r.sessionID))
		}
		b.refreshOpenCatalog()
	}) {
		r.message(sessionCenterOperation.busy().Error())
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
	pending, err := review.pending(source, r.runID, b.replayPolicy)
	if err != nil {
		return err
	}
	if err := b.workbench.StagePendingResume(r.sessionID, pending); err != nil {
		return fmt.Errorf("save interrupt decisions: %w", err)
	}
	_, err = runworkflow.OpenPendingResume(ctx, b.runtime, b.workbench, pending, b.replayPolicy)
	if mutation.OutcomeUnknown(err) {
		return fmt.Errorf("open agent %s to reconcile answers: %w", shortIdentity(r.sessionID), err)
	}
	return errors.Join(err, b.workbench.RetirePendingResume(r.sessionID, pending.CommandID))
}
