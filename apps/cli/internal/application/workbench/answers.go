package workbench

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// PendingAnswers were sent to a waiting Run. They name the requests, which only
// the Runtime can show again.
type PendingAnswers struct {
	mutation.Command `json:"command"`
	RunID            string        `json:"runId"`
	Condition        string        `json:"condition"`
	Given            []givenAnswer `json:"given"`
}

// givenAnswer has one of the kinds of answer.
type givenAnswer struct {
	RequestID string                       `json:"requestId"`
	Approval  *conversation.ApprovalAnswer `json:"approval,omitzero"`
	Question  *conversation.QuestionAnswer `json:"question,omitzero"`
	Plan      *conversation.PlanAnswer     `json:"plan,omitzero"`
}

func (g givenAnswer) answer() conversation.Answer {
	switch {
	case g.Approval != nil && g.Question == nil && g.Plan == nil:
		return *g.Approval
	case g.Question != nil && g.Approval == nil && g.Plan == nil:
		return *g.Question
	case g.Plan != nil && g.Approval == nil && g.Question == nil:
		return *g.Plan
	default:
		return nil
	}
}

func checkAnswers(sessionID string, answers PendingAnswers) error {
	problems := []error{protocol.ValidateSessionID(sessionID), answers.Command.Validate(), protocol.ValidateRunID(answers.RunID)}
	if answers.Condition == "" || len(answers.Given) == 0 {
		problems = append(problems, errors.New("answers lack the requests that they were given to"))
	}
	for i, given := range answers.Given {
		if given.RequestID == "" || given.answer() == nil {
			problems = append(problems, fmt.Errorf("answer %d has no request or not exactly one kind", i+1))
		}
	}
	return errors.Join(problems...)
}

func newPendingAnswers(command mutation.Command, decisions conversation.InterruptDecisions) (PendingAnswers, error) {
	if err := decisions.Validate(); err != nil {
		return PendingAnswers{}, err
	}
	target := decisions[0].Interrupt.Target()
	answers := PendingAnswers{Command: command, RunID: target.RootRunID, Condition: target.Condition}
	for _, decision := range decisions {
		given := givenAnswer{RequestID: decision.Interrupt.Target().RequestID}
		switch answer := decision.Answer.(type) {
		case conversation.ApprovalAnswer:
			given.Approval = &answer
		case conversation.QuestionAnswer:
			given.Question = &answer
		case conversation.PlanAnswer:
			given.Plan = &answer
		}
		answers.Given = append(answers.Given, given)
	}
	return answers, nil
}

// Decisions joins the answers with the requests of a Run. It reports false when
// the Run waits for something else by now.
func (p PendingAnswers) Decisions(requests []conversation.Interrupt) (conversation.InterruptDecisions, bool) {
	if len(requests) != len(p.Given) {
		return nil, false
	}
	decisions := make(conversation.InterruptDecisions, len(requests))
	for i, request := range requests {
		target := request.Target()
		at := slices.IndexFunc(p.Given, func(given givenAnswer) bool { return given.RequestID == target.RequestID })
		if at < 0 || target.RootRunID != p.RunID || target.Condition != p.Condition {
			return nil, false
		}
		decisions[i] = conversation.InterruptDecision{Interrupt: request, Answer: p.Given[at].answer()}
	}
	return decisions, decisions.Validate() == nil
}

func (s *Store) PendingAnswers(sessionID string) (PendingAnswers, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	answers, sent := s.answers.rows[sessionID]
	return answers, sent
}

// StageAnswers keeps the answers until their end is known, so the user need not
// give them twice.
func (s *Store) StageAnswers(sessionID string, command mutation.Command, decisions conversation.InterruptDecisions) error {
	answers, err := newPendingAnswers(command, decisions)
	if err != nil {
		return err
	}
	return s.update(func(c *change) error { return s.answers.stage(c, sessionID, answers) })
}

func (s *Store) RetireAnswers(sessionID string, id mutation.CommandID) error {
	return s.update(func(c *change) error {
		s.answers.retire(c, sessionID, id)
		return nil
	})
}
