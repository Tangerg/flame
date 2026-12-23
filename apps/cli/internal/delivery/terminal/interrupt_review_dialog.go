package terminal

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const interruptReviewCancellationReason = "interrupts canceled during terminal review"

var (
	submitReview = offeredQuestionChoice("submit")
	editReview   = offeredQuestionChoice("edit")
	cancelReview = offeredQuestionChoice("cancel")
)

// reviewSummary asks for the last confirmation before a group of decisions is
// sent together.
type reviewSummary struct {
	sheet decisionSheet
	form  *questionForm
}

func (p *interruptPrompts) openInterruptSummary() {
	review := p.review
	if review == nil || !review.Reviewing() {
		return
	}
	summary := &reviewSummary{form: &questionForm{}}
	current := func() bool { return p.review == review && p.summary == summary }
	form := summary.form
	form.single = p.singleChoice([]questionOption{
		{label: "Submit all decisions", value: submitReview},
		{label: "Go back and edit", value: editReview},
		{label: "Cancel the run", value: cancelReview},
	}, submitReview)
	form.Form = kit.NewForm(kit.FormConfig{
		Behavior: base.FormConfig{
			Keys: p.keys, Fields: form.fields(),
			Submit: func(base.SubmissionID) (scene.ActionState, error) {
				if !current() {
					return scene.Unchanged, nil
				}
				chosen, _ := form.single.Chosen()
				return scene.Applied, p.settleReview(chosen.Value)
			},
		},
		Scope: hintTheme(p.theme).Scope(), Glyphs: p.glyphs, Hints: []keymap.Action{base.Submit, "back"},
	})
	form.pane = newConfirmationContent(p.theme, p.reviewContent(review), form.Form)
	summary.sheet = p.newDecisionSheet(base.DialogConfig{
		Title: "Review decisions", Content: form.pane.Element(),
		CloseRequest: func() {
			if current() {
				p.backInterrupt()
			}
		},
		Preview: func(event scene.Event) scene.EventResult {
			return event.Result(p.reviewInput(form.Controller(), event.Input(), form))
		},
	})
	p.summary = summary
	p.returnToForm(summary.sheet.Dialog)
}

func (p *interruptPrompts) settleReview(choice questionChoice) error {
	switch choice {
	case submitReview:
		review := p.review
		p.closeForm()
		p.run.resumeInterrupts(review)
	case editReview:
		p.backInterrupt()
	case cancelReview:
		p.abort(interruptReviewCancellationReason)
	default:
		return fmt.Errorf("interrupt review choice %q is invalid", choice.value)
	}
	return nil
}

// reviewContent pairs each request with the answer it will receive.
func (p *interruptPrompts) reviewContent(review *interruptReview) kit.Stack {
	var content kit.Stack
	if failure := review.SubmissionFailure(); failure != "" {
		content = kit.Stack{kit.NewParagraph(failure, p.theme.Danger)}
	}
	for _, decision := range review.decisions {
		if len(content) > 0 {
			content = append(content, kit.Gap(1))
		}
		switch request := decision.Interrupt.(type) {
		case conversation.Approval:
			answer, _ := decision.Answer.(conversation.ApprovalAnswer)
			content = append(content, p.reviewedApproval(request, answer)...)
		case conversation.Question:
			answer, _ := decision.Answer.(conversation.QuestionAnswer)
			content = append(content, p.reviewedQuestion(request, answer)...)
		}
	}
	return content
}

func (p *interruptPrompts) reviewedApproval(request conversation.Approval, answer conversation.ApprovalAnswer) kit.Stack {
	label, edited := request.Title, answer.ArgumentOverride != nil
	var arguments string
	if request.Tool != nil && request.Tool.Command != "" {
		label = toolLabel(*request.Tool)
	}
	if edited {
		arguments = string(answer.ArgumentOverride.JSON())
		if request.Tool != nil {
			if command := invocationPreview(request.Tool.Builtin(), answer.ArgumentOverride.JSON()); command.Language == codeLanguageBash {
				label, arguments = shellCommandLabel(command.Text), ""
			}
		}
	}
	verdict := approvalAction{decision: answer.Decision, remember: answer.Remember}.heading(p.theme, edited)
	content := kit.Stack{p.reviewedRequest(label), reviewedAnswer(text.NewBlock(text.BlockConfig{Lines: []text.Line{verdict}, Wrap: true}))}
	for _, detail := range []string{arguments, strings.TrimSpace(answer.Reason)} {
		if detail != "" {
			content = append(content, reviewedAnswer(kit.NewParagraph(detail, p.theme.Text)))
		}
	}
	return content
}

func (p *interruptPrompts) reviewedQuestion(request conversation.Question, answer conversation.QuestionAnswer) kit.Stack {
	if request.Plan != nil {
		var given []string
		for _, values := range answer.Values {
			given = append(given, values...)
		}
		return kit.Stack{p.reviewedRequest(request.Title), reviewedAnswer(kit.NewParagraph(strings.Join(given, format.Separator), p.theme.Text))}
	}
	content := make(kit.Stack, 0, 2*len(request.Fields))
	for index, field := range request.Fields {
		given, style := "Skipped", p.theme.Muted
		if index < len(answer.Values) && len(answer.Values[index]) > 0 {
			given, style = strings.Join(answer.Values[index], ", "), p.theme.Text
		}
		content = append(content, p.reviewedRequest(field.Prompt), reviewedAnswer(kit.NewParagraph(given, style)))
	}
	return content
}

func (p *interruptPrompts) reviewedRequest(label string) grid.Drawable {
	return kit.Label{Text: statusLineText(label), Style: p.theme.Muted, Ellipsis: p.glyphs.Ellipsis}
}

func reviewedAnswer(body grid.Drawable) grid.Drawable {
	return kit.Indent{Body: body, Left: 2}
}
