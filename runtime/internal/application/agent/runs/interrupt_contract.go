package runs

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/question"
	"github.com/Tangerg/scope/jsonschema"
)

type ApprovalPrompt struct {
	Tool tool.Identity
	// Name is the one under which the model called the Tool.
	Name        string
	Title       string
	InputSchema string
	CallID      string
	Arguments   tool.Arguments
	Cause       approval.PromptCause
}

type QuestionPrompt struct {
	Review    *plan.Review
	ToolName  string
	Arguments tool.Arguments
	Asker     *question.Asker
	Fields    []question.Field
}

type Interrupt interface {
	Type() run.InterruptType
	ToolCall() (string, tool.Arguments)
	Validate() error
	clone() Interrupt
}

func validateInterrupt(interrupt Interrupt) error {
	if interrupt == nil {
		return errors.New("interrupt has no prompt")
	}
	return interrupt.Validate()
}

func (ApprovalPrompt) Type() run.InterruptType { return run.InterruptApproval }
func (QuestionPrompt) Type() run.InterruptType { return run.InterruptQuestion }

func (a ApprovalPrompt) ToolCall() (string, tool.Arguments) { return a.Name, a.Arguments }

func (q QuestionPrompt) ToolCall() (string, tool.Arguments) { return q.ToolName, q.Arguments }

func (a ApprovalPrompt) Review() ApprovalReview {
	return ApprovalReview{ToolCallID: a.CallID, InputSchema: a.InputSchema, Cause: a.Cause}
}

func (a ApprovalPrompt) clone() Interrupt { return a }

func (q QuestionPrompt) clone() Interrupt {
	cloned := q.Question().Clone()
	q.Asker, q.Fields, q.Review = cloned.Asker, cloned.Fields, cloned.Review
	return q
}

func (a ApprovalPrompt) Validate() error {
	if err := a.Tool.Validate(); err != nil {
		return err
	}
	if !a.Tool.Ref.CalledAs(a.Name) {
		return errors.New("runs: approval names another tool than its source")
	}
	if err := ValidateInvocation(a.CallID); err != nil {
		return fmt.Errorf("runs: approval: %w", err)
	}
	if a.InputSchema == "" {
		return errors.New("runs: approval schema is required")
	}
	if !a.Cause.Valid() {
		return fmt.Errorf("runs: unknown approval cause %q", a.Cause)
	}
	return nil
}

func (q QuestionPrompt) Validate() error {
	if strings.TrimSpace(q.ToolName) == "" {
		return errors.New("runs: question tool name is required")
	}
	if q.Review != nil && q.Review.Decision != nil {
		return errors.New("runs: question prompt is already resolved")
	}
	if err := q.Question().Validate(); err != nil {
		return fmt.Errorf("runs: question: %w", err)
	}
	return nil
}

func (q QuestionPrompt) Question() transcript.Question {
	return transcript.Question{Asker: q.Asker, Fields: q.Fields, Review: q.Review}
}

func (a ApprovalPrompt) EffectiveTarget(edited *tool.Arguments) (tool.ApprovalTarget, error) {
	arguments := a.Arguments
	if edited != nil {
		arguments = *edited
		if err := a.validateEdits(arguments); err != nil {
			return tool.ApprovalTarget{}, err
		}
	}
	schema, err := jsonschema.Parse([]byte(a.InputSchema))
	if err != nil {
		return tool.ApprovalTarget{}, fmt.Errorf("%w: approval input schema: %w", ErrExecutorStateLost, err)
	}
	if err := schema.Validate([]byte(arguments.Canonical())); err != nil {
		return tool.ApprovalTarget{}, fmt.Errorf("%w: effective arguments do not satisfy the captured tool schema: %w", ErrInvalidInterruptResponse, err)
	}
	target, err := a.Tool.Ref.ApprovalTarget(arguments)
	if err != nil {
		return tool.ApprovalTarget{}, fmt.Errorf("%w: %w", ErrInvalidInterruptResponse, err)
	}
	return target, nil
}

func (a ApprovalPrompt) Remember(sessionID identity.SessionID, workspaceID string, effective tool.ApprovalTarget, scope approval.Scope, decision approval.Decision) approval.RememberRequest {
	return approval.RememberRequest{Scope: scope, SessionID: sessionID, WorkspaceID: workspaceID, Tool: a.Tool, Decision: decision, Input: effective}
}
