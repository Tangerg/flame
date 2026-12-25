package workbench

import (
	json "encoding/json/v2"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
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

func (p PendingResume) Command() conversation.RespondRun {
	return conversation.RespondRun{CommandID: p.CommandID, Decisions: p.Decisions.Clone()}
}

func (p PendingResume) clone() PendingResume {
	p.Decisions = p.Decisions.Clone()
	return p
}

func (p PendingResume) equal(other PendingResume) bool {
	return p.CommandID == other.CommandID && p.RunID == other.RunID && p.Replay == other.Replay && p.Decisions.Equal(other.Decisions)
}

type pendingResumeJSON struct {
	CommandID authoring.CommandID   `json:"commandId"`
	RunID     string                `json:"runId"`
	Decisions []pendingDecisionJSON `json:"decisions"`
	Replay    authoring.ReplayGuard `json:"replay"`
}

// pendingDecisionJSON has one of the kinds of request with the answer to it.
type pendingDecisionJSON struct {
	Approval   *answered[conversation.Approval, conversation.ApprovalAnswer] `json:"approval,omitzero"`
	Question   *answered[conversation.Question, conversation.QuestionAnswer] `json:"question,omitzero"`
	PlanReview *answered[conversation.PlanReview, conversation.PlanAnswer]   `json:"planReview,omitzero"`
}

type answered[I conversation.Interrupt, A conversation.Answer] struct {
	Request I `json:"request"`
	Answer  A `json:"answer"`
}

func (a *answered[I, A]) decision() conversation.InterruptDecision {
	return conversation.InterruptDecision{Interrupt: a.Request, Answer: a.Answer}
}

func encodeDecision(decision conversation.InterruptDecision) (pendingDecisionJSON, error) {
	var encoded pendingDecisionJSON
	switch request := decision.Interrupt.(type) {
	case conversation.Approval:
		if answer, ok := decision.Answer.(conversation.ApprovalAnswer); ok {
			encoded.Approval = &answered[conversation.Approval, conversation.ApprovalAnswer]{request, answer}
			return encoded, nil
		}
	case conversation.Question:
		if answer, ok := decision.Answer.(conversation.QuestionAnswer); ok {
			encoded.Question = &answered[conversation.Question, conversation.QuestionAnswer]{request, answer}
			return encoded, nil
		}
	case conversation.PlanReview:
		if answer, ok := decision.Answer.(conversation.PlanAnswer); ok {
			encoded.PlanReview = &answered[conversation.PlanReview, conversation.PlanAnswer]{request, answer}
			return encoded, nil
		}
	}
	return encoded, fmt.Errorf("pending resume: %T cannot be answered with %T", decision.Interrupt, decision.Answer)
}

func (p pendingDecisionJSON) decode() (conversation.InterruptDecision, error) {
	switch {
	case p.Approval != nil && p.Question == nil && p.PlanReview == nil:
		return p.Approval.decision(), nil
	case p.Question != nil && p.Approval == nil && p.PlanReview == nil:
		return p.Question.decision(), nil
	case p.PlanReview != nil && p.Approval == nil && p.Question == nil:
		return p.PlanReview.decision(), nil
	default:
		return conversation.InterruptDecision{}, errors.New("pending resume: a decision needs exactly one kind")
	}
}

func (p PendingResume) MarshalJSON() ([]byte, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	wire := pendingResumeJSON{
		CommandID: p.CommandID, RunID: p.RunID, Replay: p.Replay,
		Decisions: make([]pendingDecisionJSON, len(p.Decisions)),
	}
	for index, decision := range p.Decisions {
		encoded, err := encodeDecision(decision)
		if err != nil {
			return nil, err
		}
		wire.Decisions[index] = encoded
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
		Decisions: make(conversation.InterruptDecisions, len(wire.Decisions)),
	}
	for index, item := range wire.Decisions {
		decision, err := item.decode()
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
