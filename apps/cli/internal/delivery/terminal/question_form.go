package terminal

import (
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const (
	questionDescriptionMinColumns = 20

	otherAnswer  keymap.Action = "other"
	toggleAnswer keymap.Action = "toggle"
)

// questionForm holds the controls for the visible question. Exactly one of
// single and multiple exists when the question offers choices.
type questionForm struct {
	*kit.Form
	pane     *confirmationContentPane
	single   *base.Select[questionChoice]
	multiple *base.MultiSelect[questionChoice]
	// words is a free answer, or what the user adds to a choice. Writing them
	// selects the worded choice, so they are never typed and then left behind.
	// The remarked choice can carry them too.
	words            *base.Editor
	worded, remarked questionChoice
	fields           []*base.Field
}

func (p *interruptPrompts) newQuestionForm(review *questionnaire) (*questionForm, error) {
	response, options := review.Current(), review.options()
	form := &questionForm{}
	placeholder, words := "", ""
	switch response.field.Kind {
	case conversation.QuestionText:
		placeholder, words = "Leave empty to skip", response.text
	case conversation.QuestionSingle:
		form = p.singleChoiceForm(options, response.single)
	case conversation.QuestionMulti:
		form.multiple = base.NewMultiSelect(base.MultiSelectConfig[questionChoice]{
			Initial: response.multiple, OptionsConfig: base.OptionsConfig[questionChoice]{
				Items: numberedChoices(options), Keys: reviewListKeys(base.DefaultMultiSelectKeys()), Row: p.questionRow(options, "[ ]", "[x]"),
			},
		})
		form.fields = []*base.Field{base.NewField(base.FieldConfig{Control: form.multiple})}
	default:
		return nil, errors.New("runtime returned an unsupported question field kind")
	}
	switch {
	case review.question.Plan != nil:
		placeholder, words = "Describe the changes you want", review.responses[1].text
		form.worded = review.planDecision(protocol.DecisionRequestChanges)
		form.remarked = review.planDecision(protocol.DecisionRejectPlan)
	case response.field.AllowCustom:
		placeholder, words = "Your own answer", response.custom
		form.worded = customQuestionChoice()
	}
	if placeholder != "" {
		editor, field := lineField("", base.EditorConfig{Placeholder: placeholder, Initial: words, Clipboard: p.clipboard}, nil)
		editor.Session().Subscribe(func(base.ChangeMap) { form.adoptWords() })
		form.words, form.fields = editor, append(form.fields, field)
	}
	return form, nil
}

func (p *interruptPrompts) singleChoiceForm(options []questionOption, initial questionChoice) *questionForm {
	choice := base.NewSelect(base.SelectConfig[questionChoice]{Initial: initial, OptionsConfig: base.OptionsConfig[questionChoice]{
		Items: numberedChoices(options), Keys: reviewListKeys(base.DefaultListKeys()),
		Row: p.questionRow(options, p.theme.Glyphs.Free, p.theme.Glyphs.Taken),
	}})
	return &questionForm{single: choice, fields: []*base.Field{base.NewField(base.FieldConfig{Control: choice})}}
}

func numberedChoices(options []questionOption) []base.Option[questionChoice] {
	choices := make([]base.Option[questionChoice], len(options))
	for index, option := range options {
		choices[index] = base.Option[questionChoice]{Label: numberedLabel(index, option.label), Value: option.value}
	}
	return choices
}

func (f *questionForm) hints() []keymap.Action {
	hints := []keymap.Action{base.Submit}
	if f.multiple != nil {
		hints = append(hints, toggleAnswer)
	}
	if f.worded == customQuestionChoice() {
		hints = append(hints, otherAnswer)
	}
	return append(hints, reviewHints()[1:]...)
}

func (f *questionForm) choosing() bool {
	return f.single != nil && f.single.Element().Focused() || f.multiple != nil && f.multiple.Element().Focused()
}

func (f *questionForm) chooseNumber(index int) {
	if f.single != nil {
		chooseNumber(f.single, index)
	} else if index < f.multiple.Len() {
		f.multiple.Select(index)
		f.multiple.Toggle()
	}
}

// adoptWords selects the worded choice once there are words for it.
func (f *questionForm) adoptWords() {
	if f.worded != (questionChoice{}) && strings.TrimSpace(f.words.Text()) != "" && !f.takesWords() {
		f.choose(f.worded)
	}
}

// choose selects a choice, or adds it to the ones already taken.
func (f *questionForm) choose(choice questionChoice) {
	if f.single != nil {
		f.single.Choose(choice)
	} else if taken := f.multiple.Taken(); !slices.Contains(taken, choice) {
		f.multiple.SetTaken(append(taken, choice))
	}
}

// takesWords reports whether text typed on the selected choice belongs to the
// words below it.
func (f *questionForm) takesWords() bool {
	if f.single == nil || f.words == nil {
		return false
	}
	chosen := f.single.Value()
	return chosen == f.worded || chosen == f.remarked
}

// lacksWords reports whether the answer cannot be sent before words are written.
func (f *questionForm) lacksWords() bool {
	if f.words == nil || f.worded == (questionChoice{}) || strings.TrimSpace(f.words.Text()) != "" {
		return false
	}
	if f.multiple != nil {
		return slices.Contains(f.multiple.Taken(), f.worded)
	}
	return f.single.Value() == f.worded
}

// Blank rows give way before choices do. One row always remains for the
// question itself.
func (f *questionForm) fit(width, rows int) {
	total := 0
	show := func(int) {}
	if f.single != nil {
		total, show = f.single.Len(), f.single.SetMaxRows
	} else if f.multiple != nil {
		total, show = f.multiple.Len(), f.multiple.SetMaxRows
	}
	space := func(gap int) {
		f.pane.gap = gap
		f.Controller().SetGap(gap)
	}
	space(1)
	show(total)
	if f.pane.HeightForWidth(width) > rows {
		space(0)
	}
	const question = 1 + contentFooterRows
	if excess := f.HeightForWidth(width) + question - rows; excess > 0 && total > 0 {
		show(max(1, total-excess))
	}
}

// questionRow aligns the descriptions, so the choices compare down one column.
func (p *interruptPrompts) questionRow(options []questionOption, free, taken string) base.RowPainter[base.Option[questionChoice]] {
	theme := p.theme
	descriptions := make(map[questionChoice]string, len(options))
	labels := 0
	for index, option := range options {
		descriptions[option.value] = statusLineText(option.description)
		labels = max(labels, text.Width(numberedLabel(index, option.label)))
	}
	return func(view base.RowView, row base.Row[base.Option[questionChoice]]) {
		style, quiet, mark := view.Band(row.Selected), theme.Muted, free
		if row.Taken {
			mark = taken
		}
		if row.Selected {
			quiet = style
		}
		const gap = 2
		width, _ := view.Size()
		label := text.Of(mark+" "+row.Item.Label, style)
		if description := descriptions[row.Item.Value]; description != "" {
			column := max(min(text.Width(mark)+1+labels, width/2), label.Width()) + gap
			if width-column >= questionDescriptionMinColumns {
				text.Of(description, quiet).Truncate(width-column, theme.Glyphs.Ellipsis).Draw(view.View, column, 0)
			}
		}
		label.Truncate(width, theme.Glyphs.Ellipsis).Draw(view.View, 0, 0)
	}
}
