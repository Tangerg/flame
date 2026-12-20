package conversation

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"
)

var ErrUnsupportedInterrupt = errors.New("interrupt is unsupported")

func validateInterrupt(interrupt Interrupt) error {
	switch item := interrupt.(type) {
	case Approval:
		return item.Validate()
	case Question:
		if item.Answered() {
			return errors.New("interrupt question already has accepted answers")
		}
		return item.Validate()
	case nil:
		return errors.New("interrupt is nil")
	default:
		return fmt.Errorf("%w: %T", ErrUnsupportedInterrupt, interrupt)
	}
}

func ValidateInterrupts(interrupts []Interrupt) error {
	if len(interrupts) == 0 {
		return errors.New("interrupts are empty")
	}
	seen := make(map[string]struct{}, len(interrupts))
	for i, interrupt := range interrupts {
		if err := validateInterrupt(interrupt); err != nil {
			return fmt.Errorf("interrupt %d: %w", i+1, err)
		}
		id := interrupt.Target().ItemID
		if _, duplicate := seen[id]; duplicate {
			return fmt.Errorf("interrupt item id %q is duplicated", id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

func (a Approval) Validate() error {
	var problems []error
	if err := protocol.ValidateRunID(a.RunID); err != nil {
		problems = append(problems, err)
	}
	if err := protocol.ValidateItemID(a.ItemID); err != nil {
		problems = append(problems, err)
	}
	if strings.TrimSpace(a.Title) == "" {
		problems = append(problems, errors.New("title is empty"))
	}
	if a.Tool == nil {
		problems = append(problems, errors.New("tool is absent"))
	} else {
		if err := a.Tool.Validate(); err != nil {
			problems = append(problems, err)
		}
		if a.Tool.Status != ToolRunning {
			problems = append(problems, errors.New("tool is not running"))
		}
	}
	if err := protocol.ValidateWireTree(a.Risk); err != nil {
		problems = append(problems, fmt.Errorf("risk: %w", err))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("approval: %w", err)
	}
	return nil
}

func (a Approval) Clone() Approval {
	a.Reasons = slices.Clone(a.Reasons)
	a.EditablePaths = slices.Clone(a.EditablePaths)
	a.Remember = slices.Clone(a.Remember)
	if a.Tool != nil {
		tool := a.Tool.Clone()
		a.Tool = &tool
	}
	return a
}

func (a Approval) Equal(other Approval) bool {
	if a.ReviewTarget != other.ReviewTarget || a.Title != other.Title || !slices.Equal(a.Reasons, other.Reasons) || !slices.Equal(a.EditablePaths, other.EditablePaths) || !slices.EqualFunc(a.Remember, other.Remember, func(l, r protocol.RememberChoice) bool {
		return l.ID == r.ID && l.RuleScope == r.RuleScope && l.RequiresExplicitConsent == r.RequiresExplicitConsent
	}) ||
		a.Risk != other.Risk || (a.Tool == nil) != (other.Tool == nil) {
		return false
	}
	return a.Tool == nil || a.Tool.Equal(*other.Tool)
}

func (q Question) Validate() error {
	var problems []error
	if err := protocol.ValidateRunID(q.RunID); err != nil {
		problems = append(problems, err)
	}
	if err := protocol.ValidateItemID(q.ItemID); err != nil {
		problems = append(problems, err)
	}
	if strings.TrimSpace(q.Title) == "" {
		problems = append(problems, errors.New("title is empty"))
	}
	contract, contractErr := q.AnswerContract()
	if contractErr != nil {
		problems = append(problems, contractErr)
	} else if q.Answered() {
		if err := contract.Validate(q.Answers); err != nil {
			problems = append(problems, fmt.Errorf("accepted answer: %w", err))
		}
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("question: %w", err)
	}
	return nil
}

func (q Question) Answered() bool { return q.Answers != nil }

func (q Question) Clone() Question { return cloneQuestion(q) }

func (q Question) Equal(other Question) bool {
	return q.ReviewTarget == other.ReviewTarget && equalPlans(q.Plan, other.Plan) && q.Title == other.Title &&
		q.Answered() == other.Answered() &&
		slices.EqualFunc(q.Fields, other.Fields, func(left, right QuestionField) bool {
			return left.Equal(right)
		}) && equalAnswerValues(q.Answers, other.Answers)
}

func (q QuestionField) Validate() error {
	_, err := (Question{Fields: []QuestionField{q}}).AnswerContract()
	return err
}

func (q QuestionField) Equal(other QuestionField) bool {
	return q.ID == other.ID && q.Prompt == other.Prompt && q.Header == other.Header && q.Kind == other.Kind &&
		q.AllowCustom == other.AllowCustom && slices.Equal(q.Options, other.Options)
}

func ValidateAnswer(interrupt Interrupt, answer Answer) error {
	if err := validateInterrupt(interrupt); err != nil {
		return err
	}
	switch item := interrupt.(type) {
	case Approval:
		provided, ok := answer.(ApprovalAnswer)
		if !ok {
			return errors.New("approval requires an approval answer")
		}
		if provided.ArgumentOverride != nil && len(item.EditablePaths) == 0 {
			return errors.New("this request does not permit changes")
		}
		if provided.Remember != "" && !slices.ContainsFunc(item.Remember, func(choice protocol.RememberChoice) bool { return choice.Scope == provided.Remember }) {
			return errors.New("this request does not offer that rule scope")
		}
		return provided.Validate()
	case Question:
		provided, ok := answer.(QuestionAnswer)
		if !ok {
			return errors.New("question requires a question answer")
		}
		return validateQuestionAnswer(item, provided)
	default:
		return fmt.Errorf("%w: %T", ErrUnsupportedInterrupt, interrupt)
	}
}

func (a ApprovalAnswer) Validate() error {
	if a.Decision != protocol.DecisionAllow && a.Decision != protocol.DecisionDeny {
		return errors.New("approval answer: invalid decision")
	}
	if a.ArgumentOverride != nil {
		if a.Decision != protocol.DecisionAllow {
			return errors.New("approval answer: denied tool carries an argument override")
		}
		if err := a.ArgumentOverride.Validate(); err != nil {
			return fmt.Errorf("approval answer: %w", err)
		}
	}
	return nil
}

func (q Question) AnswerContract() (questioncontract.Contract, error) {
	if err := questioncontract.ValidateFieldCount(len(q.Fields)); err != nil {
		return questioncontract.Contract{}, err
	}
	fields := make([]questioncontract.Field, len(q.Fields))
	for index, field := range q.Fields {
		var kind questioncontract.Kind
		switch field.Kind {
		case QuestionText:
			kind = questioncontract.Text
		case QuestionSingle, QuestionMulti:
			kind = questioncontract.Choice
		default:
			return questioncontract.Contract{}, fmt.Errorf("unknown question kind %q", field.Kind)
		}
		labels := make([]string, len(field.Options))
		for i, option := range field.Options {
			labels[i] = option.Label
		}
		fields[index] = questioncontract.Field{Kind: kind, Options: labels, Multiple: field.Kind == QuestionMulti, AllowCustom: field.AllowCustom}
	}
	return questioncontract.New(fields)
}

func validateQuestionAnswer(question Question, answer QuestionAnswer) error {
	contract, err := question.AnswerContract()
	if err != nil {
		return err
	}
	if err := contract.Validate(answer.Values); err != nil {
		return err
	}
	if question.Plan != nil {
		if len(answer.Values) != 2 || len(answer.Values[0]) != 1 {
			return errors.New("choose a plan decision")
		}
		var reason string
		if len(answer.Values[1]) > 0 {
			reason = strings.TrimSpace(answer.Values[1][0])
		}
		for _, option := range question.Fields[0].Options {
			if option.Label != answer.Values[0][0] {
				continue
			}
			switch protocol.AnswerDecision(option.ID) {
			case protocol.DecisionRequestChanges:
				if reason == "" {
					return errors.New("describe the requested plan changes")
				}
			case protocol.DecisionApprovePlan:
				if reason != "" {
					return errors.New("approval cannot carry a rejection reason")
				}
			}
		}
	}
	return nil
}

func CloneInterrupt(interrupt Interrupt) Interrupt {
	switch item := interrupt.(type) {
	case Approval:
		return item.Clone()
	case Question:
		return item.Clone()
	default:
		return nil
	}
}

func cloneQuestion(question Question) Question {
	question.Plan = ClonePlan(question.Plan)
	question.Fields = slices.Clone(question.Fields)
	for i := range question.Fields {
		question.Fields[i].Options = slices.Clone(question.Fields[i].Options)
	}
	question.Answers = CloneAnswers(question.Answers)
	return question
}

func CloneAnswers(values [][]string) [][]string {
	if values == nil {
		return nil
	}
	cloned := make([][]string, len(values))
	for i, answers := range values {
		cloned[i] = slices.Clone(answers)
	}
	return cloned
}

func equalAnswerValues(left, right [][]string) bool {
	return slices.EqualFunc(left, right, func(left, right []string) bool {
		return slices.Equal(left, right)
	})
}

func CloneInterrupts(interrupts []Interrupt) []Interrupt {
	out := make([]Interrupt, len(interrupts))
	for i, interrupt := range interrupts {
		out[i] = CloneInterrupt(interrupt)
	}
	return out
}

func CloneAnswer(answer Answer) Answer {
	switch item := answer.(type) {
	case ApprovalAnswer:
		item.ArgumentOverride = item.ArgumentOverride.Clone()
		return item
	case QuestionAnswer:
		cloned := item
		cloned.Values = CloneAnswers(item.Values)
		return cloned
	default:
		return nil
	}
}

func answerEqual(left, right Answer) bool {
	switch typed := left.(type) {
	case ApprovalAnswer:
		other, ok := right.(ApprovalAnswer)
		return ok && equalOptional(typed.Preview, other.Preview) && typed.Decision == other.Decision && typed.Remember == other.Remember &&
			typed.Reason == other.Reason && typed.ArgumentOverride.Equal(other.ArgumentOverride)
	case QuestionAnswer:
		other, ok := right.(QuestionAnswer)
		return ok && equalAnswerValues(typed.Values, other.Values)
	default:
		return left == nil && right == nil
	}
}

func InterruptsEqual(left, right []Interrupt) bool {
	return slices.EqualFunc(left, right, interruptEqual)
}

func interruptEqual(left, right Interrupt) bool {
	switch typed := left.(type) {
	case Approval:
		other, ok := right.(Approval)
		return ok && typed.Equal(other)
	case Question:
		other, ok := right.(Question)
		return ok && typed.Equal(other)
	default:
		return left == nil && right == nil
	}
}
