package terminal

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const questionChoiceRows = 5

type questionnaire struct {
	planReview bool
	itemID     string
	title      string
	contract   questioncontract.Contract
	responses  []questionResponse
	current    int
	dialog     *base.Dialog
}

type questionResponse struct {
	field    conversation.QuestionField
	text     string
	single   questionChoice
	multiple []questionChoice
	custom   string
}

type questionChoiceKind uint8

const (
	offeredChoice questionChoiceKind = iota + 1
	customChoice
	skippedChoice
)

type questionChoice struct {
	kind  questionChoiceKind
	value string
}

func offeredQuestionChoice(value string) questionChoice {
	return questionChoice{kind: offeredChoice, value: value}
}

func customQuestionChoice() questionChoice  { return questionChoice{kind: customChoice} }
func skippedQuestionChoice() questionChoice { return questionChoice{kind: skippedChoice} }

func newQuestionnaire(question conversation.Question, previous conversation.Answer) (*questionnaire, error) {
	contract, err := question.AnswerContract()
	if err != nil {
		return nil, err
	}
	review := &questionnaire{
		planReview: question.Plan != nil, itemID: question.ItemID, title: question.Title, contract: contract,
		responses: make([]questionResponse, len(question.Fields)),
	}
	answer, hasPrevious := previous.(conversation.QuestionAnswer)
	if previous != nil && !hasPrevious {
		return nil, errors.New("questionnaire received another answer kind")
	}
	if hasPrevious {
		if err := contract.Validate(answer.Values); err != nil {
			return nil, err
		}
	}
	for index, field := range question.Fields {
		response := questionResponse{field: field}
		if field.Kind == conversation.QuestionSingle {
			response.single = offeredQuestionChoice(field.Options[0].Label)
		}
		if hasPrevious {
			response.restore(answer.Values[index])
		}
		review.responses[index] = response
	}
	return review, nil
}

func (q *questionResponse) restore(values []string) {
	switch q.field.Kind {
	case conversation.QuestionText:
		if len(values) > 0 {
			q.text = values[0]
		}
	case conversation.QuestionSingle:
		if len(values) == 0 {
			q.single = skippedQuestionChoice()
			return
		}
		if !q.field.AllowCustom || fieldOffers(q.field, values[0]) {
			q.single = offeredQuestionChoice(values[0])
			return
		}
		q.single = customQuestionChoice()
		q.custom = values[0]
	case conversation.QuestionMulti:
		hasCustom := false
		for _, value := range values {
			if !q.field.AllowCustom || fieldOffers(q.field, value) {
				q.multiple = append(q.multiple, offeredQuestionChoice(value))
				continue
			}
			q.custom = value
			hasCustom = true
		}
		if hasCustom {
			q.multiple = append(q.multiple, customQuestionChoice())
		}
	}
}

func (q *questionnaire) Current() *questionResponse {
	return &q.responses[q.current]
}

func (q *questionnaire) dismissField() {
	if dialog := q.dialog; dialog != nil {
		q.dialog = nil
		dialog.Dismiss()
	}
}

func (q *questionnaire) Advance() bool {
	q.dismissField()
	if q.planReview && q.current == 0 && len(q.responses) > 1 {
		selected := q.responses[0].single
		for _, choice := range q.responses[0].field.Options {
			if selected.kind == offeredChoice && selected.value == choice.Label && choice.ID == string(protocol.DecisionApprovePlan) {
				q.responses[1].text = ""
				return false
			}
		}
	}
	if q.current+1 >= len(q.responses) {
		return false
	}
	q.current++
	return true
}

func (q *questionnaire) Back() bool {
	q.dismissField()
	if q.current == 0 {
		return false
	}
	q.current--
	return true
}

func (q *questionnaire) Title() string {
	if len(q.responses) <= 1 {
		return q.title
	}
	return fmt.Sprintf("%s · %d/%d", q.title, q.current+1, len(q.responses))
}

