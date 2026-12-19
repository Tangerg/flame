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
	"github.com/Tangerg/oolong/ui/core/input"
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
	risk        text.Line
	detail      *kit.Paragraph
	body        kit.Stack
	preview     approvalPreview
	view        *kit.Transcript
	group       *scene.Group
	heading     scene.Element
	shortcut    scene.Snapshot[approvalShortcut]
	description scene.Element
	form        *kit.Form
	choice      *base.Select[approvalAction]
	reason      *base.Text
	edited      bool
	inspect     func()
	notify      func(string)
	leave       func()
}

type approvalShortcut struct {
	field    *base.Select[approvalAction]
	revision uint64
	index    int
	area     image.Rectangle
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
	a.heading = scene.NewElement(scene.ElementConfig{Paint: a.drawHeading, Handle: a.clickDecision})
	a.description = scene.NewElement(scene.ElementConfig{Paint: func(frame scene.Frame) {
		width, height := frame.Size()
		if height == 1 && a.detail.HeightForWidth(width) > 1 {
			kit.Split{Start: a.risk, End: text.Of("ctrl+f details", a.theme.Accent), Ellipsis: a.glyphs.Ellipsis}.Draw(frame.View)
			return
		}
		a.detail.Draw(frame.View)
	}})
	a.group = scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Element: scene.ElementConfig{
		Measure: layout.MeasureRows(func(width int) int {
			if a.form == nil {
				return 0
			}
			rows := 2 + min(approvalDetailMaxRows, a.detail.HeightForWidth(width)) + a.body.HeightForWidth(width) + a.form.HeightForWidth(width)
			return max(standardDialogHeight-2, rows)
		}),
	}, Layout: func(space image.Point, items []scene.Item) []image.Rectangle {
		formRows := 0
		if a.form != nil {
			formRows = min(a.form.Element().Measure(layout.Down, space.X), max(space.Y-1, 0))
		}
		headRows := 1
		available := max(space.Y-formRows-headRows, 0)
		detailRows := min(a.detail.HeightForWidth(space.X), approvalDetailMaxRows, available)
		if a.previewCommand() != "" && available > 0 {
			// Keep the risk and the command together if only one row fits.
			detailRows = min(detailRows, available-1)
			if available == 1 {
				headRows++
			}
		}
		slots := []layout.Slot{{Size: layout.Fixed(headRows)}, {Size: layout.Fixed(detailRows)}, {Size: layout.Flex(1)}}
		if a.form != nil {
			slots = append(slots, layout.Slot{Size: layout.Fixed(formRows)})
		}
		return (layout.Flow{Axis: layout.Down}).Rects(space, slots)
	}})
	a.replacePreview(nil)
}

func (a *approvalPane) Element() scene.Element { return a.group.Element() }

func (a *approvalPane) setForm(form *kit.Form, choice *base.Select[approvalAction], reason *base.Text, leave func()) {
	a.form, a.choice, a.reason, a.leave = form, choice, reason, leave
	a.compose()
}

func (a *approvalPane) compose() {
	items := []scene.Item{{Element: a.heading}, {Element: a.description}, {Element: a.view.Element(), Paint: a.drawPreview}}
	if a.form != nil {
		items = append(items, scene.Item{Element: a.form.Element()})
	}
	if err := a.group.Set(items...); err != nil {
		panic(err)
	}
}

func (a *approvalPane) replacePreview(blocks kit.Stack) {
	if a.view != nil {
		a.view.Controller().Close()
	}
	a.body = blocks
	a.view = kit.NewTranscript(kit.TranscriptConfig{
		Behavior: base.TranscriptConfig{
			Key: "approval-preview", MaxItems: 1,
			Gesture: func(gesture base.TranscriptGesture) {
				if gesture.Kind == base.TranscriptClick {
					a.inspect()
				}
			},
		},
		Scope: a.theme.Scope(), Glyphs: a.glyphs,
	})
	a.view.Element().SetFocusable(func() bool { return false })
	a.view.Controller().Scroll().ToTop()
	if len(blocks) > 0 {
		if _, err := a.view.Controller().Add(blocks); err != nil {
			panic(err)
		}
	}
	a.compose()
}

