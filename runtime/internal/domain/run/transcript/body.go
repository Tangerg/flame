package transcript

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/instant"
	questioncontract "github.com/Tangerg/flame/sdk/go/question"
)

type Body interface {
	Kind() ItemKind
	validate(status ItemStatus, occurredAt time.Time) error
	clone() Body
	equal(Body) bool
}

type UserMessageBody struct {
	Origin  UserInputOrigin
	Content []ContentBlock
}

type UserInputOrigin string

const (
	UserInputOpening UserInputOrigin = "opening"
	UserInputResume  UserInputOrigin = "resume"
	UserInputSteer   UserInputOrigin = "steer"
)

type AgentMessageBody struct {
	Phase   MessagePhase
	Content []ContentBlock
}

type ReasoningBody struct {
	Text     string
	Redacted bool
}

type QuestionBody struct {
	Question Question
}

type ToolCallBody struct {
	Invocation        ToolInvocation
	Approval          *approval.Resolution
	FinishedAt        time.Time
	ExecutionDuration *time.Duration
	Failure           *tool.Failure
	// When a person chose to go on without knowing what the call did.
	AcknowledgedAt time.Time
}

func (p ToolCallBody) OutcomeUnknown() bool {
	return p.Failure != nil && p.Failure.Kind == tool.FailureUnknown
}

// Denied reports that a person refused the call, which then never ran. Their
// decision holds the reason, however the Run ended.
func (p ToolCallBody) Denied() bool {
	return p.Approval != nil && p.Approval.Decision() == approval.Deny
}

type CompactionBody struct {
	Summary         string
	DroppedMessages int
}

func (UserMessageBody) Kind() ItemKind  { return UserMessage }
func (AgentMessageBody) Kind() ItemKind { return AgentMessage }
func (ReasoningBody) Kind() ItemKind    { return Reasoning }
func (QuestionBody) Kind() ItemKind     { return QuestionItem }
func (ToolCallBody) Kind() ItemKind     { return ToolCall }
func (CompactionBody) Kind() ItemKind   { return Compaction }

func (p UserMessageBody) validate(status ItemStatus, _ time.Time) error {
	if status != ItemCompleted {
		return errors.New("transcript: userMessage must be complete")
	}
	switch p.Origin {
	case UserInputOpening, UserInputResume, UserInputSteer:
	default:
		return fmt.Errorf("transcript: unknown user input origin %q", p.Origin)
	}
	return validateMessageContent(p.Content, ContentBlock.ValidateUserInput)
}

func (p AgentMessageBody) validate(status ItemStatus, _ time.Time) error {
	if status != ItemCompleted && status != ItemIncomplete {
		return errors.New("transcript: agentMessage must be complete or incomplete")
	}
	if !p.Phase.Valid() {
		return fmt.Errorf("transcript: unknown AgentMessage phase %q", p.Phase)
	}
	return validateMessageContent(p.Content, ContentBlock.Validate)
}

func (p ReasoningBody) validate(status ItemStatus, _ time.Time) error {
	if status != ItemCompleted && status != ItemIncomplete {
		return errors.New("transcript: reasoning must be complete or incomplete")
	}
	if p.Text == "" {
		return errors.New("transcript: reasoning has no text")
	}
	return nil
}

func (p QuestionBody) validate(status ItemStatus, _ time.Time) error {
	if status != ItemCompleted {
		return errors.New("transcript: question must be complete")
	}
	return p.Question.Validate()
}

func (p ToolCallBody) validate(status ItemStatus, occurredAt time.Time) error {
	if err := p.Invocation.Validate(status == ItemRunning); err != nil {
		return err
	}
	if p.Approval != nil && !p.Approval.Decision().Valid() {
		return errors.New("transcript: Tool approval requires a decision")
	}
	if p.Failure != nil {
		if err := p.Failure.Validate(); err != nil {
			return fmt.Errorf("transcript: Tool failure: %w", err)
		}
	}
	if err := p.validateTerminalFacts(status); err != nil {
		return err
	}
	if err := p.validateAcknowledgement(); err != nil {
		return err
	}
	return p.validateTiming(occurredAt)
}

func (p ToolCallBody) validateAcknowledgement() error {
	if p.AcknowledgedAt.IsZero() {
		return nil
	}
	if !p.OutcomeUnknown() {
		return errors.New("transcript: only an unknown ToolCall outcome can be acknowledged")
	}
	if p.AcknowledgedAt.Before(p.FinishedAt) {
		return errors.New("transcript: ToolCall acknowledgement precedes its end")
	}
	return instant.Validate(p.AcknowledgedAt)
}

func (p ToolCallBody) validateTerminalFacts(status ItemStatus) error {
	switch status {
	case ItemRunning:
		if !p.FinishedAt.IsZero() || p.ExecutionDuration != nil || p.Failure != nil {
			return errors.New("transcript: running ToolCall carries terminal facts")
		}
	case ItemCompleted:
		if p.FinishedAt.IsZero() || p.ExecutionDuration == nil || p.Failure != nil || p.Denied() {
			return errors.New("transcript: completed ToolCall has invalid terminal facts")
		}
	case ItemIncomplete:
		if p.FinishedAt.IsZero() || p.Failure == nil {
			return errors.New("transcript: incomplete ToolCall has invalid terminal facts")
		}
		if p.Denied() && (p.Failure.Kind != tool.FailureRejected || p.ExecutionDuration != nil || p.Invocation.Result != nil) {
			return errors.New("transcript: denied ToolCall ran")
		}
		if p.OutcomeUnknown() && p.Invocation.Result != nil {
			return errors.New("transcript: ToolCall has a result and an unknown outcome")
		}
	}
	return nil
}