func (q *questionnaire) Answer() (conversation.QuestionAnswer, error) {
	answer := conversation.QuestionAnswer{Values: make([][]string, len(q.responses))}
	for index := range q.responses {
		values, err := q.responses[index].values()
		if err != nil {
			return conversation.QuestionAnswer{}, fmt.Errorf("answer question field %d: %w", index+1, err)
		}
		answer.Values[index] = values
	}
	return answer, nil
}

func (q *questionResponse) values() ([]string, error) {
	switch q.field.Kind {
	case conversation.QuestionText:
		if q.text == "" {
			return []string{}, nil
		}
		return []string{q.text}, nil
	case conversation.QuestionSingle:
		switch q.single.kind {
		case offeredChoice:
			return []string{q.single.value}, nil
		case customChoice:
			return []string{q.custom}, nil
		case skippedChoice:
			return []string{}, nil
		default:
			return nil, errors.New("question choice is not selected")
		}
	case conversation.QuestionMulti:
		return q.multipleValues()
	default:
		return nil, errors.New("runtime returned an unsupported question field kind")
	}
}

func (q *questionResponse) multipleValues() ([]string, error) {
	values := make([]string, 0, len(q.multiple))
	for _, choice := range q.multiple {
		switch choice.kind {
		case offeredChoice:
			values = append(values, choice.value)
		case customChoice:
			values = append(values, q.custom)
		default:
			return nil, errors.New("multiple-choice editor contains an unsupported selection")
		}
	}
	return values, nil
}

func (p *interruptPrompts) prepareQuestion(question conversation.Question, previous conversation.Answer) {
	review, err := newQuestionnaire(question, previous)
	if err != nil {
		p.run.fail(err)
		return
	}
	p.questionnaire = review
	p.prepareQuestionField()
}

func (p *interruptPrompts) prepareQuestionField() {
	review := p.questionnaire
	response := review.Current()
	fields, err := p.buildQuestionFields(response)
	if err != nil {
		p.run.fail(err)
		return
	}
	review.dialog = p.newQuestionDialog(review, fields)
}

type questionFields struct {
	answer base.Field
	custom *base.Text
}

func (q questionFields) list() []base.Field {
	if q.custom == nil {
		return []base.Field{q.answer}
	}
	return []base.Field{q.answer, q.custom}
}

func (p *interruptPrompts) buildQuestionFields(response *questionResponse) (questionFields, error) {
	field := response.field
	label := questionFieldLabel(field)
	text := func(value, name, hint string) *base.Text {
		editor := base.NewText(base.TextConfig{Label: name, Placeholder: hint, Initial: value})
		editor.SetClipboard(p.clipboard)
		return editor
	}
	var fields questionFields
	switch field.Kind {
	case conversation.QuestionText:
		fields.answer = text(response.text, label, "Leave empty to skip this field")
	case conversation.QuestionSingle:
		options := append(questionOptions(field), base.Option[questionChoice]{Label: "Skip this field", Value: skippedQuestionChoice()})
		fields.answer = base.NewSelect(base.SelectConfig[questionChoice]{
			Label: label, Initial: response.single, Options: numberedOptions(options),
			Keys: reviewListKeys(base.DefaultListKeys()), Rows: min(len(options), questionChoiceRows), Same: base.Equal[questionChoice],
		})
	case conversation.QuestionMulti:
		options := questionOptions(field)
		fields.answer = base.NewMultiSelect(base.MultiSelectConfig[questionChoice]{
			Label: label, Initial: response.multiple, Options: numberedOptions(options),
			Keys: reviewListKeys(base.DefaultMultiSelectKeys()), Rows: min(len(options), questionChoiceRows), Same: base.Equal[questionChoice],
		})
	default:
		return questionFields{}, errors.New("runtime returned an unsupported question field kind")
	}
	if field.AllowCustom {
		fields.custom = text(response.custom, "Custom answer", "One value when Other is selected; commas are kept")
	}
	return fields, nil
}

func questionFieldLabel(specification conversation.QuestionField) string {
	if specification.Header == "" {
		return specification.Prompt
	}
	return specification.Header + " — " + specification.Prompt
}

