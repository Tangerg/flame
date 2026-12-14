package terminal

import (
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	approvalDetailMaxRows = 4
	approvalChoiceRows    = 3
)

type approvalPane struct {
	theme       kit.Theme
	glyphs      kit.Glyphs
	title       string
	detail      *kit.Paragraph
	preview     *base.Transcript
	scroll      *base.Scroll
	view        *kit.Transcript
	group       *scene.Group
	heading     scene.Element
	description scene.Element
	form        *kit.Form
	reason      *base.Text
	leave       func()
}

func (action approvalAction) answer(reason string, override *conversation.ToolArgumentOverride) conversation.ApprovalAnswer {
	decision := conversation.ApprovalAnswer{Decision: action.decision, Remember: action.remember}
	if decision.Decision == protocol.ApprovalDeny {
		decision.Reason = strings.TrimSpace(reason)
		if decision.Reason == "" {
			decision.Reason = "denied by the user in the terminal"
		}
	} else {
		decision.ArgumentOverride = override.Clone()
	}
	return decision
}

func (a *approvalPane) initialize() {
	a.heading = scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		kit.Label{Text: a.title, Style: a.theme.Strong, Ellipsis: a.glyphs.Ellipsis}.Draw(frame.View)
	}})
	a.description = scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) { a.detail.Draw(frame.View) }})
	a.group = scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Layout: func(space image.Point, items []scene.Item) []image.Rectangle {
		formRows := 0
		if a.form != nil {
			formRows = min(a.form.Element().Measure(layout.Down, space.X), max(space.Y-1, 0))
		}
		detailRows := min(a.detail.HeightForWidth(space.X), min(approvalDetailMaxRows, max(space.Y-formRows-1, 0)))
		slots := []layout.Slot{{Size: layout.Fixed(1)}, {Size: layout.Fixed(detailRows)}, {Size: layout.Flex(1)}}
		if a.form != nil {
			slots = append(slots, layout.Slot{Size: layout.Fixed(formRows)})
		}
		return (layout.Flow{Axis: layout.Down}).Rects(space, slots)
	}})
	a.replacePreview(nil)
}

func (a *approvalPane) Element() scene.Element { return a.group.Element() }

func (a *approvalPane) setForm(form *kit.Form, reason *base.Text, leave func()) {
	a.form, a.reason, a.leave = form, reason, leave
	a.compose()
}

func (a *approvalPane) compose() {
	items := []scene.Item{{Element: a.heading}, {Element: a.description}, {Element: a.view.Element()}}
	if a.form != nil {
		items = append(items, scene.Item{Element: a.form.Element()})
	}
	if err := a.group.Set(items...); err != nil {
		panic(err)
	}
}

func (a *approvalPane) replacePreview(blocks []grid.Drawable) {
	if a.preview != nil {
		a.preview.Close()
	}
	view := kit.NewTranscript(kit.TranscriptConfig{Behavior: base.TranscriptConfig{Key: "approval-preview", MaxItems: max(len(blocks), 1)}, Scope: a.theme.Scope(), Glyphs: a.glyphs})
	a.view, a.preview = view, view.Controller()
	view.Element().SetFocusable(func() bool { return false })
	a.scroll = a.preview.Scroll()
	a.scroll.ToTop()
	for _, block := range blocks {
		if _, err := a.preview.Add(block); err != nil {
			panic(err)
		}
	}
	a.compose()
}

func (p *interruptPrompts) setApprovalForm(initial approvalAction, feedback string) {
	review, approval := p.review, p.approval
	choice := base.NewSelect(base.SelectConfig[approvalAction]{
		Same: base.Equal[approvalAction], Label: "1–9 select · ←/→ scope · e edit arguments", Initial: initial,
		Options: numberedOptions(approvalOptions()), Keys: reviewListKeys(base.DefaultListKeys()), Rows: approvalChoiceRows,
	})
	reason := base.NewText(base.TextConfig{Label: "Denial feedback (optional)", Placeholder: "Explain what should change before retrying", Initial: feedback, Clipboard: p.clipboard})
	keys, hints := p.formKeys()
	dressed := kit.NewForm(kit.FormConfig{
		Behavior: base.FormConfig{
			Fields: []base.Field{choice, reason},
			Keys:   keys,
			Submit: func(base.SubmissionID) (scene.ActionState, error) {
				selected, ok := choice.Chosen()
				if !ok || p.review != review || p.approval != approval || p.approvalPane.reason != reason {
					return scene.Unchanged, scene.ErrStale
				}
				p.answerApproval(selected.Value)
				return scene.Applied, nil
			},
		},
		Scope:  p.approvalPane.theme.Scope(),
		Glyphs: p.approvalPane.glyphs,
		Hints:  append(hints, base.FocusNext),
	})
	p.approvalPane.setForm(dressed, reason, func() {
		if !p.backInterrupt() {
			p.park(p.approvalDialog)
		}
	})
}

