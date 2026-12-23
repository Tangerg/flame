package terminal

import (
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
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
	words            *base.Text
	worded, remarked questionChoice
	read             uint64
}

func (p *interruptPrompts) newQuestionForm(review *questionnaire) (*questionForm, error) {
	form, response := &questionForm{}, review.Current()
	options := review.options()
	placeholder, words := "", ""
	switch response.field.Kind {
	case conversation.QuestionText:
		placeholder, words = "Leave empty to skip", response.text
	case conversation.QuestionSingle:
		form.single = p.singleChoice(options, response.single)
	case conversation.QuestionMulti:
		form.multiple = base.NewMultiSelect(base.MultiSelectConfig[questionChoice]{
			Initial: response.multiple, Options: numberedChoices(options), Same: base.Equal[questionChoice],
			Keys: reviewListKeys(base.DefaultMultiSelectKeys()), Row: p.questionRow(options, "[ ]", "[x]"),
		})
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
		form.words = base.NewText(base.TextConfig{Placeholder: placeholder, Initial: words, Clipboard: p.clipboard})
		form.read = form.words.Revision()
	}
	return form, nil
}

func (p *interruptPrompts) singleChoice(options []questionOption, initial questionChoice) *base.Select[questionChoice] {
	return base.NewSelect(base.SelectConfig[questionChoice]{
		Initial: initial, Options: numberedChoices(options), Same: base.Equal[questionChoice],
		Keys: reviewListKeys(base.DefaultListKeys()), Row: p.questionRow(options, p.glyphs.Free, p.glyphs.Taken),
	})
}

func numberedChoices(options []questionOption) []base.Option[questionChoice] {
	choices := make([]base.Option[questionChoice], len(options))
	for index, option := range options {
		choices[index] = base.Option[questionChoice]{Label: numberedLabel(index, option.label), Value: option.value}
	}
	return choices
}

func (f *questionForm) fields() []base.Field {
	var fields []base.Field
	if f.single != nil {
		fields = append(fields, f.single)
	}
	if f.multiple != nil {
		fields = append(fields, f.multiple)
	}
	if f.words != nil {
		fields = append(fields, f.words)
	}
	return fields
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
	focused := f.Controller().Focused()
	return f.single != nil && focused == base.Field(f.single) || f.multiple != nil && focused == base.Field(f.multiple)
}

func (f *questionForm) chooseNumber(index int) {
	if f.single != nil {
		chooseNumber(f.single, index)
	} else if index < len(f.multiple.Options()) {
		f.multiple.Do(base.SelectFirst)
		for range index {
			f.multiple.Do(base.SelectNext)
		}
		f.multiple.Toggle()
	}
}

// follow applies edits to the words since the last call.
func (f *questionForm) follow() {
	if f.words == nil || f.words.Revision() == f.read {
		return
	}
	f.read = f.words.Revision()
	if f.worded == (questionChoice{}) || strings.TrimSpace(f.words.Text()) == "" {
		return
	}
	if !f.takesWords() {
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
	chosen, ok := f.single.Chosen()
	return ok && (chosen.Value == f.worded || chosen.Value == f.remarked)
}

// lacksWords reports whether the answer cannot be sent before words are written.
func (f *questionForm) lacksWords() bool {
	if f.words == nil || f.worded == (questionChoice{}) || strings.TrimSpace(f.words.Text()) != "" {
		return false
	}
	if f.multiple != nil {
		return slices.Contains(f.multiple.Taken(), f.worded)
	}
	chosen, _ := f.single.Chosen()
	return chosen.Value == f.worded
}

// Blank rows give way before choices do. One row always remains for the
// question itself.
func (f *questionForm) fit(width, rows int) {
	total := 0
	show := func(int) {}
	if f.single != nil {
		total, show = len(f.single.Options()), f.single.SetRows
	} else if f.multiple != nil {
		total, show = len(f.multiple.Options()), f.multiple.SetRows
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
func (p *interruptPrompts) questionRow(options []questionOption, free, taken string) base.ChoiceRow[questionChoice] {
	theme, glyphs := p.theme, p.glyphs
	descriptions := make(map[questionChoice]string, len(options))
	labels := 0
	for index, option := range options {
		descriptions[option.value] = statusLineText(option.description)
		labels = max(labels, text.Width(numberedLabel(index, option.label)))
	}
	return func(view grid.View, option base.Option[questionChoice], under, chosen bool, _ base.Look) {
		style, quiet, mark := theme.Text, theme.Muted, free
		if chosen {
			mark = taken
		}
		if under {
			style, quiet = theme.Selection, theme.Selection
			view.Fill(view.Bounds(), style)
		}
		const gap = 2
		width, _ := view.Size()
		label := text.Of(mark+" "+option.Label, style)
		if description := descriptions[option.Value]; description != "" {
			column := max(min(text.Width(mark)+1+labels, width/2), label.Width()) + gap
			if width-column >= questionDescriptionMinColumns {
				text.Of(description, quiet).Truncate(width-column, glyphs.Ellipsis).Draw(view, column, 0)
			}
		}
		label.Truncate(width, glyphs.Ellipsis).Draw(view, 0, 0)
	}
}
