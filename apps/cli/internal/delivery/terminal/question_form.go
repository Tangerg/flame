package terminal

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

const questionDescriptionMinColumns = 20

// questionForm holds the controls for the visible question. Exactly one of
// single and multiple exists when the question offers choices.
type questionForm struct {
	*kit.Form
	pane     *control.ContentForm
	field    *base.Field
	options  []questionOption
	choices  *control.Choices
	single   *base.Select[questionChoice]
	multiple *base.MultiSelect[questionChoice]
	// words is a free answer, or what the user adds to a choice. Typing
	// selects the worded choice. The remarked choice can carry words too.
	words            *base.Editor
	worded, remarked questionChoice
}

func (p *interruptPrompts) newQuestionForm(review *questionnaire) *questionForm {
	response := review.Current()
	form := &questionForm{}
	line := base.EditorConfig{SingleLine: true, Clipboard: p.clipboard, Initial: response.words}
	_, plan := review.request.(conversation.PlanReview)
	switch {
	case plan:
		line.Placeholder = "Describe the changes you want"
		form.worded = offeredQuestionChoice(string(protocol.DecisionRequestChanges))
		form.remarked = offeredQuestionChoice(string(protocol.DecisionRejectPlan))
	case response.field.Kind == question.Text:
		if !response.field.Required {
			line.Placeholder = "Leave empty to skip"
		}
		answer := kit.NewEditor(kit.EditorConfig{Behavior: line, Scope: p.Theme.Scope(), Prompt: kit.Glyphs.Prompt})
		form.words, form.field = answer.Controller(), base.NewField(base.FieldConfig{Control: promptedAnswer{answer}})
		return form
	case response.field.AllowCustom:
		line.Placeholder = "Your own answer"
		line.SingleLine = false
		line.Keys = base.DefaultEditorKeys()
		line.Keys.Rebind(base.InsertNewline)
		line.Clipboard = answerClipboard{p.clipboard}
		line.Initial = text.SingleLine(line.Initial)
		form.worded = customQuestionChoice()
	}
	if form.worded != (questionChoice{}) {
		line.Look = p.Theme
		form.words = base.NewEditor(line)
		form.words.Session().Subscribe(func(base.ChangeMap) { form.adoptWords() })
	}
	p.offer(form, *response, review.options())
	return form
}

// Let the editor wrap long answers without turning a pasted line break
// into part of a choice.
type answerClipboard struct{ base.Clipboard }

func (c answerClipboard) Read(ctx context.Context, receive func(string, error)) error {
	return c.Clipboard.Read(ctx, func(s string, err error) { receive(text.SingleLine(s), err) })
}

// promptedAnswer marks where a question without choices is answered.
type promptedAnswer struct{ *kit.Editor }

func (a promptedAnswer) Revision() uint64 { return a.Controller().Revision() }

// offer lists the options of a question. What follows their labels shares a
// column, so the choices compare down one.
func (p *interruptPrompts) offer(form *questionForm, response questionResponse, options []questionOption) {
	keys, free, taken := base.DefaultListKeys(), p.Theme.Glyphs.Free, p.Theme.Glyphs.Taken
	multiple := response.field.Kind == question.Multi
	if multiple {
		keys, free, taken = base.DefaultMultiSelectKeys(), "[ ]", "[x]"
	}
	items, widest := make([]base.Option[questionChoice], len(options)), 0
	for index, option := range options {
		items[index] = base.Option[questionChoice]{Label: numberedLabel(index, option.label), Value: option.value}
		widest = max(widest, text.Width(items[index].Label))
	}
	mark := text.Width(taken) + 1
	rows := &control.Choices{Words: form.words, WordsRow: form.wordsRow, Label: func(row, width int) int {
		return mark + max(min(widest, width/2-mark), text.Width(items[row].Label))
	}}
	config := base.OptionsConfig[questionChoice]{
		Items: items, Keys: keys, Look: p.Theme, Row: p.questionRow(rows, options, free, taken),
	}
	if multiple {
		form.multiple = base.NewMultiSelect(base.MultiSelectConfig[questionChoice]{Initial: response.taken, OptionsConfig: config})
		rows.Options = form.multiple
		if form.words != nil {
			rows.Checked = form.customTaken
		}
		form.multiple.Subscribe(rows.Reveal)
	} else {
		form.single = base.NewSelect(base.SelectConfig[questionChoice]{Initial: response.taken[0], OptionsConfig: config})
		rows.Options = form.single
	}
	rows.Mount(p.Theme)
	form.options, form.choices, form.field = options, rows, base.NewField(base.FieldConfig{Control: rows})
}

