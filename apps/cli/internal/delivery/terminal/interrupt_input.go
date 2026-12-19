package terminal

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
)

const reviewDetails keymap.Action = "details"

func numberedOptions[T any](options []base.Option[T]) []base.Option[T] {
	for i := range min(9, len(options)) {
		options[i].Label = fmt.Sprintf("%d. %s", i+1, options[i].Label)
	}
	return options
}

func reviewListKeys(keys *keymap.Map) *keymap.Map {
	keys.Bind(base.SelectNext, input.Chord{Rune: 'j'})
	keys.Bind(base.SelectPrev, input.Chord{Rune: 'k'})
	return keys
}

func (p *interruptPrompts) reviewInput(form *base.Form, event input.Event, custom *base.Text) bool {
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
	if action, _ := form.Keys().ActionFor(key); action == reviewDetails {
		p.showReviewDetails()
		return true
	}
	if custom != nil && key.Typed() == "z" && form.Focused() != custom {
		other := customQuestionChoice()
		switch field := form.Focused().(type) {
		case *base.Select[questionChoice]:
			field.Choose(other)
		case *base.MultiSelect[questionChoice]:
			if values := field.Taken(); !slices.Contains(values, other) {
				field.SetTaken(append(values, other))
			}
		default:
			return false
		}
		if err := custom.Element().RequestFocusFirst(); err != nil {
			p.run.message("could not focus the custom answer: " + err.Error())
		}
		return true
	}

	typed := key.Typed()
	if len(typed) != 1 || typed[0] < '1' || typed[0] > '9' {
		if field, ok := form.Focused().(*base.Select[approvalAction]); ok {
			return p.approvalInput(field, key)
		}
		return false
	}
	index := int(typed[0] - '1')
	// A number changes the field only. Submission still goes through the form.
	switch field := form.Focused().(type) {
	case *base.Select[approvalAction]:
		chooseNumber(field, index)
	case *base.Select[questionChoice]:
		chooseNumber(field, index)
	case *base.MultiSelect[questionChoice]:
		if index < len(field.Options()) {
			field.Do(base.SelectFirst)
			for range index {
				field.Do(base.SelectNext)
			}
			field.Toggle()
		}
	default:
		return false
	}
	return true
}

func (p *interruptPrompts) approvalInput(field *base.Select[approvalAction], key input.Key) bool {
	selected, ok := field.Chosen()
	if !ok {
		return false
	}
	if key.Mods == 0 && (key.Code == input.Left || key.Code == input.Right) {
		options := field.Options()
		next := slices.IndexFunc(options, func(option base.Option[approvalAction]) bool { return option.Value == selected.Value })
		if key.Code == input.Left {
			next--
		} else {
			next++
		}
		if next >= 0 && next < len(options) && options[next].Value.decision == selected.Value.decision {
			field.Choose(options[next].Value)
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
	if selected.Value.decision != protocol.ApprovalDeny {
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
		summary := toolSection{Title: "Request", Style: toolSectionParagraph, Text: p.approval.Title + "\nRisk · " + string(p.approval.Risk) + "\n" + p.approvalSummary()}
		p.reader.open(&p.details, readerDocument{
			Title:    "Tool approval",
			Detail:   "Pending · " + p.approvalPane.decision().String(),
			Sections: append([]toolSection{summary}, p.approvalPane.preview.sections...),
		})
		return
	}
	if p.questionnaire == nil {
		return
	}
	_, field, ok := p.questionnaire.Current()
	if !ok {
		return
	}
	lines := []string{questionFieldLabel(field)}
	for _, option := range numberedOptions(questionOptions(field)) {
		lines = append(lines, option.Label)
	}
	p.reader.open(&p.details, readerDocument{
		Title:    p.questionnaire.Title(),
		Sections: []toolSection{{Title: "Question details", Style: toolSectionParagraph, Text: strings.Join(lines, "\n\n")}},
	})
}