func (a *approvalPane) drawHeading(frame scene.Frame) {
	title, decision := text.Of(a.title, a.theme.Strong), a.decision()
	width, height := frame.Size()
	if height > 1 {
		line := append(a.risk, text.Of(a.previewCommand(), a.theme.Strong)...)
		line.Truncate(width, a.glyphs.Ellipsis).Draw(frame.View, 0, 1)
	}
	var shortcut approvalShortcut
	index, link := a.oppositeOnce()
	x := width - link.Width()
	if index >= 0 && x >= title.Width()+decision.Width()+4 {
		shortcut = approvalShortcut{a.choice, a.choice.Revision(), index, grid.Area(x, 0, link.Width(), 1)}
		link.Draw(frame.View, x, 0)
		width = x - 2
	}
	a.shortcut.Stage(frame, shortcut)
	kit.Split{Start: title, End: decision, Gap: 2, Ellipsis: a.glyphs.Ellipsis}.Draw(frame.View.Sub(grid.Area(0, 0, width, 1)))
}

func (a *approvalPane) oppositeOnce() (int, text.Line) {
	if a.choice == nil {
		return -1, nil
	}
	chosen, ok := a.choice.Chosen()
	if !ok || chosen.Value.decision == "" {
		return -1, nil
	}
	for i, option := range a.choice.Options() {
		other := option.Value
		if other.decision != "" && other.decision != chosen.Value.decision && other.remember == "" {
			label := strings.ToLower(other.heading(a.theme, a.edited).String())
			return i, text.Of(fmt.Sprintf("[%d %s]", i+1, label), a.theme.Accent)
		}
	}
	return -1, nil
}

func (a *approvalPane) clickDecision(event scene.Event) scene.EventResult {
	mouse, ok := event.Input().(input.Mouse)
	if !ok || !mouse.Presses(input.ButtonLeft) {
		return event.Result(false)
	}
	link, ok := event.Read(&a.shortcut)
	if !ok || !event.CurrentLayout() || !mouse.Pos.In(link.area) {
		return event.Result(false)
	}
	if link.field != a.choice || link.revision != a.choice.Revision() {
		return event.Result(true)
	}
	if err := a.choice.Element().RequestFocusFirst(); err != nil {
		a.notify("could not focus the approval decision: " + err.Error())
		return event.Result(true)
	}
	chooseNumber(a.choice, link.index)
	return event.Result(true)
}

func (a *approvalPane) decision() text.Line {
	if a.choice != nil {
		if chosen, ok := a.choice.Chosen(); ok {
			return chosen.Value.heading(a.theme, a.edited)
		}
	}
	return nil
}

func (action approvalAction) heading(theme kit.Theme, edited bool) text.Line {
	label, style := "Allow", theme.Success
	switch action.decision {
	case protocol.ApprovalDeny:
		label, style = "Deny", theme.Danger
		if edited {
			label = "Deny original"
		}
	case protocol.ApprovalApprove:
		if edited {
			label = "Allow edited"
		}
	default:
		return text.Of("Edit arguments", theme.Accent)
	}
	if action.remember == "" {
		return text.Of(label+" once", style)
	}
	return append(text.Of(label, style), text.Of(format.Separator+string(action.remember), theme.Warning)...)
}

func (a *approvalPane) previewCommand() string {
	if a.edited && a.choice != nil {
		if chosen, ok := a.choice.Chosen(); ok && chosen.Value.decision == protocol.ApprovalApprove {
			return a.preview.replacement
		}
	}
	return a.preview.command
}

func (a *approvalPane) drawPreview(frame scene.Frame) {
	width, height := frame.Size()
	rows := height
	if height > 1 {
		rows--
	}
	window := a.view.Draw(frame.Sub(grid.Area(0, 0, width, rows)))
	// With one row, the section title alone would let the tool's description
	// stand in for the command. Keep the same scroll and inspection target.
	if command := a.previewCommand(); rows == 1 && command != "" && window.BodyFrom == window.Content.StartRow() {
		row := frame.View.Sub(grid.Area(0, 0, width, 1))
		row.Fill(row.Bounds(), a.theme.Surface)
		kit.Label{Text: command, Style: a.theme.Strong, Ellipsis: a.glyphs.Ellipsis}.Draw(row)
	}
	if height <= 1 {
		return
	}
	footer := frame.View.Sub(grid.Area(0, rows, width, 1))
	text.Of(a.glyphs.Rule, a.theme.Divider).Tile(footer, 0)
	var hint, position text.Line
	if a.choice != nil {
		chosen, ok := a.choice.Chosen()
		switch {
		case ok && chosen.Value.remember == protocol.RememberGlobal:
			hint = text.Of("Matches across workspaces ", a.theme.Warning)
		case ok && chosen.Value.decision == protocol.ApprovalApprove && strings.TrimSpace(a.reason.Text()) != "":
			hint = text.Of("Only denials send feedback ", a.theme.Muted)
		}
	}
	if total := window.Content.Height(); total > rows {
		start := window.BodyFrom - window.Content.StartRow()
		position = text.Of(fmt.Sprintf(" %d–%d/%d", start+1, min(start+rows, total), total), a.theme.Muted)
		if hint.Width()+position.Width() > width {
			position = nil
		}
		hint = append(hint, text.Of("pgup/pgdn scroll ", a.theme.Accent)...)
	}
	kit.Split{Start: hint, End: position, Ellipsis: a.glyphs.Ellipsis}.Draw(footer)
}

