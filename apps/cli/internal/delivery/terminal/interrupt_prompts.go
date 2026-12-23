package terminal

import (
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

type interruptRun interface {
	resumeInterrupts(review *interruptReview)
	abortRun(reason string)
	fail(err error)
	message(label string)
}

type interruptPrompts struct {
	run         interruptRun
	editContext func(contextEditorRequest) *contextEditorSession
	remember    func() settings.RememberPreference
	preview     func(*interruptPrompts, conversation.ApprovalAnswer, base.SubmissionID) bool
	runs        func() *transcriptHistory

	stack     *workspaceScene
	theme     kit.Theme
	glyphs    kit.Glyphs
	syntax    highlight.Renderer
	clipboard program.Clipboard

	review *interruptReview
	keys   *keymap.Map
	shell  *shellView
	// leaveReview returns to the dashboard that opened this review.
	leaveReview func()
	reader      *readerSurface
	details     readerQuery

	approval         *conversation.Approval
	approvalOverride *conversation.ToolArgumentOverride
	approvalEditor   *contextEditorSession
	approvalPane     approvalPane
	approvalDialog   decisionSheet

	questionnaire *questionnaire
	summary       *reviewSummary
	sheetTop      int
}

type interruptPromptsConfig struct {
	run         interruptRun
	editContext func(contextEditorRequest) *contextEditorSession
	remember    func() settings.RememberPreference
	preview     func(*interruptPrompts, conversation.ApprovalAnswer, base.SubmissionID) bool
	runs        func() *transcriptHistory
	stack       *workspaceScene
	theme       kit.Theme
	glyphs      kit.Glyphs
	syntax      highlight.Renderer
	clipboard   program.Clipboard
	shell       *shellView
	reader      *readerSurface
	leaveReview func()
}

func newInterruptPrompts(cfg interruptPromptsConfig) *interruptPrompts {
	p := &interruptPrompts{
		run: cfg.run, preview: cfg.preview, runs: cfg.runs, editContext: cfg.editContext, remember: cfg.remember,
		shell: cfg.shell, reader: cfg.reader, leaveReview: cfg.leaveReview, keys: base.DefaultFormKeys(),
		stack: cfg.stack, theme: cfg.theme, glyphs: cfg.glyphs, syntax: cfg.syntax, clipboard: cfg.clipboard,
	}
	p.keys.Bind(reviewDetails, input.Ctrl.Rune('f'))
	p.keys.SetPressOnly(reviewDetails, true)
	p.keys.Bind(otherAnswer, input.Chord{Rune: 'z'})
	p.keys.Bind(toggleAnswer, input.Chord{Code: input.Character, Rune: ' '})
	p.approvalPane = approvalPane{
		theme: cfg.theme, glyphs: cfg.glyphs, detail: kit.NewParagraph("", cfg.theme.Text),
		inspect: p.showReviewDetails, notify: p.run.message,
	}
	p.approvalPane.initialize()
	p.setApprovalForm(approvalAction{decision: protocol.DecisionAllow}, "")
	p.approvalDialog = p.newDecisionSheet(base.DialogConfig{
		Title:   "Approval",
		Content: p.approvalPane.Element(),
		Preview: func(event scene.Event) scene.EventResult {
			return event.Result(p.reviewInput(p.approvalPane.form.Controller(), event.Input(), nil))
		},
		CloseRequest: func() {
			if leave := p.approvalPane.leave; leave != nil {
				leave()
			}
		},
	})
	return p
}

func (p *interruptPrompts) answering() bool {
	return p.approval != nil || p.questionnaire != nil
}

// Only a deliberate decision may resolve the first unanswered request.
// Later fields and requests already have a previous step to return to.
func (p *interruptPrompts) canGoBack() bool {
	return p.review != nil && p.review.current > 0 || p.questionnaire != nil && p.questionnaire.current > 0
}

func reviewHints() []keymap.Action {
	// A narrow row drops hints from the end. Escape is the one people try unprompted.
	return []keymap.Action{base.Submit, reviewDetails, "read-chat", "back", "dashboard"}
}

func (p *interruptPrompts) returnToForm(dialog *base.Dialog) {
	leave := keymap.Action("read-chat")
	if p.canGoBack() {
		leave = "back"
	} else if p.leaveReview != nil {
		leave = "dashboard"
	} else if p.stack.hasModal() || p.shell.PromptFocused() && !p.shell.promptIdle() {
		leave = "back"
	}
	p.keys.Bind(leave, input.Chord{Code: input.Esc})
	dialog.Show()
}

func (p *interruptPrompts) park(dialog *base.Dialog) {
	if p.leaveReview != nil {
		p.leaveReview()
		return
	}
	dialog.Pause()
	if !p.stack.hasModal() && p.shell.PromptFocused() && p.shell.promptIdle() {
		if err := p.shell.FocusTranscript(); err != nil {
			p.run.message("could not focus the conversation: " + err.Error())
		}
	}
}

type reviewShortcut struct {
	dialog *base.Dialog
	itemID string
	label  string
}

func (p *interruptPrompts) shortcut() reviewShortcut {
	switch {
	case p == nil:
		return reviewShortcut{}
	case p.approval != nil && !p.approvalDialog.Open():
		// One approval dialog serves multiple items in a review.
		return reviewShortcut{p.approvalDialog.Dialog, p.approval.ItemID, "approval"}
	case p.questionnaire != nil && p.questionnaire.sheet.Dialog != nil && !p.questionnaire.sheet.Open():
		return reviewShortcut{p.questionnaire.sheet.Dialog, p.questionnaire.question.ItemID, "question"}
	default:
		return reviewShortcut{}
	}
}

func (p *interruptPrompts) parked() bool {
	return p.shortcut().dialog != nil
}

func (p *interruptPrompts) resumeReview(shown reviewShortcut) {
	if shown.dialog != nil && shown == p.shortcut() {
		p.returnToForm(shown.dialog)
	}
}

func (p *interruptPrompts) requestLabel() string {
	if p.questionnaire != nil {
		if p.questionnaire.question.Plan != nil {
			return p.questionnaire.Title()
		}
		return statusLineText(p.questionnaire.Current().field.Prompt)
	}
	label := p.approvalPane.title
	if p.approvalOverride != nil {
		return statusLineText(label + " · edited arguments")
	}
	if call := p.approval.Tool; call != nil {
		_, total := p.review.Position()
		switch {
		case call.Command != "" && total == 1:
			label = toolLabel(*call)
		case call.Command != "":
			label += " · " + toolLabel(*call)
		case call.Path != "":
			label += " · " + call.Path
		}
	}
	return statusLineText(string(p.approval.Risk) + " risk · " + label)
}

func (p *interruptPrompts) restoreDraftFocus() {
	if p.stack.hasModal() {
		return
	}
	if err := p.shell.FocusPrompt(); err != nil {
		p.run.message("could not restore prompt focus: " + err.Error())
	}
}

func (p *interruptPrompts) decline() bool {
	switch {
	case p.approval != nil:
		deny := approvalAction{decision: protocol.DecisionDeny}
		p.acceptAnswer(deny.answer(p.approvalPane.reason.Text(), nil))
	case p.questionnaire != nil:
		p.cancelQuestionnaire()
	default:
		return false
	}
	return true
}

func (p *interruptPrompts) adopt(review *interruptReview) {
	p.dismiss()
	p.review = review
}

func (p *interruptPrompts) release() {
	p.review = nil
}

func (p *interruptPrompts) abort(reason string) {
	p.dismiss()
	p.run.abortRun(reason)
}

func (p *interruptPrompts) dismiss() {
	if p.reader.showing(&p.details) {
		p.reader.dismiss()
	}
	p.review = nil
	p.closeForm()
}

func (p *interruptPrompts) closeForm() {
	if p.approval != nil {
		p.closeApproval()
	}
	if review := p.questionnaire; review != nil {
		p.questionnaire = nil
		review.dismissField()
	}
	if summary := p.summary; summary != nil {
		p.summary = nil
		summary.sheet.Dismiss()
	}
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
	if dialog := p.shortcut().dialog; dialog != nil {
		p.returnToForm(dialog)
	}
}

func (p *interruptPrompts) prepareCurrentInterrupt() {
	decision, ok := p.review.Current()
	if !ok {
		p.run.fail(errors.New("interrupt review has no current item"))
		return
	}
	switch item := decision.Interrupt.(type) {
	case conversation.Approval:
		p.prepareApproval(item, decision.Answer)
	case conversation.Question:
		p.prepareQuestion(item, decision.Answer)
	default:
		p.run.fail(fmt.Errorf("%w: %T", conversation.ErrUnsupportedInterrupt, decision.Interrupt))
	}
}

func (p *interruptPrompts) acceptAnswer(answer conversation.Answer) {
	if err := p.review.Accept(answer); err != nil {
		p.run.fail(fmt.Errorf("record interrupt answer: %w", err))
		return
	}
	p.closeForm()
	if p.review.completed() && !p.review.Reviewing() {
		p.run.resumeInterrupts(p.review)
		return
	}
	p.openCurrentInterrupt()
}

func (p *interruptPrompts) backInterrupt() bool {
	if p.review == nil || !p.review.Back() {
		return false
	}
	p.closeForm()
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
