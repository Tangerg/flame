package runs

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type ApprovalPrompt struct {
	Tool              tool.Ref
	Title             string
	QualifiedName     bool
	SourceFingerprint framevalue.Digest
	CallID            string
	Arguments         tool.Arguments
	Cause             approval.PromptCause
}

type QuestionPrompt struct {
	ToolName  string
	Arguments tool.Arguments
	Fields    []transcript.QuestionField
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
	return ApprovalReview{ToolCallID: a.CallID, ToolRef: a.Tool, SourceFingerprint: a.SourceFingerprint, Cause: a.Cause}
}

func (a ApprovalPrompt) clone() Interrupt { return a }

func (q QuestionPrompt) clone() Interrupt {
	q.Fields = q.question().Clone().Fields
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
	if !a.Cause.Valid() {
		return fmt.Errorf("runs: unknown approval cause %q", a.Cause)
	}
	return nil
}

func (q QuestionPrompt) Validate() error {
	if strings.TrimSpace(q.ToolName) == "" {
		return errors.New("runs: question tool name is required")
	}
	if err := q.question().Validate(); err != nil {
		return fmt.Errorf("runs: question: %w", err)
	}
	return nil
}

func (q QuestionPrompt) question() transcript.Question {
	return transcript.Question{Fields: q.Fields}
}
