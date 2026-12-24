package terminal

import (
	"errors"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const questionDescriptionMinColumns = 20

// questionForm holds the controls for the visible question. Exactly one of
// single and multiple exists when the question offers choices.
type questionForm struct {
	*kit.Form
	pane     *confirmationContentPane
	field    *base.Field
	options  []questionOption
	choices  *wordedChoices
	single   *base.Select[questionChoice]
	multiple *base.MultiSelect[questionChoice]
	// words is a free answer, or what the user adds to a choice. They stand on
	// the row of the worded choice and take it, so they are never typed and
	// then left behind. The remarked choice can carry them too.
	words            *base.Editor
	worded, remarked questionChoice
}

func (p *interruptPrompts) newQuestionForm(review *questionnaire) (*questionForm, error) {
	response := review.Current()
	form := &questionForm{}
	line := base.EditorConfig{SingleLine: true, Clipboard: p.clipboard}
	switch {
	case review.question.Plan != nil:
		line.Placeholder, line.Initial = "Describe the changes you want", review.responses[1].text
		form.worded = review.planDecision(protocol.DecisionRequestChanges)
		form.remarked = review.planDecision(protocol.DecisionRejectPlan)
	case response.field.Kind == conversation.QuestionText:
		line.Placeholder, line.Initial = "Leave empty to skip", response.text
		answer := kit.NewEditor(kit.EditorConfig{Behavior: line, Scope: p.theme.Scope(), Prompt: kit.Glyphs.Prompt})
		form.words, form.field = answer.Controller(), base.NewField(base.FieldConfig{Control: promptedAnswer{answer}})
		return form, nil
	case response.field.AllowCustom:
		line.Placeholder, line.Initial = "Your own answer", response.custom
		form.worded = customQuestionChoice()
	}
	switch response.field.Kind {
	case conversation.QuestionSingle, conversation.QuestionMulti:
	default:
		return nil, errors.New("runtime returned an unsupported question field kind")
	}
	if form.worded != (questionChoice{}) {
		line.Look = p.theme
		form.words = base.NewEditor(line)
		form.words.Session().Subscribe(func(base.ChangeMap) { form.adoptWords() })
	}
	p.offer(form, response, review.options())
	return form, nil
}

// promptedAnswer marks where a question without choices is answered.
type promptedAnswer struct{ *kit.Editor }

func (a promptedAnswer) Revision() uint64 { return a.Controller().Revision() }

// offer lists the options of a question. What follows their labels shares a
// column, so the choices compare down one.
func (p *interruptPrompts) offer(form *questionForm, response *questionResponse, options []questionOption) {
	keys, free, taken := base.DefaultListKeys(), p.theme.Glyphs.Free, p.theme.Glyphs.Taken
	multiple := response.field.Kind == conversation.QuestionMulti
	if multiple {
		keys, free, taken = base.DefaultMultiSelectKeys(), "[ ]", "[x]"
	}
	items, widest := make([]base.Option[questionChoice], len(options)), 0
	for index, option := range options {
		items[index] = base.Option[questionChoice]{Label: numberedLabel(index, option.label), Value: option.value}
		widest = max(widest, text.Width(items[index].Label))
	}
	mark := text.Width(taken) + 1
	rows := &wordedChoices{words: form.words, wordsRow: form.wordsRow, label: func(row, width int) int {
		return mark + max(min(widest, width/2-mark), text.Width(items[row].Label))
	}}
	config := base.OptionsConfig[questionChoice]{
		Items: items, Keys: reviewListKeys(keys), Look: p.theme, Row: p.questionRow(rows, options, free, taken),
	}
	if multiple {
		form.multiple = base.NewMultiSelect(base.MultiSelectConfig[questionChoice]{Initial: response.multiple, OptionsConfig: config})
		rows.choiceRows = form.multiple
	} else {
		form.single = base.NewSelect(base.SelectConfig[questionChoice]{Initial: response.single, OptionsConfig: config})
		rows.choiceRows = form.single
	}
	rows.mount()
	form.options, form.choices, form.field = options, rows, base.NewField(base.FieldConfig{Control: rows})
}

func (p *interruptPrompts) questionRow(rows *wordedChoices, options []questionOption, free, taken string) base.RowPainter[base.Option[questionChoice]] {
	theme := p.theme
	return func(view base.RowView, row base.Row[base.Option[questionChoice]]) {
		width, _ := view.Size()
		view = rows.labelView(view, row.At)
		style, quiet, mark := view.Band(row.Selected), theme.Muted, free
		if row.Taken {
			mark = taken
		}
		if row.Selected {
			quiet = style
		}
		room, _ := view.Size()
		if column := rows.label(row.At, width) + choiceGap; room-column >= questionDescriptionMinColumns {
			description := text.Of(statusLineText(options[row.At].description), quiet)
			description.Truncate(room-column, theme.Glyphs.Ellipsis).Draw(view.View, column, 0)
		}
		text.Of(mark+" "+row.Item.Label, style).Truncate(room, theme.Glyphs.Ellipsis).Draw(view.View, 0, 0)
	}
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

// wordsRow is the row of the choice that the words go with.
func (f *questionForm) wordsRow() int {
	choice := f.worded
	if f.single != nil && f.single.Value() == f.remarked {
		choice = f.remarked
	}
	return slices.IndexFunc(f.options, func(option questionOption) bool { return option.value == choice })
}

// adoptWords takes the worded one of several choices once there are words for
// it.
func (f *questionForm) adoptWords() {
	if f.multiple == nil || strings.TrimSpace(f.words.Text()) == "" {
		return
	}
	if taken := f.multiple.Taken(); !slices.Contains(taken, f.worded) {
		f.multiple.SetTaken(append(taken, f.worded))
	}
}

// lacksWords reports whether the answer cannot be sent before words are written.
func (f *questionForm) lacksWords() bool {
	if f.worded == (questionChoice{}) || strings.TrimSpace(f.words.Text()) != "" {
		return false
	}
	if f.multiple != nil {
		return slices.Contains(f.multiple.Taken(), f.worded)
	}
	return f.single.Value() == f.worded
}

// fit leaves a row for the question itself before it hides choices.
func (f *questionForm) fit(width, rows int) (complete bool) {
	wanted := f.pane.HeightForWidth(width)
	if f.choices == nil {
		return wanted <= rows
	}
	shown := f.choices.HeightForWidth(width)
	if wanted-shown+f.choices.Len() <= rows {
		f.choices.fit(f.choices.Len())
		return true
	}
	const question = 1 + contentFooterRows
	f.choices.fit(rows - question - (f.HeightForWidth(width) - shown))
	return false
}
