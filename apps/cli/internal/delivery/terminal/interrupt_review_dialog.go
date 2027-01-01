package terminal

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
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
	sheet *control.Sheet
	form  *questionForm
}

func (p *interruptPrompts) openInterruptSummary() {
	review := p.review
	if review == nil || !review.Reviewing() {
		return
	}
	form := &questionForm{}
	p.offer(form, questionResponse{taken: []questionChoice{submitReview}}, []questionOption{
		{label: "Submit all decisions", value: submitReview},
		{label: "Go back and edit", value: editReview},
		{label: "Cancel the run", value: cancelReview},
	})
	summary := &reviewSummary{form: form}
	current := func() bool { return p.review == review && p.summary == summary }
	form.Form = kit.NewForm(kit.FormConfig{
		Behavior: base.FormConfig{
			Keys: p.keys, Fields: []*base.Field{form.field},
			Submit: func(base.SubmissionID) (scene.ActionState, error) {
				if !current() {
					return scene.Unchanged, nil
				}
				return scene.Applied, p.settleReview(form.single.Value())
			},
		},
		Scope: p.Theme.Scope(),
	})
	form.pane = control.NewContentForm(p.Theme, p.reviewContent(review), form.Form)
	summary.sheet = p.newDecisionSheet(decisionSheetConfig{
		title: "Review decisions", content: form.pane.Element(), form: func() *kit.Form { return form.Form },
		footer: form.pane.Footer, hiddenAnswer: form.hiddenAnswer,
		keys:  func(key input.Key) bool { return p.questionKey(form, key) },
		hints: form.pane.Hints,
		leave: func() {
			if current() {
				p.backInterrupt()
			}
		},
	})
	p.summary = summary
	p.returnToForm(summary.sheet)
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
	if failure := review.submissionFailure; failure != "" {
		content = kit.Stack{kit.NewParagraph(failure, p.Theme.Danger)}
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
		case conversation.PlanReview:
			answer, _ := decision.Answer.(conversation.PlanAnswer)
			content = append(content, p.reviewedPlan(request, answer)...)
		}
	}
	return content
}

func (p *interruptPrompts) reviewedApproval(request conversation.Approval, answer conversation.ApprovalAnswer) kit.Stack {
	label, edited := request.Title, answer.ArgumentOverride != nil
	var arguments string
	if request.Tool != nil && request.Tool.Builtin() != "" {
		label = toolLabel(*request.Tool)
	}
	if edited {
		arguments = string(answer.ArgumentOverride.JSON())
		if request.Tool != nil {
			if request.Tool.Builtin() == builtin.Shell {
				if command := invocationPreview(builtin.Shell, answer.ArgumentOverride.JSON()); len(command) > 0 {
					label, arguments = shellCommandLabel(command[0].Text), ""
				}
			}
		}
	}
	verdict := approvalAction{decision: answer.Decision, remember: answer.Remember}.heading(p.Theme, edited)
	content := kit.Stack{p.reviewedRequest(label), reviewedAnswer(text.NewBlock(text.BlockConfig{Lines: []text.Line{verdict}, Wrap: true}))}
	for _, detail := range []string{arguments, strings.TrimSpace(answer.Reason)} {
		if detail != "" {
			content = append(content, reviewedAnswer(kit.NewParagraph(detail, p.Theme.Text)))
		}
	}
	return content
}

func (p *interruptPrompts) reviewedQuestion(request conversation.Question, answer conversation.QuestionAnswer) kit.Stack {
	if len(request.Fields) == 0 {
		verdict := "Accepted"
		if answer.Declined {
			verdict = "Declined"
		}
		return kit.Stack{p.reviewedRequest(request.Asker.Message), reviewedAnswer(kit.NewParagraph(verdict, p.Theme.Text))}
	}
	content := make(kit.Stack, 0, 2*len(request.Fields))
	for index, field := range request.Fields {
		given, style := "Declined", p.Theme.Muted
		if !answer.Declined {
			given = "Skipped"
			if words := format.Answer(answer.Values[index]); words != "" {
				given, style = words, p.Theme.Text
			}
		}
		content = append(content, p.reviewedRequest(field.Prompt), reviewedAnswer(kit.NewParagraph(given, style)))
	}
	return content
}

func (p *interruptPrompts) reviewedPlan(request conversation.PlanReview, answer conversation.PlanAnswer) kit.Stack {
	chosen := slices.IndexFunc(planOptions, func(option questionOption) bool { return option.value.value == string(answer.Decision) })
	given := strings.Join(nonEmptyStrings([]string{planOptions[chosen].label, answer.Reason}), format.Separator)
	return kit.Stack{p.reviewedRequest(request.Heading()), reviewedAnswer(kit.NewParagraph(given, p.Theme.Text))}
}

func (p *interruptPrompts) reviewedRequest(label string) grid.Drawable {
	return kit.Label{Text: reading.OneLine(label), Style: p.Theme.Muted, Ellipsis: p.Theme.Glyphs.Ellipsis}
}

func reviewedAnswer(body grid.Drawable) grid.Drawable {
	return kit.Indent{Body: body, Left: 2}
}
