package terminal

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	interruptReviewDialogHeight       = 22
	interruptReviewCancellationReason = "interrupts canceled during terminal review"
)

type interruptReviewDecision uint8

const (
	interruptReviewSubmit interruptReviewDecision = iota + 1
	interruptReviewBack
	interruptReviewCancel
)

func (p *interruptPrompts) openInterruptSummary() {
	review := p.review
	if review == nil || !review.Reviewing() {
		return
	}
	options := []base.Option[interruptReviewDecision]{
		{Label: "Submit all decisions", Value: interruptReviewSubmit},
		{Label: "Go back and edit", Value: interruptReviewBack},
		{Label: "Cancel the run", Value: interruptReviewCancel},
	}
	choice := base.NewSelect(base.SelectConfig[interruptReviewDecision]{
		Same:  base.Equal[interruptReviewDecision],
		Label: "Review complete", Initial: interruptReviewSubmit, Rows: len(options), Options: options,
	})
	summary := &interruptSummaryDialog{prompts: p, review: review, choice: choice}
	form := kit.FormConfig{
		Behavior: base.FormConfig{
			Fields: []base.Field{choice},
			Submit: summary.submit,
		},
		Scope:  p.theme.Scope(),
		Glyphs: p.glyphs,
		Hints:  []keymap.Action{base.Submit, base.Cancel},
	}
	form.Behavior.Keys = base.DefaultFormKeys()
	dressed := kit.NewForm(form)
	paragraph := kit.NewParagraph(interruptSummary(review), p.theme.Text)
	viewport := base.NewViewport(base.ViewportConfig{Content: scene.NewElement(scene.Passive(paragraph))})
	pane := &confirmationContentPane{viewport: viewport, form: dressed}
	summary.dialog = p.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   "Review interrupts",
			Content: pane.Element(), CloseRequest: summary.leave,
		},
		Scope:  p.theme.Scope(),
		Glyphs: p.glyphs,
		Where:  layout.Placement{Width: standardDialogWidth, Height: interruptReviewDialogHeight},
	})
	p.reviewDialog = summary.dialog
	summary.dialog.Show()
}

type interruptSummaryDialog struct {
	prompts *interruptPrompts
	review  *interruptReview
	choice  *base.Select[interruptReviewDecision]
	dialog  *base.Dialog
}

func (d *interruptSummaryDialog) current() bool {
	return d.prompts.review == d.review && d.prompts.reviewDialog == d.dialog
}

func (d *interruptSummaryDialog) submit(base.SubmissionID) (scene.ActionState, error) {
	if !d.current() {
		return scene.Unchanged, nil
	}
	selected, chosen := d.choice.Chosen()
	if !chosen {
		return scene.Unchanged, fmt.Errorf("review decision is required")
	}
	switch selected.Value {
	case interruptReviewSubmit:
		d.prompts.closeForm()
		d.prompts.run.resumeInterrupts(d.review)
	case interruptReviewBack:
		d.prompts.backInterrupt()
	case interruptReviewCancel:
		d.prompts.abort(interruptReviewCancellationReason)
	default:
		return scene.Unchanged, fmt.Errorf("interrupt review decision %d is invalid", selected.Value)
	}
	return scene.Applied, nil
}

func (d *interruptSummaryDialog) leave() {
	if !d.current() {
		return
	}
	d.prompts.backInterrupt()
}

func interruptSummary(review *interruptReview) string {
	lines := make([]string, 0, len(review.decisions)+2)
	if failure := review.SubmissionFailure(); failure != "" {
		lines = append(lines, failure)
	}
	lines = append(lines, "Nothing is sent to the runtime until you submit this review.")
	for index, decision := range review.decisions {
		lines = append(lines, fmt.Sprintf("%d. %s", index+1, summarizeInterrupt(decision.Interrupt, decision.Answer)))
	}
	return strings.Join(lines, "\n\n")
}

func summarizeInterrupt(item conversation.Interrupt, answer conversation.Answer) string {
	switch interrupt := item.(type) {
	case conversation.Approval:
		provided, _ := answer.(conversation.ApprovalAnswer)
		decision := "allow once"
		if provided.Decision == protocol.DecisionDeny {
			decision = "deny once"
			if provided.Remember != "" {
				decision = "deny for " + string(provided.Remember)
			}
			if strings.TrimSpace(provided.Reason) != "" {
				decision += " — " + strings.TrimSpace(provided.Reason)
			}
		} else if provided.Remember != "" {
			decision = "allow for " + string(provided.Remember)
		}
		if provided.ArgumentOverride != nil {
			decision += " with edited arguments: " + string(provided.ArgumentOverride.JSON())
		}
		return interrupt.Title + " — " + decision
	case conversation.Question:
		provided, _ := answer.(conversation.QuestionAnswer)
		values := make([]string, 0, len(provided.Values))
		for _, field := range provided.Values {
			values = append(values, strings.Join(field, ", "))
		}
		return interrupt.Title + " — " + strings.Join(values, format.Separator)
	default:
		return "Unknown interrupt"
	}
}