func (p *interruptPrompts) openApproval(approval conversation.Approval) {
	cloned := approval.Clone()
	p.approval = &cloned
	var feedback string
	p.approvalOverride = nil
	initial := p.defaultApprovalAction()
	if answer, ok := p.review.CurrentAnswer().(conversation.ApprovalAnswer); ok {
		initial = approvalAction{answer.Decision, answer.Remember}
		feedback = answer.Reason
		p.approvalOverride = answer.ArgumentOverride.Clone()
	}
	p.setApprovalForm(initial, feedback)
	p.approvalPane.title = approval.Title
	call := *approval.Tool
	p.approvalSections = toolSections(call, fullToolDetail)
	riskStyle := p.theme.Subtle
	switch approval.Risk {
	case protocol.ApprovalRiskMedium:
		riskStyle = p.theme.Warning
	case protocol.ApprovalRiskHigh:
		riskStyle = p.theme.Danger
	}
	p.approvalPane.detail.SetText([]text.Line{text.Of("Risk · "+string(approval.Risk), riskStyle), text.Of(p.approvalSummary(), p.theme.Text)})
	p.setApprovalPreview(p.approvalPreviewSections())
	p.approvalDialog.SetDescription(approval.Title)
	p.approvalDialog.Show()
}

func (p *interruptPrompts) approvalSummary() string {
	return strings.Join(nonEmptyStrings([]string{
		p.review.SubmissionFailure(), format.ApprovalCause(p.approval.Cause),
		toolLabel(*p.approval.Tool),
	}), "\n")
}

func (p *interruptPrompts) setApprovalPreview(sections []toolSection) {
	presentation := blockPresentation{Theme: p.approvalPane.theme, Glyphs: p.approvalPane.glyphs, Syntax: p.syntax}
	var blocks []grid.Drawable
	for _, section := range sections {
		for _, block := range renderToolSections(presentation, []toolSection{section}, fullToolDetail) {
			blocks = append(blocks, newReaderSectionBlock(p.approvalPane.theme, section.Title, block))
		}
	}
	if len(blocks) == 0 {
		blocks = append(blocks, &kit.Entry{Theme: p.approvalPane.theme, Body: kit.NewParagraph("This request has no additional preview.", p.approvalPane.theme.Text)})
	}
	p.approvalPane.replacePreview(blocks)
}

func (p *interruptPrompts) open(interrupts []conversation.Interrupt) bool {
	if p.review != nil {
		p.run.fail(errors.New("runtime opened interrupts while another set is active"))
		return false
	}
	review, err := newInterruptReview(interrupts)
	if err != nil {
		p.run.fail(fmt.Errorf("runtime interrupts: %w", err))
		return false
	}
	p.review = review
	p.openCurrentInterrupt()
	return true
}

func (p *interruptPrompts) openCurrentInterrupt() {
	if p.review == nil {
		return
	}
	if p.review.Reviewing() {
		p.openInterruptSummary()
		return
	}
	interrupt, ok := p.review.Current()
	if !ok {
		p.run.fail(errors.New("interrupt review has no current item"))
		return
	}
	switch item := interrupt.(type) {
	case conversation.Approval:
		p.openApproval(item)
	case conversation.Question:
		p.openQuestion(item)
	default:
		p.run.fail(fmt.Errorf("%w: %T", conversation.ErrUnsupportedInterrupt, interrupt))
	}
}

func (p *interruptPrompts) answerApproval(action approvalAction) {
	if p.approval == nil || p.approvalPane.reason == nil {
		return
	}
	if action == (approvalAction{}) {
		p.openApprovalArgumentEditor()
		return
	}
	p.submitApproval(action.answer(p.approvalPane.reason.Text(), p.approvalOverride))
}

func (p *interruptPrompts) submitApproval(decision conversation.ApprovalAnswer) {
	if p.review == nil {
		return
	}
	if err := p.review.Record(decision); err != nil {
		p.run.fail(fmt.Errorf("record approval: %w", err))
		return
	}
	p.clearApprovalProjection()
	p.approvalDialog.Dismiss()
	p.advanceInterruptReview()
}

func (p *interruptPrompts) advanceInterruptReview() {
	if p.review == nil {
		return
	}
	if p.review.Advance() || p.review.Reviewing() {
		p.openCurrentInterrupt()
		return
	}
	p.run.resumeInterrupts(p.review)
}

func (p *interruptPrompts) backInterrupt() bool {
	if p.review == nil || !p.review.Back() {
		return false
	}
	if p.approval != nil {
		p.clearApprovalProjection()
		p.approvalDialog.Dismiss()
	}
	if p.questionnaire != nil {
		p.questionnaire = nil
		p.questionDialog.Dismiss()
		p.questionDialog = nil
	}
	if p.reviewDialog != nil {
		p.reviewDialog.Dismiss()
		p.reviewDialog = nil
	}
	p.openCurrentInterrupt()
	return true
}

func (p *interruptPrompts) reopenCompletedInterruptReview(review *interruptReview) error {
	if review == nil || p.review != review {
		return errors.New("completed interrupt review is no longer active")
	}
	if !review.completed() {
		return errors.New("interrupt review is not complete")
	}
	if review.Reviewing() {
		p.openInterruptSummary()
		return nil
	}
	if !review.Back() {
		return errors.New("interrupt review cannot return to its submitted answer")
	}
	p.openCurrentInterrupt()
	return nil
}

func (p *interruptPrompts) clearApprovalProjection() {
	p.approval = nil
	p.approvalOverride = nil
	p.approvalSections = nil
	p.dismissApprovalEditor()
	p.approvalPane.setForm(nil, nil, nil)
}

func nonEmptyStrings(values []string) []string {
	out := values[:0]
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			out = append(out, value)
		}
	}
	return out
}
