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

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/jsonschema"
)

type ApprovalPrompt struct {
	Tool              tool.Ref
	Title             string
	QualifiedName     bool
	SourceFingerprint framevalue.Digest
	InputSchema       string
	CallID            string
	Arguments         tool.Arguments
	Cause             approval.PromptCause
}

type QuestionPrompt struct {
	Review    *plan.Review
	ToolName  string
	Arguments tool.Arguments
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
		return errors.New("runs: interrupt has no prompt")
	}
	return interrupt.Validate()
}

func (ApprovalPrompt) Type() run.InterruptType { return run.InterruptApproval }
func (QuestionPrompt) Type() run.InterruptType { return run.InterruptQuestion }

func (a ApprovalPrompt) ToolCall() (string, tool.Arguments) {
	return a.Tool.PublishedName(a.QualifiedName), a.Arguments
}

func (q QuestionPrompt) ToolCall() (string, tool.Arguments) { return q.ToolName, q.Arguments }

func (a ApprovalPrompt) Review() ApprovalReview {
	return ApprovalReview{ToolCallID: a.CallID, InputSchema: a.InputSchema, Cause: a.Cause}
}

func (a ApprovalPrompt) clone() Interrupt { return a }

func (q QuestionPrompt) clone() Interrupt {
	cloned := q.Question().Clone()
	q.Fields, q.Review = cloned.Fields, cloned.Review
	return q
}

func (a ApprovalPrompt) Validate() error {
	if a.QualifiedName && a.Tool.Kind() != tool.MCPKind {
		return errors.New("runs: only a remote tool has a qualified name")
	}
	if err := a.Tool.ValidateFingerprint(a.SourceFingerprint); err != nil {
		return err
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
	return transcript.Question{Fields: q.Fields, Review: q.Review}
}

func (a ApprovalPrompt) EffectiveArguments(edited *tool.Arguments) (tool.Arguments, error) {
	arguments := a.Arguments
	if edited != nil {
		arguments = *edited
		if err := a.validateEdits(arguments); err != nil {
			return tool.Arguments{}, err
		}
	}
	schema, err := jsonschema.Parse([]byte(a.InputSchema))
	if err != nil {
		return tool.Arguments{}, fmt.Errorf("%w: approval input schema: %w", ErrExecutorStateLost, err)
	}
	if err := schema.Validate([]byte(arguments.Canonical())); err != nil {
		return tool.Arguments{}, fmt.Errorf("%w: effective arguments do not satisfy the captured tool schema: %w", ErrInvalidInterruptResponse, err)
	}
	if _, err := a.Tool.ApprovalSubject(arguments); err != nil {
		return tool.Arguments{}, fmt.Errorf("%w: %w", ErrInvalidInterruptResponse, err)
	}
	return arguments, nil
}

func (a ApprovalPrompt) Remember(sessionID identity.SessionID, workspaceID string, effective tool.Arguments, scope approval.Scope, decision approval.Decision) approval.RememberRequest {
	return approval.RememberRequest{Scope: scope, SessionID: sessionID, WorkspaceID: workspaceID, Tool: a.Tool, SourceFingerprint: a.SourceFingerprint, Decision: decision, Arguments: effective}
}