func (p *interruptPrompts) setApprovalForm(initial approvalAction, feedback string) {
	review, approval := p.review, p.approval
	p.approvalPane.edited = p.approvalOverride != nil
	label := "1–4 allow · 5–8 deny · ←/→ scope · e edit arguments"
	if p.approvalOverride != nil {
		label = "ctrl+r restore original · " + label
	}
	choice := base.NewSelect(base.SelectConfig[approvalAction]{
		Same: base.Equal[approvalAction], Label: label, Initial: initial,
		Options: numberedOptions(approvalOptions()), Keys: reviewListKeys(base.DefaultListKeys()), Rows: approvalChoiceRows,
	})
	reason := base.NewText(base.TextConfig{Label: "Denial feedback (optional)", Placeholder: "Explain what should change before retrying", Initial: feedback, Clipboard: p.clipboard})
	dressed := kit.NewForm(kit.FormConfig{
		Behavior: base.FormConfig{
			Fields: []base.Field{choice, reason},
			Keys:   p.keys,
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
		Hints:  append(reviewHints(), base.FocusNext),
	})
	p.approvalPane.setForm(dressed, choice, reason, func() {
		if !p.backInterrupt() {
			p.park(p.approvalDialog)
		}
	})
}

func (p *interruptPrompts) prepareApproval(approval conversation.Approval) {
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
	if index, total := p.review.Position(); total > 1 {
		p.approvalPane.title += fmt.Sprintf(" · %d/%d", index, total)
	}
	riskStyle := p.theme.Subtle
	switch approval.Risk {
	case protocol.ApprovalRiskMedium:
		riskStyle = p.theme.Warning
	case protocol.ApprovalRiskHigh:
		riskStyle = p.theme.Danger
	}
	p.approvalPane.risk = text.Of("Risk · "+string(approval.Risk)+"  ", riskStyle)
	detail := []text.Line{append(p.approvalPane.risk, text.Of(format.ApprovalCause(approval.Cause), p.theme.Text)...)}
	if problem := p.review.SubmissionFailure(); problem != "" {
		detail = append(detail, text.Of(statusLineText(problem), p.theme.Danger))
	}
	p.approvalPane.detail.SetText(detail)
	p.setApprovalPreview()
	p.approvalDialog.SetDescription(approval.Title)
}

func (p *interruptPrompts) approvalSummary() string {
	return strings.Join(nonEmptyStrings([]string{
		p.review.SubmissionFailure(), format.ApprovalCause(p.approval.Cause),
	}), "\n")
}

func (p *interruptPrompts) setApprovalPreview() {
	pane := &p.approvalPane
	pane.preview = p.approvalPreview()
	presentation := blockPresentation{Theme: pane.theme, Glyphs: pane.glyphs, Syntax: p.syntax}
	var blocks []grid.Drawable
	for _, section := range pane.preview.sections {
		for _, block := range renderToolSections(presentation, []toolSection{section}, fullToolDetail) {
			blocks = append(blocks, newReaderSectionBlock(pane.theme, section.Title, block))
		}
	}
	if len(blocks) == 0 {
		blocks = append(blocks, &kit.Entry{Theme: pane.theme, Body: kit.NewParagraph("This request has no additional preview.", pane.theme.Text)})
	}
	pane.replacePreview(blocks)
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
	// A digit or Enter intended for the draft must never select a scope or
	// answer a new request. Dashboard reviews are opened explicitly.
	if p.leaveReview == nil && (p.stack.hasModal() || p.shell.TranscriptFocused() || !p.shell.promptIdle()) {
		p.prepareCurrentInterrupt()
	} else {
		p.openCurrentInterrupt()
	}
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
	p.prepareCurrentInterrupt()
	if dialog := p.parked(); dialog != nil {
		p.returnToForm(dialog)
	}
}

func (p *interruptPrompts) prepareCurrentInterrupt() {
	interrupt, ok := p.review.Current()
	if !ok {
		p.run.fail(errors.New("interrupt review has no current item"))
		return
	}
	switch item := interrupt.(type) {
	case conversation.Approval:
		p.prepareApproval(item)
	case conversation.Question:
		p.prepareQuestion(item)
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
	p.dismissApprovalEditor()
	p.approvalPane.setForm(nil, nil, nil, nil)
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
