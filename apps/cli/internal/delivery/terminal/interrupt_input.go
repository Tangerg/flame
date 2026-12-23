package terminal

import (
	"fmt"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const reviewDetails keymap.Action = "details"

func numberedOptions[T any](options []base.Option[T]) []base.Option[T] {
	for i := range options {
		options[i].Label = numberedLabel(i, options[i].Label)
	}
	return options
}

func numberedLabel(index int, label string) string {
	if index >= 9 {
		return label
	}
	return fmt.Sprintf("%d. %s", index+1, label)
}

func reviewListKeys(keys *keymap.Map) *keymap.Map {
	keys.Bind(base.SelectNext, input.Chord{Rune: 'j'})
	keys.Bind(base.SelectPrev, input.Chord{Rune: 'k'})
	return keys
}

func (p *interruptPrompts) reviewInput(form *base.Form, event input.Event, question *questionForm) bool {
	if question != nil {
		question.follow()
	}
	key, ok := event.(input.Key)
	if !ok || key.Transition != input.Press {
		return false
	}
	if p.approval != nil && p.approvalPane.form != nil && form == p.approvalPane.form.Controller() {
		scroll := p.approvalPane.view.Controller().Scroll()
		switch {
		case key.Is(input.PageUp, 0):
			scroll.Pages(-1)
			return true
		case key.Is(input.PageDown, 0):
			scroll.Pages(1)
			return true
		case key.Is(input.Home, input.Ctrl):
			scroll.ToTop()
			return true
		case key.Is(input.End, input.Ctrl):
			scroll.ToBottom()
			return true
		case key.IsRune('r', input.Ctrl) && form.Focused() == p.approvalPane.choice && p.approvalOverride != nil:
			p.reviewArguments(nil)
			return true
		}
	}
	action, _ := form.Keys().ActionFor(key)
	if action == reviewDetails {
		p.showReviewDetails()
		return true
	}
	typed := key.Typed()
	numbered := len(typed) == 1 && typed[0] >= '1' && typed[0] <= '9'
	// A number changes the field only. Submission still goes through the form.
	if question != nil {
		switch {
		case !question.choosing():
			return false
		case numbered:
			question.chooseNumber(int(typed[0] - '1'))
			return true
		}
		return p.questionInput(question, action, key)
	}
	field, ok := form.Focused().(*approvalChoices)
	switch {
	case !ok:
		return false
	case numbered:
		field.chooseNumber(int(typed[0] - '1'))
		return true
	}
	return p.approvalInput(field, key)
}

// questionInput moves to the words when the choice needs them or the user
// starts to write.
func (p *interruptPrompts) questionInput(question *questionForm, action keymap.Action, key input.Key) bool {
	var write bool
	switch typed := key.Typed(); {
	case action == base.Submit:
		if !question.lacksWords() {
			return false
		}
	case action == otherAnswer && question.worded == customQuestionChoice():
		question.choose(question.worded)
	case question.takesWords() && typed != "" && typed != " " && typed != "j" && typed != "k":
		write = true
	default:
		return false
	}
	if err := question.words.Element().RequestFocusFirst(); err != nil {
		p.run.message("could not focus the answer: " + err.Error())
		return true
	}
	return !write || question.words.Handle(key)
}

func (p *interruptPrompts) approvalInput(field *approvalChoices, key input.Key) bool {
	selected, ok := field.Current()
	if !ok {
		return false
	}
	if key.Mods == 0 && (key.Code == input.Left || key.Code == input.Right) {
		next := field.Selected()
		if key.Code == input.Left {
			next--
		} else {
			next++
		}
		if option, ok := field.At(next); ok && option.Value.decision == selected.Value.decision {
			field.Select(next)
		}
		return true
	}
	switch key.Typed() {
	case "e":
		p.openApprovalArgumentEditor()
		return true
	case "", "j", "k":
		return false
	}
	if selected.Value.decision != protocol.DecisionDeny {
		return false
	}
	reason := p.approvalPane.reason
	if err := reason.Element().RequestFocusFirst(); err != nil {
		p.run.message("could not focus denial feedback: " + err.Error())
		return true
	}
	return reason.Handle(key)
}

func chooseNumber[T any](field *base.Select[T], index int) {
	if options := field.Options(); index < len(options) {
		field.Choose(options[index].Value)
	}
}

func (p *interruptPrompts) showReviewDetails() {
	if p.approval != nil {
		summary := toolSection{Title: approvalRisk(p.approval.Risk), Style: toolSectionParagraph, Text: p.approvalSummary()}
		p.reader.open(&p.details, readerDocument{
			Title:    p.approvalPane.title,
			Detail:   "Pending · " + p.approvalPane.decision().String(),
			Sections: append([]toolSection{summary}, p.approvalPane.preview.sections...),
		})
		return
	}
	if p.questionnaire == nil {
		return
	}
	review := p.questionnaire
	body := p.questionContent(review)
	for index, option := range review.options() {
		if index == 0 {
			body = append(body, kit.Gap(1))
		}
		number := text.Of(numberedLabel(index, ""), p.theme.Muted)
		body = append(body, newMarkedText(number, option.label, p.theme.Text))
		if option.description != "" {
			body = append(body, kit.Indent{Body: kit.NewParagraph(option.description, p.theme.Muted), Left: number.Width()})
		}
	}
	p.reader.open(&p.details, readerDocument{Title: review.Title(), body: body, prose: true})
}
