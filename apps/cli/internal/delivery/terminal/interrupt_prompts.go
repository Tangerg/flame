package terminal

import (
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type interruptRun interface {
	resumeInterrupts(review *interruptReview)
	abortRun(reason string)
	fail(err error)
}

type interruptPrompts struct {
	run      interruptRun
	notices  notices
	remember func() settings.RememberPreference
	preview  func(*interruptPrompts, conversation.ApprovalAnswer, base.SubmissionID) bool
	runs     func() transcriptHistory

	stack *workspaceScene
	terminalAppearance
	clipboard program.Clipboard

	held   heldReviews
	review *interruptReview
	keys   *keymap.Map
	shell  *shellView
	// leaveReview returns to the dashboard that opened this review.
	leaveReview func()
	reader      *readerSurface
	details     readerQuery

	// leaving names the destination of Escape, longest caption first.
	leaving []string

	approval         *conversation.Approval
	approvalOverride *conversation.ToolArgumentOverride
	approvalEditor   *argumentsEditor
	approvalPane     approvalPane
	approvalDialog   *decisionSheet

	questionnaire *questionnaire
	summary       *reviewSummary
}

type interruptPromptsConfig struct {
	run         interruptRun
	notices     notices
	remember    func() settings.RememberPreference
	preview     func(*interruptPrompts, conversation.ApprovalAnswer, base.SubmissionID) bool
	runs        func() transcriptHistory
	held        heldReviews
	stack       *workspaceScene
	appearance  terminalAppearance
	clipboard   program.Clipboard
	shell       *shellView
	reader      *readerSurface
	leaveReview func()
}

func newInterruptPrompts(cfg interruptPromptsConfig) *interruptPrompts {
	p := &interruptPrompts{
		run: cfg.run, notices: cfg.notices, preview: cfg.preview, runs: cfg.runs, remember: cfg.remember, held: cfg.held,
		shell: cfg.shell, reader: cfg.reader, leaveReview: cfg.leaveReview, keys: base.DefaultFormKeys(),
		stack: cfg.stack, terminalAppearance: cfg.appearance, clipboard: cfg.clipboard,
	}
	p.keys.Bind(reviewDetails, input.Ctrl.Rune('f'))
	p.keys.SetPressOnly(reviewDetails, true)
	p.approvalPane = approvalPane{
		theme: p.theme, detail: kit.NewParagraph("", p.theme.Text),
		inspect: p.showReviewDetails, notices: p.notices,
	}
	p.approvalPane.initialize()
	p.approvalDialog = p.newDecisionSheet(decisionSheetConfig{
		title: "Approval", content: p.approvalPane.Element(), keys: p.approvalKey, hints: p.approvalHints,
		form: func() *kit.Form { return p.approvalPane.form },
		shortTitle: func(width int) string {
			if a := p.approval; a != nil && a.Tool != nil && text.Width(a.Title) > width {
				return statusLineText(a.Tool.Name)
			}
			return ""
		},
		hiddenAnswer: func(width int) string {
			if c := p.approvalPane.choice; c != nil && !c.rows.shows(c.Selected()) {
				return strings.ToLower(c.action().compact(c.edited, width))
			}
			return ""
		},
		footer: func(space image.Point) string {
			if c := p.approvalPane.choice; c != nil {
				return c.scopeLabel(space.X, p.theme.Glyphs.Taken)
			}
			return ""
		},
		write: func(event input.Event) bool {
			return p.approval != nil && p.write(p.approvalDialog.Dialog, p.approvalPane.choice.rows, event)
		},
		leave: func() {
			if leave := p.approvalPane.leave; leave != nil {
				leave()
			}
		},
	})
	return p
}

// Only a deliberate decision may resolve the first unanswered request.
// Later fields and requests already have a previous step to return to.
func (p *interruptPrompts) canGoBack() bool {
	return p.review != nil && p.review.current > 0 || p.questionnaire != nil && p.questionnaire.current > 0
}

func (p *interruptPrompts) returnToForm(dialog *base.Dialog) {
	switch {
	case p.canGoBack():
		p.leaving = []string{"back"}
	case p.leaveReview != nil:
		p.leaving = []string{"dashboard"}
	case p.stack.hasModal() || p.shell.PromptFocused() && !p.shell.promptIdle():
		p.leaving = []string{"back"}
	default:
		p.leaving = []string{"read chat", "chat"}
	}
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
			warnFailed(p.notices, "focus the conversation", err)
		}
	}
}

type reviewShortcut struct {
	dialog *base.Dialog
	itemID string
	label  string
}

