package terminal

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/control"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/reading"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// questionnaire asks one field at a time: those of a question, or what becomes
// of a plan.
type questionnaire struct {
	request   conversation.Interrupt
	title     string
	responses []questionResponse
	current   int
	sheet     *control.Sheet
	form      *questionForm
}

type questionResponse struct {
	field question.Field
	// taken has at most one choice unless the field accepts several.
	taken []questionChoice
	// words are a free answer, or what the user adds to a choice.
	words string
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

// planOptions are what can become of a plan.
var planOptions = []questionOption{
	{label: "Approve plan", value: offeredQuestionChoice(string(protocol.DecisionApprovePlan))},
	{label: "Request changes", value: offeredQuestionChoice(string(protocol.DecisionRequestChanges))},
	{label: "Reject plan", value: offeredQuestionChoice(string(protocol.DecisionRejectPlan))},
}

// consentOptions answer a question that has no fields.
var consentOptions = []questionOption{
	{label: "Accept", value: offeredQuestionChoice(string(protocol.DecisionAnswer))},
	{label: "Decline", value: offeredQuestionChoice(string(protocol.DecisionDecline))},
}

func newQuestionnaire(request conversation.Interrupt, previous conversation.Answer) *questionnaire {
	review := &questionnaire{request: request}
	asked, ok := request.(conversation.Question)
	if !ok {
		response := questionResponse{field: question.Field{Kind: question.Single}, taken: []questionChoice{planOptions[0].value}}
		if given, answered := previous.(conversation.PlanAnswer); answered {
			response.taken, response.words = []questionChoice{offeredQuestionChoice(string(given.Decision))}, given.Reason
		}
		review.responses = []questionResponse{response}
		return review
	}
	given, answered := previous.(conversation.QuestionAnswer)
	if len(asked.Fields) == 0 {
		choice := consentOptions[0].value
		if given.Declined {
			choice = consentOptions[1].value
		}
		review.responses = []questionResponse{{field: question.Field{Prompt: asked.Asker.Message, Kind: question.Single}, taken: []questionChoice{choice}}}
		return review
	}
	review.responses = make([]questionResponse, len(asked.Fields))
	for index, field := range asked.Fields {
		response := &review.responses[index]
		response.field = field
		switch {
		case answered && !given.Declined:
			response.restore(given.Values[index])
		case field.Proposed != nil:
			response.restore(*field.Proposed)
		case response.takesOne():
			response.taken = []questionChoice{offeredQuestionChoice(response.choices()[0].Label)}
		}
	}
	return review
}

func (q questionResponse) takesOne() bool {
	return q.field.Kind == question.Single || q.field.Kind == question.Confirm
}

func (q questionResponse) choices() []question.Choice {
	if q.field.Kind == question.Confirm {
		return []question.Choice{{Label: question.Yes}, {Label: question.No}}
	}
	return q.field.Choices
}

func (q *questionResponse) restore(value question.Value) {
	q.words = value.Text
	for _, label := range value.Chosen {
		q.taken = append(q.taken, offeredQuestionChoice(label))
	}
	if value.Text != "" && q.field.Kind != question.Text {
		q.taken = append(q.taken, customQuestionChoice())
	}
	if len(q.taken) == 0 && q.takesOne() {
		q.taken = []questionChoice{skippedQuestionChoice()}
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

func (q *questionnaire) position() string {
	return fmt.Sprintf("%d/%d", q.current+1, len(q.responses))
}

func (q *questionnaire) Title() string {
	title := q.title
	if len(q.responses) > 1 {
		title += format.Separator + q.position()
	}
	if header := q.Current().field.Header; header != "" {
		title += format.Separator + header
	}
	return reading.OneLine(title)
}

// collect returns the responses with the edits in the visible form.
func (q *questionnaire) collect() []questionResponse {
	responses := slices.Clone(q.responses)
	if q.form == nil {
		return responses
	}
	response := &responses[q.current]
	if q.form.single != nil {
		response.taken = []questionChoice{q.form.single.Value()}
	}
	if q.form.multiple != nil {
		response.taken = q.form.multiple.Taken()
	}
	if q.form.words != nil {
		response.words = q.form.words.Text()
	}
	return responses
}

// asksConsent reports whether the only answers are to accept and to decline.
func (q *questionnaire) asksConsent() bool {
	asked, ok := q.request.(conversation.Question)
	return ok && len(asked.Fields) == 0
}

func (q *questionnaire) check() error {
	response := q.collect()[q.current]
	if _, ok := q.request.(conversation.PlanReview); ok {
		return response.planAnswer().Validate()
	}
	if q.asksConsent() {
		return nil
	}
	value, err := response.value()
	if err != nil {
		return err
	}
	return response.field.Accept(value)
}

func (q *questionnaire) answer() (conversation.Answer, error) {
	if _, ok := q.request.(conversation.PlanReview); ok {
		return q.responses[0].planAnswer(), nil
	}
	if q.asksConsent() {
		if q.responses[0].taken[0] != consentOptions[0].value {
			return conversation.QuestionAnswer{Declined: true}, nil
		}
		return conversation.QuestionAnswer{Values: []question.Value{}}, nil
	}
	answer := conversation.QuestionAnswer{Values: make([]question.Value, len(q.responses))}
	for index, response := range q.responses {
		value, err := response.value()
		if err != nil {
			return nil, fmt.Errorf("question %d: %w", index+1, err)
		}
		answer.Values[index] = value
	}
	return answer, nil
}

func (q questionResponse) planAnswer() conversation.PlanAnswer {
	answer := conversation.PlanAnswer{Decision: protocol.AnswerDecision(q.taken[0].value)}
	if answer.Decision != protocol.DecisionApprovePlan {
		answer.Reason = strings.TrimSpace(q.words)
	}
	return answer
}

func (q questionResponse) value() (question.Value, error) {
	if q.field.Kind == question.Text {
		return question.Value{Text: q.words}, nil
	}
	var value question.Value
	for _, choice := range q.taken {
		switch choice.kind {
		case offeredChoice:
			value.Chosen = append(value.Chosen, choice.value)
		case customChoice:
			if strings.TrimSpace(q.words) == "" {
				return question.Value{}, errors.New("write your own answer or choose another one")
			}
			value.Text = q.words
		case skippedChoice:
		}
	}
	return value, nil
}

func (p *interruptPrompts) prepareQuestion(request conversation.Interrupt, previous conversation.Answer) {
	review := p.review.questionnaires[request.Target().ItemID]
	if review == nil {
		review = newQuestionnaire(request, previous)
	}
	review.title = p.runs().requestTitle(request, p.Theme.Glyphs)
	p.questionnaire = review
	p.prepareQuestionField()
}

func (p *interruptPrompts) prepareQuestionField() {
	review := p.questionnaire
	form := p.newQuestionForm(review)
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
		Scope: p.Theme.Scope(),
	})
	form.pane = control.NewContentForm(p.Theme, p.questionContent(review), form.Form)
	review.form = form
	review.sheet = p.newDecisionSheet(decisionSheetConfig{
		title: review.Title(), content: form.pane.Element(), form: func() *kit.Form { return form.Form },
		shortTitle: func(width int) string {
			if len(review.responses) > 1 && text.Width(review.title+format.Separator+review.position()) > width {
				return "Q " + review.position()
			}
			return ""
		},
		footer: form.pane.Footer, hiddenAnswer: form.hiddenAnswer,
		keys:  func(key input.Key) bool { return p.questionKey(form, key) },
		hints: func() []control.Hint { return p.questionHints(review, form) },
		write: func(event input.Event) bool { return p.write(review.sheet, form.choices, event) },
		leave: func() {
			switch {
			case !current():
			case !p.canGoBack():
				p.park(review.sheet)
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
	if failure := p.review.submissionFailure; failure != "" {
		content = kit.Stack{kit.NewParagraph(failure, p.Theme.Danger), kit.Gap(1)}
	}
	if request, ok := review.request.(conversation.PlanReview); ok {
		theme := p.Theme
		theme.Glyphs.Free = theme.Glyphs.Bullet // The choices below use the open mark.
		return append(content, planSteps(theme, request.Plan.Steps)...)
	}
	field := review.Current().field
	if asked, _ := review.request.(conversation.Question); asked.Asker != nil && asked.Asker.Message != "" && !review.asksConsent() {
		content = append(content, kit.NewParagraph(asked.Asker.Message, p.Theme.Muted), kit.Gap(1))
	}
	content = append(content, kit.NewParagraph(field.Prompt, p.Theme.Strong))
	expected := field.Requirement()
	if expected != "" {
		expected = strings.ToUpper(expected[:1]) + expected[1:]
	}
	if note := strings.Join(nonEmptyStrings([]string{field.Description, expected}), "\n"); note != "" {
		content = append(content, kit.NewParagraph(note, p.Theme.Muted))
	}
	return content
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
	answer, err := review.answer()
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

// offeredOptions lists what a question offers, where nothing can be chosen.
func offeredOptions(theme kit.Theme, options []questionOption) kit.Stack {
	var stack kit.Stack
	for index, option := range options {
		number := text.Of(numberedLabel(index, ""), theme.Muted)
		stack = append(stack, reading.NewMarked(number, option.label, theme.Text))
		if option.description != "" {
			stack = append(stack, kit.Indent{Body: kit.NewParagraph(option.description, theme.Muted), Left: number.Width()})
		}
	}
	return stack
}

func (q *questionnaire) options() []questionOption {
	if _, ok := q.request.(conversation.PlanReview); ok {
		return planOptions
	}
	if q.asksConsent() {
		return consentOptions
	}
	response := q.Current()
	choices := response.choices()
	options := make([]questionOption, 0, len(choices)+2)
	for _, choice := range choices {
		options = append(options, questionOption{choice.Label, choice.Description, offeredQuestionChoice(choice.Label)})
	}
	if response.field.AllowCustom {
		options = append(options, questionOption{label: "Other", value: customQuestionChoice()})
	}
	if response.takesOne() && !response.field.Required {
		options = append(options, questionOption{label: "Skip", value: skippedQuestionChoice()})
	}
	return options
}
