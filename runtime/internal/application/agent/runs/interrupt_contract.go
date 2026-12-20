package runs

import (
	"context"
	"errors"
	"fmt"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/scope/jsonschema"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type InterruptFunc func(context.Context, toolcontract.Invocation, Interrupt) (run.InterruptResolution, *toolcontract.InputRequest, error)

type ApprovalPrompt struct {
	Tool              tool.Ref
	Title             string
	QualifiedName     bool
	SourceFingerprint framevalue.Digest
	InputSchema       string
	CallID            string
	Arguments         string
	SafetyClass       tool.SafetyClass
	Cause             approval.PromptCause
}

type QuestionPrompt struct {
	Review    *plan.Review
	ToolName  string
	Arguments string
	Fields    []transcript.QuestionField
}

type Interrupt interface {
	Type() run.InterruptType
	ToolCall() (name, arguments string)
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

func (a ApprovalPrompt) ToolCall() (name, arguments string) {
	return a.Tool.PublishedName(a.QualifiedName), a.Arguments
}

func (q QuestionPrompt) ToolCall() (name, arguments string) { return q.ToolName, q.Arguments }

func (a ApprovalPrompt) clone() Interrupt { return a }

func (q QuestionPrompt) clone() Interrupt {
	q.Fields = q.question().Fields
	q.Review = q.Review.Clone()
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
	if err := validateArguments(a.Arguments); err != nil {
		return fmt.Errorf("runs: approval arguments: %w", err)
	}
	if !a.SafetyClass.Valid() {
		return fmt.Errorf("runs: unknown approval safety class %q", a.SafetyClass)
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
	if err := validateArguments(q.Arguments); err != nil {
		return fmt.Errorf("runs: question arguments: %w", err)
	}
	if q.Review != nil && q.Review.Decision != nil {
		return errors.New("runs: question prompt is already resolved")
	}
	if err := q.question().Validate(); err != nil {
		return fmt.Errorf("runs: question: %w", err)
	}
	return nil
}

func (q QuestionPrompt) question() transcript.Question {
	fields := slices.Clone(q.Fields)
	for index := range fields {
		fields[index].Options = slices.Clone(fields[index].Options)
	}
	return transcript.Question{Fields: fields, Review: q.Review.Clone()}
}

func validateArguments(arguments string) error {
	if strings.TrimSpace(arguments) == "" {
		return fmt.Errorf("%w: value is required", tool.ErrInvalidArguments)
	}
	_, err := tool.ParseArguments(arguments)
	return err
}

func (a ApprovalPrompt) EffectiveArguments(edited string) (tool.Arguments, error) {
	raw := a.Arguments
	if edited != "" {
		raw = edited
	}
	arguments, err := tool.ParseArguments(raw)
	if err != nil {
		return tool.Arguments{}, fmt.Errorf("%w: %w", ErrInvalidInterruptResponse, err)
	}
	if edited != "" {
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
