package conversation

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/question"
)

// Interrupt is a request that waits for the user.
type Interrupt interface {
	Target() ReviewTarget
	// Heading names the request.
	Heading() string
	Validate() error
	// Accept checks an answer to the request.
	Accept(Answer) error
	Clone() Interrupt
	Equal(Interrupt) bool
}

// Answer closes the Interrupt of its kind.
type Answer interface {
	Clone() Answer
	Equal(Answer) bool
}

type Approval struct {
	ReviewTarget
	Title         string                    `json:"title"`
	Reasons       []string                  `json:"reasons"`
	Tool          *ToolCall                 `json:"tool"`
	Risk          protocol.RiskLevel        `json:"risk"`
	EditablePaths []string                  `json:"editablePaths"`
	Remember      []protocol.RememberChoice `json:"remember"`
}

type ApprovalAnswer struct {
	Preview          *protocol.Preview          `json:"preview,omitzero"`
	Decision         protocol.AnswerDecision    `json:"decision"`
	Remember         protocol.ApprovalRuleScope `json:"remember"`
	Reason           string                     `json:"reason"`
	ArgumentOverride *ToolArgumentOverride      `json:"argumentOverride"`
}

// Question asks its Fields together.
type Question struct {
	ReviewTarget
	Fields []question.Field `json:"fields"`
}

type QuestionAnswer struct {
	Values []question.Value `json:"values"`
}

// PlanReview asks what becomes of a proposed plan.
type PlanReview struct {
	ReviewTarget
	Plan protocol.Plan `json:"plan"`
}

type PlanAnswer struct {
	Decision protocol.AnswerDecision `json:"decision"`
	Reason   string                  `json:"reason,omitzero"`
}

func ValidateInterrupts(interrupts []Interrupt) error {
	if len(interrupts) == 0 {
		return errors.New("interrupts are empty")
	}
	seen := make(map[string]struct{}, len(interrupts))
	for i, interrupt := range interrupts {
		if err := interrupt.Validate(); err != nil {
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

func CloneInterrupts(interrupts []Interrupt) []Interrupt {
	out := make([]Interrupt, len(interrupts))
	for i, interrupt := range interrupts {
		out[i] = interrupt.Clone()
	}
	return out
}

func InterruptsEqual(left, right []Interrupt) bool {
	return slices.EqualFunc(left, right, Interrupt.Equal)
}

func (t ReviewTarget) validate() error {
	return errors.Join(protocol.ValidateRunID(t.RunID), protocol.ValidateItemID(t.ItemID))
}

func (a Approval) Heading() string { return a.Title }

func (a Approval) Validate() error {
	problems := []error{a.ReviewTarget.validate()}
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

func (a Approval) Accept(answer Answer) error {
	given, ok := answer.(ApprovalAnswer)
	if !ok {
		return errors.New("approval requires an approval answer")
	}
	if given.ArgumentOverride != nil && len(a.EditablePaths) == 0 {
		return errors.New("this request does not permit changes")
	}
	if given.Remember != "" && !slices.ContainsFunc(a.Remember, func(choice protocol.RememberChoice) bool { return choice.Scope == given.Remember }) {
		return errors.New("this request does not offer that rule scope")
	}
	return given.Validate()
}

func (a Approval) Clone() Interrupt {
	a.Reasons = slices.Clone(a.Reasons)
	a.EditablePaths = slices.Clone(a.EditablePaths)
	a.Remember = slices.Clone(a.Remember)
	if a.Tool != nil {
		a.Tool = new(a.Tool.Clone())
	}
	return a
}

func (a Approval) Equal(interrupt Interrupt) bool {
	other, ok := interrupt.(Approval)
	return ok && a.ReviewTarget == other.ReviewTarget && a.Title == other.Title && a.Risk == other.Risk &&
		slices.Equal(a.Reasons, other.Reasons) && slices.Equal(a.EditablePaths, other.EditablePaths) &&
		slices.EqualFunc(a.Remember, other.Remember, func(l, r protocol.RememberChoice) bool {
			return l.ID == r.ID && l.RuleScope == r.RuleScope && l.RequiresExplicitConsent == r.RequiresExplicitConsent
		}) && equalOptionalValue(a.Tool, other.Tool)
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

func (a ApprovalAnswer) Clone() Answer {
	a.ArgumentOverride = a.ArgumentOverride.Clone()
	return a
}

func (a ApprovalAnswer) Equal(answer Answer) bool {
	other, ok := answer.(ApprovalAnswer)
	return ok && equalOptional(a.Preview, other.Preview) && a.Decision == other.Decision && a.Remember == other.Remember &&
		a.Reason == other.Reason && a.ArgumentOverride.Equal(other.ArgumentOverride)
}

func (q Question) Heading() string { return "Question" }

func (q Question) Validate() error {
	if err := errors.Join(q.ReviewTarget.validate(), question.Validate(q.Fields)); err != nil {
		return fmt.Errorf("question: %w", err)
	}
	return nil
}

func (q Question) Accept(answer Answer) error {
	given, ok := answer.(QuestionAnswer)
	if !ok {
		return errors.New("question requires a question answer")
	}
	return question.Accept(q.Fields, given.Values)
}

func (q Question) Clone() Interrupt {
	q.Fields = question.CloneAll(q.Fields)
	return q
}

func (q Question) Equal(interrupt Interrupt) bool {
	other, ok := interrupt.(Question)
	return ok && q.ReviewTarget == other.ReviewTarget && slices.EqualFunc(q.Fields, other.Fields, question.Field.Equal)
}

func (a QuestionAnswer) Clone() Answer {
	return QuestionAnswer{Values: question.CloneAll(a.Values)}
}

func (a QuestionAnswer) Equal(answer Answer) bool {
	other, ok := answer.(QuestionAnswer)
	return ok && slices.EqualFunc(a.Values, other.Values, question.Value.Equal)
}

func (p PlanReview) Heading() string { return "Plan review" }

func (p PlanReview) Validate() error {
	if err := errors.Join(p.ReviewTarget.validate(), validatePlan(p.Plan)); err != nil {
		return fmt.Errorf("plan review: %w", err)
	}
	return nil
}

func (p PlanReview) Accept(answer Answer) error {
	given, ok := answer.(PlanAnswer)
	if !ok {
		return errors.New("plan review requires a plan answer")
	}
	return given.Validate()
}

func (p PlanReview) Clone() Interrupt {
	p.Plan = *ClonePlan(&p.Plan)
	return p
}

func (p PlanReview) Equal(interrupt Interrupt) bool {
	other, ok := interrupt.(PlanReview)
	return ok && p.ReviewTarget == other.ReviewTarget && equalPlans(&p.Plan, &other.Plan)
}

func (a PlanAnswer) Validate() error {
	switch a.Decision {
	case protocol.DecisionApprovePlan:
		if a.Reason != "" {
			return errors.New("an approved plan takes no reason")
		}
	case protocol.DecisionRequestChanges:
		if a.Reason == "" {
			return errors.New("describe the requested plan changes")
		}
	case protocol.DecisionRejectPlan:
	default:
		return errors.New("choose a plan decision")
	}
	return nil
}

func (a PlanAnswer) Clone() Answer { return a }

func (a PlanAnswer) Equal(answer Answer) bool { return a == answer }