func (s reviewShortcut) hint(key string, room int) string {
	if key == "" {
		return s.label
	}
	return fitPromptLabel(room, key+" "+s.label, key+" open", s.label, key)
}

func (p *interruptPrompts) shortcut() reviewShortcut {
	switch {
	case p == nil:
		return reviewShortcut{}
	case p.approval != nil && !p.approvalDialog.Open():
		// One approval dialog serves multiple items in a review.
		return reviewShortcut{p.approvalDialog.Dialog, p.approval.ItemID, "approval"}
	case p.questionnaire != nil && p.questionnaire.sheet != nil && !p.questionnaire.sheet.Open():
		return reviewShortcut{p.questionnaire.sheet.Dialog, p.questionnaire.request.Target().ItemID, "question"}
	default:
		return reviewShortcut{}
	}
}

func (p *interruptPrompts) parked() bool {
	return p.shortcut().dialog != nil
}

// sheet is the form of the current step.
func (p *interruptPrompts) sheet() *decisionSheet {
	switch {
	case p.approval != nil:
		return p.approvalDialog
	case p.questionnaire != nil:
		return p.questionnaire.sheet
	case p.summary != nil:
		return p.summary.sheet
	default:
		return nil
	}
}

func (p *interruptPrompts) resumeReview(shown reviewShortcut) {
	if shown.dialog != nil && shown == p.shortcut() {
		p.returnToForm(shown.dialog)
	}
}

func (p *interruptPrompts) requestLabel(room int) string {
	// A few cells next to a review shortcut can identify the risk,
	// but an ellipsis alone says nothing about the request.
	const preview = 6
	if p.questionnaire != nil {
		if room < preview {
			return ""
		}
		if _, ok := p.questionnaire.request.(conversation.PlanReview); ok {
			return p.questionnaire.Title()
		}
		return statusLineText(p.questionnaire.Current().field.Prompt)
	}
	label := p.approvalPane.title
	if p.approvalOverride != nil {
		return fitPromptLabel(room, statusLineText(label+" · edited arguments"), "edited arguments", "edited")
	}
	if call := p.approval.Tool; call != nil {
		_, total := p.review.Position()
		named := call.Command != "" || call.Builtin().Category() == builtin.CategoryEdit
		switch {
		case named && total == 1:
			label = toolLabel(*call)
		case named:
			label += " · " + toolLabel(*call)
		case call.Path != "":
			label += " · " + call.Path
		}
	}
	risk := string(p.approval.Risk)
	if room < text.Width(risk+" risk · ")+preview {
		return fitPromptLabel(room, risk+" risk", risk)
	}
	return statusLineText(risk + " risk · " + label)
}

func (p *interruptPrompts) restoreDraftFocus() {
	if p.stack.hasModal() {
		return
	}
	if err := p.shell.FocusPrompt(); err != nil {
		warnFailed(p.notices, "focus the prompt", err)
	}
}

func (p *interruptPrompts) decline() {
	switch {
	case p.approval != nil:
		deny := approvalAction{decision: protocol.DecisionDeny}
		p.acceptAnswer(deny.answer(p.approvalPane.reason.Text(), nil))
	case p.questionnaire != nil:
		p.cancelQuestionnaire()
	case p.summary != nil:
		p.abort(interruptReviewCancellationReason)
	}
}

func (p *interruptPrompts) adopt(review *interruptReview) {
	p.dismiss()
	p.review = review
}

func (p *interruptPrompts) release() {
	p.review = nil
}

func (p *interruptPrompts) abort(reason string) {
	p.suspend()
	p.run.abortRun(reason)
}

func (p *interruptPrompts) dismiss() {
	if p.reader.showing(&p.details) {
		p.reader.dismiss()
	}
	p.closeForm()
	p.review = nil
}

// suspend clears the page of requests that still wait. They open again with
// what the user has entered.
func (p *interruptPrompts) suspend() {
	review := p.review
	p.dismiss()
	if review != nil {
		p.held.hold(review)
	}
}

func (p *interruptPrompts) closeForm() {
	if p.approval != nil {
		p.review.approvals[p.approval.ItemID] = approvalEntry{
			p.approvalPane.choice.action(), p.approvalPane.reason.Text(), p.approvalOverride,
		}
		p.closeApproval()
	}
	if review := p.questionnaire; review != nil {
		review.responses = review.collect()
		p.review.questionnaires[review.request.Target().ItemID] = review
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
	review, err := p.held.open(interrupts)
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
	if approval, ok := decision.Interrupt.(conversation.Approval); ok {
		p.prepareApproval(approval, decision.Answer)
	} else {
		p.prepareQuestion(decision.Interrupt, decision.Answer)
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