func (p ToolCallBody) validateTiming(occurredAt time.Time) error {
	if err := instant.Validate(p.FinishedAt); err != nil {
		return fmt.Errorf("transcript: %w", err)
	}
	if !p.FinishedAt.IsZero() && p.FinishedAt.Before(occurredAt) {
		return errors.New("transcript: ToolCall finish time precedes its occurrence")
	}
	if p.ExecutionDuration == nil {
		return nil
	}
	if *p.ExecutionDuration < 0 {
		return errors.New("transcript: ToolCall execution duration is negative")
	}
	if *p.ExecutionDuration > p.FinishedAt.Sub(occurredAt) {
		return errors.New("transcript: ToolCall execution duration exceeds its lifecycle")
	}
	return nil
}

func (p CompactionBody) validate(status ItemStatus, _ time.Time) error {
	if status != ItemCompleted {
		return errors.New("transcript: compaction must be complete")
	}
	if strings.TrimSpace(p.Summary) == "" {
		return errors.New("transcript: compaction summary is required")
	}
	if p.Summary != strings.TrimSpace(p.Summary) {
		return errors.New("transcript: compaction summary is not canonical")
	}
	if p.DroppedMessages < 0 {
		return errors.New("transcript: dropped messages must not be negative")
	}
	return nil
}

func validateMessageContent(content []ContentBlock, validate func(ContentBlock) error) error {
	if len(content) == 0 {
		return errors.New("transcript: message has no content")
	}
	for index, block := range content {
		if err := validate(block); err != nil {
			return fmt.Errorf("transcript: content %d: %w", index, err)
		}
	}
	return nil
}

func (p UserMessageBody) clone() Body {
	return UserMessageBody{Origin: p.Origin, Content: CloneContent(p.Content)}
}

func (p AgentMessageBody) clone() Body {
	return AgentMessageBody{Phase: p.Phase, Content: CloneContent(p.Content)}
}

func (p ReasoningBody) clone() Body { return p }

func (p QuestionBody) clone() Body {
	return QuestionBody{Question: p.Question.Clone()}
}

func (p ToolCallBody) clone() Body { return p.cloned() }

func (p ToolCallBody) cloned() ToolCallBody {
	p.Invocation = p.Invocation.clone()
	if p.Approval != nil {
		p.Approval = new(*p.Approval)
	}
	if p.ExecutionDuration != nil {
		p.ExecutionDuration = new(*p.ExecutionDuration)
	}
	if p.Failure != nil {
		p.Failure = new(*p.Failure)
	}
	return p
}

func (p CompactionBody) clone() Body { return p }

func (p UserMessageBody) equal(other Body) bool {
	o, ok := other.(UserMessageBody)
	return ok && p.Origin == o.Origin && slices.EqualFunc(p.Content, o.Content, ContentBlock.Equal)
}

func (p AgentMessageBody) equal(other Body) bool {
	o, ok := other.(AgentMessageBody)
	return ok && p.Phase == o.Phase && slices.EqualFunc(p.Content, o.Content, ContentBlock.Equal)
}

func (p ReasoningBody) equal(other Body) bool {
	o, ok := other.(ReasoningBody)
	return ok && p == o
}

func (p QuestionBody) equal(other Body) bool {
	o, ok := other.(QuestionBody)
	return ok && p.Question.Equal(o.Question)
}

func (p ToolCallBody) equal(other Body) bool {
	o, ok := other.(ToolCallBody)
	return ok && p.Invocation.Equal(o.Invocation) &&
		equalPointers(p.Approval, o.Approval) && p.FinishedAt.Equal(o.FinishedAt) &&
		equalPointers(p.ExecutionDuration, o.ExecutionDuration) && equalPointers(p.Failure, o.Failure) &&
		p.AcknowledgedAt.Equal(o.AcknowledgedAt)
}

func (p CompactionBody) equal(other Body) bool {
	o, ok := other.(CompactionBody)
	return ok && p == o
}

func equalPointers[T comparable](left, right *T) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func (t ToolInvocation) Validate(pending bool) error {
	if strings.TrimSpace(t.Name) == "" || t.Name != strings.TrimSpace(t.Name) {
		return errors.New("transcript: Tool name is required without surrounding whitespace")
	}
	if t.Source != (tool.Ref{}) || !t.SourceFingerprint.IsZero() {
		if err := t.Source.ValidateFingerprint(t.SourceFingerprint); err != nil {
			return err
		}
		if !t.Source.MatchesPublishedName(t.Name) {
			return errors.New("transcript: Tool name differs from its captured source")
		}
	}
	if pending && (t.Result != nil || t.Offload != nil) {
		return errors.New("transcript: pending Tool invocation carries a result")
	}
	if t.Offload != nil {
		if err := t.Offload.ValidateResult(t.Result); err != nil {
			return fmt.Errorf("transcript: Tool offload: %w", err)
		}
	}
	return nil
}

func (t ToolInvocation) clone() ToolInvocation {
	if t.Result != nil {
		t.Result = new(*t.Result)
	}
	if t.Offload != nil {
		t.Offload = new(*t.Offload)
	}
	return t
}

func (q Question) Clone() Question {
	return Question{
		Review:  q.Review.Clone(),
		Fields:  questioncontract.CloneAll(q.Fields),
		Answers: questioncontract.CloneAll(q.Answers),
	}
}