func (p *interruptPrompts) newQuestionDialog(review *questionnaire, fields questionFields) *base.Dialog {
	hints := reviewHints()
	if fields.custom != nil {
		hints = append(hints, base.FocusNext)
	}
	form := kit.FormConfig{
		Behavior: base.FormConfig{
			Keys:   p.keys,
			Fields: fields.list(),
			Title:  p.review.SubmissionFailure(),
		},
		Scope:  p.theme.Scope(),
		Glyphs: p.glyphs,
		Hints:  hints,
	}
	response := review.Current()
	collect := func() questionResponse {
		candidate := *response
		switch field := fields.answer.(type) {
		case *base.Text:
			candidate.text = field.Text()
		case *base.Select[questionChoice]:
			chosen, _ := field.Chosen()
			candidate.single = chosen.Value
		case *base.MultiSelect[questionChoice]:
			candidate.multiple = field.Taken()
		}
		if fields.custom != nil {
			candidate.custom = fields.custom.Text()
		}
		return candidate
	}
	form.Behavior.Check = func() error {
		candidate := collect()
		values, err := candidate.values()
		if err != nil {
			return err
		}
		return review.contract.ValidateField(review.current, values)
	}
	var dialog *base.Dialog
	form.Behavior.Submit = func(base.SubmissionID) (scene.ActionState, error) {
		if p.questionnaire == review && review.dialog == dialog {
			*response = collect()
			p.advanceQuestionnaire(review)
		}
		return scene.Applied, nil
	}
	dressed := kit.NewForm(form)
	leave := func() {
		if p.questionnaire != review || review.dialog != dialog {
			return
		}
		if !p.canGoBack() {
			p.park(dialog)
			return
		}
		*response = collect()
		if review.Back() {
			p.openQuestionField()
		} else {
			p.cancelQuestionnaire()
		}
	}
	title := review.Title()
	if response.field.Kind == conversation.QuestionMulti {
		title += " · Space to toggle"
	}
	if response.field.Kind != conversation.QuestionSingle {
		title += " · empty skips"
	}
	if fields.custom != nil {
		title += " · z other"
	}
	dialog = p.stack.dialog(kit.DialogConfig{
		Behavior: base.DialogConfig{
			Title:   title,
			Content: dressed.Element(), CloseRequest: leave,
			Preview: func(event scene.Event) scene.EventResult {
				return event.Result(p.reviewInput(dressed.Controller(), event.Input(), fields.custom))
			},
		},
		Scope:  p.theme.Scope(),
		Glyphs: p.glyphs,
		Where:  layout.Placement{Width: standardDialogWidth, Height: standardDialogHeight},
		Fit:    true,
	})
	return dialog
}

func (p *interruptPrompts) openQuestionField() {
	p.prepareQuestionField()
	if dialog := p.shortcut().dialog; dialog != nil {
		p.returnToForm(dialog)
	}
}

// Oolong admits Submit only after checking this revision of the form.
// The cursor advances only on that edge, so every earlier field was accepted.
func (p *interruptPrompts) advanceQuestionnaire(review *questionnaire) {
	if review.Advance() {
		p.openQuestionField()
		return
	}
	answer, err := review.Answer()
	if err != nil {
		p.run.fail(err)
		return
	}
	p.acceptAnswer(answer)
}

func (p *interruptPrompts) cancelQuestionnaire() {
	if p.backInterrupt() {
		return
	}
	p.abort("question canceled by the terminal user")
}

func questionOptions(field conversation.QuestionField) []base.Option[questionChoice] {
	out := make([]base.Option[questionChoice], 0, len(field.Options)+1)
	for _, option := range field.Options {
		label := option.Label
		if option.Description != "" {
			label += " — " + option.Description
		}
		out = append(out, base.Option[questionChoice]{Label: label, Value: offeredQuestionChoice(option.Label)})
	}
	if field.AllowCustom {
		out = append(out, base.Option[questionChoice]{Label: "Other — provide a custom answer", Value: customQuestionChoice()})
	}
	return out
}

func fieldOffers(field conversation.QuestionField, value string) bool {
	for _, option := range field.Options {
		if option.Label == value {
			return true
		}
	}
	return false
}

func requiredText(value string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New("an answer is required")
	}
	return nil
}
