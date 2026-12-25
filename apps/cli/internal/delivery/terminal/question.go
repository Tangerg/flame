package terminal

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

// questionnaire asks one field at a time. A plan review shows its decision and
// the reason for it together.
type questionnaire struct {
	question  conversation.Question
	contract  questioncontract.Contract
	responses []questionResponse
	current   int
	sheet     *decisionSheet
	form      *questionForm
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
		question: question, contract: contract, responses: make([]questionResponse, len(question.Fields)),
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
	if sheet := q.sheet; sheet != nil {
		q.sheet, q.form = nil, nil
		sheet.Dismiss()
	}
}

func (q *questionnaire) Advance() bool {
	q.dismissField()
	if q.question.Plan != nil || q.current+1 >= len(q.responses) {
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
	title := q.question.Title
	if q.question.Plan != nil {
		return title
	}
	if len(q.responses) > 1 {
		title += fmt.Sprintf("%s%d/%d", format.Separator, q.current+1, len(q.responses))
	}
	if header := q.Current().field.Header; header != "" {
		title += format.Separator + header
	}
	return statusLineText(title)
}

func (q *questionnaire) planDecision(decision protocol.AnswerDecision) questionChoice {
	for _, option := range q.responses[0].field.Options {
		if option.ID == string(decision) {
			return offeredQuestionChoice(option.Label)
		}
	}
	return questionChoice{}
}

// collect returns the responses with the edits in the visible form.
func (q *questionnaire) collect() []questionResponse {
	responses := slices.Clone(q.responses)
	if q.form == nil {
		return responses
	}
	response := &responses[q.current]
	if q.form.single != nil {
		response.single = q.form.single.Value()
	}
	if q.form.multiple != nil {
		response.multiple = q.form.multiple.Taken()
	}
	if q.form.words == nil {
		return responses
	}
	words := q.form.words.Text()
	switch {
	case q.question.Plan != nil:
		if response.single == q.planDecision(protocol.DecisionApprovePlan) {
			words = ""
		}
		responses[1].text = words
	case response.field.Kind == conversation.QuestionText:
		response.text = words
	default:
		response.custom = words
	}
	return responses
}

func (q *questionnaire) check() error {
	responses := q.collect()
	if q.question.Plan != nil {
		answer, err := answerQuestion(responses)
		if err != nil {
			return err
		}
		return conversation.ValidateAnswer(q.question, answer)
	}
	values, err := responses[q.current].values()
	if err != nil {
		return err
	}
	err = q.contract.ValidateField(q.current, values)
	if field, ok := errors.AsType[*questioncontract.FieldError](err); ok {
		return field.Cause
	}
	return err
}

func answerQuestion(responses []questionResponse) (conversation.QuestionAnswer, error) {
	answer := conversation.QuestionAnswer{Values: make([][]string, len(responses))}
	for index := range responses {
		values, err := responses[index].values()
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
			custom, err := q.customValue()
			return []string{custom}, err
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
			custom, err := q.customValue()
			if err != nil {
				return nil, err
			}
			values = append(values, custom)
		default:
			return nil, errors.New("multiple-choice editor contains an unsupported selection")
		}
	}
	return values, nil
}

func (q *questionResponse) customValue() (string, error) {
	custom := strings.TrimSpace(q.custom)
	if custom == "" {
		return "", errors.New("write your own answer or choose another one")
	}
	return custom, nil
}

func (p *interruptPrompts) prepareQuestion(question conversation.Question, previous conversation.Answer) {
	review := p.review.questionnaires[question.ItemID]
	if review == nil {
		started, err := newQuestionnaire(question, previous)
		if err != nil {
			p.run.fail(err)
			return
		}
		review = started
	}
	review.question.Title = p.runs().requestTitle(question, p.theme.Glyphs)
	p.questionnaire = review
	p.prepareQuestionField()
}

func (p *interruptPrompts) prepareQuestionField() {
	review := p.questionnaire
	form, err := p.newQuestionForm(review)
	if err != nil {
		p.run.fail(err)
		return
	}
	current := func() bool { return p.questionnaire == review && review.form == form }
	form.Form = kit.NewForm(kit.FormConfig{
		Behavior: base.FormConfig{
			Keys: p.keys, Fields: []*base.Field{form.field}, Check: review.check,
			Submit: func(base.SubmissionID) (scene.ActionState, error) {
				if current() {
					review.responses = review.collect()
					p.advanceQuestionnaire(review)
				}
				return scene.Applied, nil
			},
		},
		Scope: p.theme.Scope(),
	})
	form.pane = newConfirmationContent(p.theme, p.questionContent(review), form.Form)
	review.form = form
	review.sheet = p.newDecisionSheet(decisionSheetConfig{
		title: review.Title(), content: form.pane.Element(), form: func() *kit.Form { return form.Form },
		keys:  func(key input.Key) bool { return p.questionKey(form, key) },
		hints: func() []keyHint { return p.questionHints(form) },
		write: func(event input.Event) bool { return p.write(review.sheet.Dialog, form.choices, event) },
		leave: func() {
			switch {
			case !current():
			case !p.canGoBack():
				p.park(review.sheet.Dialog)
			default:
				review.responses = review.collect()
				if review.Back() {
					p.openQuestionField()
				} else {
					p.cancelQuestionnaire()
				}
			}
		},
	})
}

func (p *interruptPrompts) questionContent(review *questionnaire) kit.Stack {
	var content kit.Stack
	if failure := p.review.SubmissionFailure(); failure != "" {
		content = kit.Stack{kit.NewParagraph(failure, p.theme.Danger), kit.Gap(1)}
	}
	if plan := review.question.Plan; plan != nil {
		theme := p.theme
		theme.Glyphs.Free = theme.Glyphs.Bullet // The choices below use the open mark.
		return append(content, planSteps(theme, plan.Steps)...)
	}
	return append(content, kit.NewParagraph(review.Current().field.Prompt, p.theme.Strong))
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
	answer, err := answerQuestion(review.responses)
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

type questionOption struct {
	label       string
	description string
	value       questionChoice
}

func (q *questionnaire) options() []questionOption {
	field := q.Current().field
	options := make([]questionOption, 0, len(field.Options)+2)
	for _, option := range field.Options {
		options = append(options, questionOption{option.Label, option.Description, offeredQuestionChoice(option.Label)})
	}
	if field.AllowCustom {
		options = append(options, questionOption{label: "Other", value: customQuestionChoice()})
	}
	if field.Kind == conversation.QuestionSingle && q.question.Plan == nil {
		options = append(options, questionOption{label: "Skip", value: skippedQuestionChoice()})
	}
	return options
}

func fieldOffers(field conversation.QuestionField, value string) bool {
	for _, option := range field.Options {
		if option.Label == value {
			return true
		}
	}
	return false
}
