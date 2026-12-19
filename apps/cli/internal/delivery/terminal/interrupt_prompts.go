package terminal

import (
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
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

	stack     *workspaceScene
	theme     kit.Theme
	glyphs    kit.Glyphs
	syntax    highlight.Renderer
	clipboard program.Clipboard

	review      *interruptReview
	keys        *keymap.Map
	shell       *shellView
	leaveReview func()
	reader      *readerSurface
	details     readerQuery

	approval         *conversation.Approval
	approvalOverride *conversation.ToolArgumentOverride
	approvalEditor   *contextEditorSession
	approvalPane     approvalPane
	approvalDialog   *base.Dialog

	questionnaire  *questionnaire
	questionDialog *base.Dialog
	reviewDialog   *base.Dialog
}

type interruptPromptsConfig struct {
	run         interruptRun
	editContext func(contextEditorRequest) *contextEditorSession
	remember    func() settings.RememberPreference
	stack       *workspaceScene
	theme       kit.Theme
	glyphs      kit.Glyphs
	syntax      highlight.Renderer
	clipboard   program.Clipboard
	shell       *shellView
	reader      *readerSurface
}

func newInterruptPrompts(cfg interruptPromptsConfig) *interruptPrompts {
	p := &interruptPrompts{
		run: cfg.run, editContext: cfg.editContext, remember: cfg.remember,
		shell: cfg.shell, reader: cfg.reader, keys: base.DefaultFormKeys(),
		stack: cfg.stack, theme: cfg.theme, glyphs: cfg.glyphs, syntax: cfg.syntax, clipboard: cfg.clipboard,
	}
	p.keys.Bind(reviewDetails, input.Ctrl.Rune('f'))
	p.keys.SetPressOnly(reviewDetails, true)
	p.approvalPane = approvalPane{
		theme: cfg.theme, glyphs: cfg.glyphs, detail: kit.NewParagraph("", cfg.theme.Text),
		inspect: p.showReviewDetails, notify: p.run.message,
	}
	p.approvalPane.initialize()
	p.setApprovalForm(approvalAction{decision: protocol.ApprovalApprove}, "")
	p.approvalDialog = cfg.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   "Tool approval",
			Content: p.approvalPane.Element(),
			Preview: func(event scene.Event) scene.EventResult {
				return event.Result(p.reviewInput(p.approvalPane.form.Controller(), event.Input(), nil))
			},
			CloseRequest: func() {
				if leave := p.approvalPane.leave; leave != nil {
					leave()
				}
			},
		},
		Scope:  cfg.theme.Scope(),
		Glyphs: cfg.glyphs,
		Where:  layout.Placement{Anchor: layout.Bottom, Height: 28},
		Fit:    true,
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
	return []keymap.Action{base.Submit, "read-chat", "back", "dashboard", reviewDetails}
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

func (p *interruptPrompts) parked() *base.Dialog {
	switch {
	case p.approval != nil && !p.approvalDialog.Open():
		return p.approvalDialog
	case p.questionDialog != nil && !p.questionDialog.Open():
		return p.questionDialog
	default:
		return nil
	}
}

type reviewShortcut struct {
	request *interruptReview
	label   string
}

func (p *interruptPrompts) shortcut() reviewShortcut {
	if p == nil || p.parked() == nil {
		return reviewShortcut{}
	}
	label := "approval"
	if p.questionnaire != nil {
		label = "question"
	}
	return reviewShortcut{p.review, label}
}

func (p *interruptPrompts) resumeReview(shown reviewShortcut) {
	if shown.request != nil && shown == p.shortcut() {
		p.returnToForm(p.parked())
	}
}

func (p *interruptPrompts) requestLabel() string {
	if p.questionnaire != nil {
		_, field, _ := p.questionnaire.Current()
		return statusLineText(field.Prompt)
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
		p.answerApproval(approvalAction{decision: protocol.ApprovalDeny})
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
	p.clearApprovalProjection()
	p.questionnaire = nil
	p.review = nil
	p.closeReviewDialog()
	p.run.abortRun(reason)
}

func (p *interruptPrompts) dismiss() {
	if p.reader.showing(&p.details) {
		p.reader.dismiss()
	}
	p.clearApprovalProjection()
	p.questionnaire = nil
	p.review = nil
	p.approvalDialog.Dismiss()
	if p.questionDialog != nil {
		p.questionDialog.Dismiss()
		p.questionDialog = nil
	}
	p.closeReviewDialog()
}

func (p *interruptPrompts) closeReviewDialog() {
	if p.reviewDialog != nil {
		p.reviewDialog.Dismiss()
		p.reviewDialog = nil
	}
}
