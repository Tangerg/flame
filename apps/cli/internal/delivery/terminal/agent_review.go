package terminal

import (
	"context"
	"errors"
	"fmt"

	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// A catalog refresh can reorder or replace the selected row while a form is
// open. Its decisions belong only to the waiting root that supplied the form.
type agentReview struct {
	browser *sessionBrowser
	source  conversation.View
	cancel  func(protocol.CancelRunRequest)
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
	preview := b.pane.preview
	if preview == nil || len(preview.view.Interrupts) == 0 {
		b.refreshPreview()
		return
	}
	if _, pending := b.workbench.PendingAnswers(b.pane.previewID); pending {
		b.warn("open this session to review your saved answers")
		return
	}
	session, selected := b.pane.picker.List().PresentedCurrent()
	if !selected || session.Key() != preview.view.Info.Key() {
		b.refreshPreview()
		return
	}
	target := &agentReview{browser: b, source: preview.view, cancel: a.stopAgentRun}
	history := indexRuns(target.source.Items.Runs)
	b.review = a.interruptForms(target, target, func() transcriptHistory { return history }, b.closeAgentReview)
	b.review.open(target.source.Interrupts)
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
	r.cancel(r.source.CancelRequest(r.source.Info.ActiveRootID, reason))
}

func (r *agentReview) resumeInterrupts(review *interruptReview) {
	b := r.browser
	b.closeAgentReview()
	slot := agentReviewOperation.forTarget(r.source.Info.ID)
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
	decisions, err := review.answers(r.source)
	if err != nil {
		return err
	}
	command := b.runtime.NewCommand()
	if err := b.workbench.StageAnswers(r.source.Info.ID, command, decisions); err != nil {
		return fmt.Errorf("save interrupt decisions: %w", err)
	}
	_, err = runworkflow.Answer(ctx, b.runtime, command, decisions)
	if errors.Is(err, mutation.ErrOutcomeUnknown) {
		return err
	}
	return errors.Join(err, b.workbench.RetireAnswers(r.source.Info.ID, command.ID))
}
