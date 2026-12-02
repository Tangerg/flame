package workbench

import (
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
)

type PendingResume struct {
	CommandID authoring.CommandID
	RunID     string
	Decisions conversation.InterruptDecisions
	Replay    authoring.ReplayGuard
}

func (p PendingResume) validate() error {
	if err := p.CommandID.Validate(); err != nil {
		return err
	}
	if err := protocol.ValidateRunID(p.RunID); err != nil {
		return err
	}
	if err := p.Replay.Validate(); err != nil {
		return err
	}
	return p.Decisions.Validate()
}

func (p PendingResume) Command() conversation.ResumeRun {
	return conversation.ResumeRun{CommandID: p.CommandID, RunID: p.RunID, Answers: p.Decisions.Responses()}
}

func (p PendingResume) clone() PendingResume {
	p.Decisions = p.Decisions.Clone()
	return p
}

func (p PendingResume) equal(other PendingResume) bool {
	return p.CommandID == other.CommandID && p.RunID == other.RunID && p.Replay == other.Replay && p.Decisions.Equal(other.Decisions)
}

type pendingResumeJSON struct {
	CommandID  authoring.CommandID    `json:"commandId"`
	RunID      string                 `json:"runId"`
	Interrupts []pendingInterruptJSON `json:"interrupts"`
	Replay     authoring.ReplayGuard  `json:"replay"`
}

type pendingInterruptType string

const (
	pendingApprovalInterrupt pendingInterruptType = "approval"
	pendingQuestionInterrupt pendingInterruptType = "question"
)

type pendingInterruptJSON struct {
	Type           pendingInterruptType         `json:"type"`
	Approval       *conversation.Approval       `json:"approval,omitzero"`
	Question       *conversation.Question       `json:"question,omitzero"`
	ApprovalAnswer *conversation.ApprovalAnswer `json:"approvalAnswer,omitzero"`
	QuestionAnswer *conversation.QuestionAnswer `json:"questionAnswer,omitzero"`
}

func newPendingInterruptJSON(
	interrupt conversation.Interrupt,
	answer conversation.Answer,
) (pendingInterruptJSON, error) {
	switch item := interrupt.(type) {
	case conversation.Approval:
		decision, ok := answer.(conversation.ApprovalAnswer)
		if !ok {
			return pendingInterruptJSON{}, errors.New("pending approval has another answer kind")
		}
		return pendingInterruptJSON{
			Type: pendingApprovalInterrupt, Approval: &item, ApprovalAnswer: &decision,
		}, nil
	case conversation.Question:
		response, ok := answer.(conversation.QuestionAnswer)
		if !ok {
			return pendingInterruptJSON{}, errors.New("pending question has another answer kind")
		}
		return pendingInterruptJSON{
			Type: pendingQuestionInterrupt, Question: &item, QuestionAnswer: &response,
		}, nil
	default:
		return pendingInterruptJSON{}, fmt.Errorf("pending resume: %w: %T", conversation.ErrUnsupportedInterrupt, interrupt)
	}
}

func (p pendingInterruptJSON) decode(index int) (conversation.InterruptDecision, error) {
	switch p.Type {
	case pendingApprovalInterrupt:
		if p.Approval == nil || p.ApprovalAnswer == nil || p.Question != nil || p.QuestionAnswer != nil {
			return conversation.InterruptDecision{}, fmt.Errorf("pending resume interrupt %d has an invalid approval shape", index+1)
		}
		return conversation.InterruptDecision{Interrupt: *p.Approval, Answer: *p.ApprovalAnswer}, nil
	case pendingQuestionInterrupt:
		if p.Question == nil || p.QuestionAnswer == nil || p.Approval != nil || p.ApprovalAnswer != nil {
			return conversation.InterruptDecision{}, fmt.Errorf("pending resume interrupt %d has an invalid question shape", index+1)
		}
		return conversation.InterruptDecision{Interrupt: *p.Question, Answer: *p.QuestionAnswer}, nil
	default:
		return conversation.InterruptDecision{}, fmt.Errorf("pending resume interrupt %d has unknown kind %q", index+1, p.Type)
	}
}

func (p PendingResume) MarshalJSON() ([]byte, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	wire := pendingResumeJSON{
		CommandID: p.CommandID, RunID: p.RunID, Replay: p.Replay,
		Interrupts: make([]pendingInterruptJSON, len(p.Decisions)),
	}
	for index, decision := range p.Decisions {
		encoded, err := newPendingInterruptJSON(decision.Interrupt, decision.Answer)
		if err != nil {
			return nil, err
		}
		wire.Interrupts[index] = encoded
	}
	return json.Marshal(wire, stateJSONOptions)
}

func (p *PendingResume) UnmarshalJSON(encoded []byte) error {
	var wire pendingResumeJSON
	if err := decodeStateJSON(encoded, &wire); err != nil {
		return err
	}
	decoded := PendingResume{
		CommandID: wire.CommandID, RunID: wire.RunID, Replay: wire.Replay,
		Decisions: make(conversation.InterruptDecisions, len(wire.Interrupts)),
	}
	for index, item := range wire.Interrupts {
		decision, err := item.decode(index)
		if err != nil {
			return err
		}
		decoded.Decisions[index] = decision
	}
	if err := decoded.validate(); err != nil {
		return err
	}
	*p = decoded
	return nil
}