func (p *interruptPrompts) questionRow(rows *control.Choices, options []questionOption, free, taken string) base.RowPainter[base.Option[questionChoice]] {
	theme := p.Theme
	return func(view base.RowView, row base.Row[base.Option[questionChoice]]) {
		width, _ := view.Size()
		view = rows.LabelView(view, row.At)
		style, quiet, mark := view.Band(row.Selected), theme.Muted, free
		if row.Taken {
			mark = taken
		}
		if row.Selected {
			quiet = style
		}
		room, _ := view.Size()
		if column := rows.Label(row.At, width) + control.ChoiceGap; room-column >= questionDescriptionMinColumns {
			description := text.Of(reading.OneLine(options[row.At].description), quiet)
			description.Truncate(room-column, theme.Glyphs.Ellipsis).Draw(view.View, column, 0)
		}
		text.Of(mark+" "+row.Item.Label, style).Truncate(room, theme.Glyphs.Ellipsis).Draw(view.View, 0, 0)
	}
}

func (f *questionForm) hiddenAnswer(width int) string {
	rows := f.choices
	if rows == nil || rows.MaxRows() >= rows.Len() {
		return ""
	}
	if f.single != nil && !rows.Shows(rows.Selected()) {
		label := reading.OneLine(f.options[rows.Selected()].label)
		if numbered := numberedLabel(rows.Selected(), label); text.Width(numbered) <= width || text.Width(label) > width {
			label = numbered
		}
		return text.Of(label, f.pane.Theme.Text).Truncate(width, f.pane.Theme.Glyphs.Ellipsis).String()
	}
	if f.multiple != nil {
		taken := f.multiple.Taken()
		for index, item := range f.options {
			if slices.Contains(taken, item.value) && !rows.Shows(index) {
				return fmt.Sprintf("submit (%d)", len(taken))
			}
		}
	}
	return ""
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

func (f *questionForm) customTaken() bool {
	return slices.Contains(f.multiple.Taken(), f.worded)
}

// lacksWords reports whether the answer cannot be sent before words are written.
func (f *questionForm) lacksWords() bool {
	if f.worded == (questionChoice{}) || strings.TrimSpace(f.words.Text()) != "" {
		return false
	}
	if f.multiple != nil {
		return f.customTaken()
	}
	return f.single.Value() == f.worded
}

// fit leaves a row for the question itself before it hides choices.
func (f *questionForm) fit(width, rows int) (complete bool) {
	wanted := f.pane.HeightForWidth(width)
	if f.choices != nil {
		shown := f.choices.Options.HeightForWidth(width)
		wanted += f.choices.Len() - shown
		if used, total := f.choices.AnswerHeight(width); used > 0 {
			wanted += total - used
			room := rows - wanted + total
			if wanted > rows {
				room += control.ContentFooterRows
			}
			// A full row can put the caret alone on the next one.
			// Keep a line of context without hiding the last choice
			// or the question. A preview leaves the choices visible.
			if f.choices.TakesWords() && rows >= 4 {
				room = max(2, room)
			}
			f.choices.MaxAnswerRows = max(1, room)
		}
		// On short screens the position can share the border with no
		// cost to the question, choices or written answer.
		f.choices.Fit(rows - 1 - (f.HeightForWidth(width) - shown))
	}
	f.pane.PositionOnFrame = wanted > rows
	return wanted <= rows
}
