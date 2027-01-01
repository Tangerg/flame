package transcript

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/instant"
	"github.com/Tangerg/flame/sdk/go/question"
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

func (b ToolCallBody) OutcomeUnknown() bool {
	return b.Failure != nil && b.Failure.Kind == tool.FailureUnknown
}

// Denied reports that a person refused the call, which then never ran. Their
// decision holds the reason, however the Run ended.
func (b ToolCallBody) Denied() bool {
	return b.Approval != nil && b.Approval.Decision() == approval.Deny
}

type CompactionBody struct{ conversation.Compaction }

func (UserMessageBody) Kind() ItemKind  { return UserMessage }
func (AgentMessageBody) Kind() ItemKind { return AgentMessage }
func (ReasoningBody) Kind() ItemKind    { return Reasoning }
func (QuestionBody) Kind() ItemKind     { return QuestionItem }
func (ToolCallBody) Kind() ItemKind     { return ToolCall }
func (CompactionBody) Kind() ItemKind   { return Compaction }

func (b UserMessageBody) validate(status ItemStatus, _ time.Time) error {
	if status != ItemCompleted {
		return errors.New("transcript: userMessage must be complete")
	}
	return b.Validate()
}

func (b UserMessageBody) Validate() error {
	switch b.Origin {
	case UserInputOpening, UserInputResume, UserInputSteer:
	default:
		return fmt.Errorf("transcript: unknown user input origin %q", b.Origin)
	}
	return validateMessageContent(b.Content, ContentBlock.ValidateUserInput)
}

func (b AgentMessageBody) validate(status ItemStatus, _ time.Time) error {
	if status != ItemCompleted && status != ItemIncomplete {
		return errors.New("transcript: agentMessage must be complete or incomplete")
	}
	if !b.Phase.Valid() {
		return fmt.Errorf("transcript: unknown agent message phase %q", b.Phase)
	}
	return validateMessageContent(b.Content, ContentBlock.Validate)
}

func (b ReasoningBody) validate(status ItemStatus, _ time.Time) error {
	if status != ItemCompleted && status != ItemIncomplete {
		return errors.New("transcript: reasoning must be complete or incomplete")
	}
	if b.Text == "" {
		return errors.New("transcript: reasoning has no text")
	}
	return nil
}

func (b QuestionBody) validate(status ItemStatus, _ time.Time) error {
	if (status == ItemCompleted) != b.Question.Answered() {
		return errors.New("transcript: only an answered question can be complete")
	}
	return b.Question.Validate()
}

func (b ToolCallBody) validate(status ItemStatus, occurredAt time.Time) error {
	if err := b.Invocation.Validate(status == ItemRunning); err != nil {
		return err
	}
	if b.Approval != nil {
		if !b.Approval.Decision().Valid() {
			return errors.New("transcript: tool approval requires a decision")
		}
		if edit := b.Approval.EditedArguments(); edit != nil && edit.Equal(b.Invocation.Input.Arguments()) {
			return errors.New("transcript: approved edit must change the proposal")
		}
	}
	if b.Failure != nil {
		if err := b.Failure.Validate(); err != nil {
			return fmt.Errorf("transcript: tool failure: %w", err)
		}
	}
	if err := b.validateTerminalFacts(status); err != nil {
		return err
	}
	if err := b.validateAcknowledgement(); err != nil {
		return err
	}
	return b.validateTiming(occurredAt)
}

func (b ToolCallBody) validateAcknowledgement() error {
	if b.AcknowledgedAt.IsZero() {
		return nil
	}
	if !b.OutcomeUnknown() {
		return errors.New("transcript: only an unknown tool call outcome can be acknowledged")
	}
	if b.AcknowledgedAt.Before(b.FinishedAt) {
		return errors.New("transcript: tool call acknowledgement precedes its end")
	}
	return instant.Validate(b.AcknowledgedAt)
}

func (b ToolCallBody) validateTerminalFacts(status ItemStatus) error {
	switch status {
	case ItemRunning:
		if !b.FinishedAt.IsZero() || b.ExecutionDuration != nil || b.Failure != nil {
			return errors.New("transcript: running tool call carries terminal facts")
		}
	case ItemCompleted:
		if b.FinishedAt.IsZero() || b.ExecutionDuration == nil || b.Failure != nil || b.Denied() {
			return errors.New("transcript: completed tool call has invalid terminal facts")
		}
	case ItemIncomplete:
		if b.FinishedAt.IsZero() || b.Failure == nil {
			return errors.New("transcript: incomplete tool call has invalid terminal facts")
		}
		if b.Denied() && (b.Failure.Kind != tool.FailureRejected || b.ExecutionDuration != nil || b.Invocation.Result != nil) {
			return errors.New("transcript: denied tool call ran")
		}
		if b.OutcomeUnknown() && b.Invocation.Result != nil {
			return errors.New("transcript: tool call has a result and an unknown outcome")
		}
	}
	return nil
}

func (b ToolCallBody) validateTiming(occurredAt time.Time) error {
	if err := instant.Validate(b.FinishedAt); err != nil {
		return fmt.Errorf("transcript: %w", err)
	}
	if !b.FinishedAt.IsZero() && b.FinishedAt.Before(occurredAt) {
		return errors.New("transcript: tool call finish time precedes its occurrence")
	}
	if b.ExecutionDuration == nil {
		return nil
	}
	if *b.ExecutionDuration < 0 {
		return errors.New("transcript: tool call execution duration is negative")
	}
	if *b.ExecutionDuration > b.FinishedAt.Sub(occurredAt) {
		return errors.New("transcript: tool call execution duration exceeds its lifecycle")
	}
	return nil
}

func (b CompactionBody) validate(status ItemStatus, _ time.Time) error {
	if status != ItemCompleted {
		return errors.New("transcript: compaction must be complete")
	}
	return b.Compaction.Validate()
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

func (b UserMessageBody) clone() Body { return b.Clone() }

func (b UserMessageBody) Clone() UserMessageBody {
	return UserMessageBody{Origin: b.Origin, Content: CloneContent(b.Content)}
}

func (b AgentMessageBody) clone() Body {
	return AgentMessageBody{Phase: b.Phase, Content: CloneContent(b.Content)}
}

func (b ReasoningBody) clone() Body { return b }

func (b QuestionBody) clone() Body {
	return QuestionBody{Question: b.Question.Clone()}
}

func (b ToolCallBody) clone() Body { return b.cloned() }

func (b ToolCallBody) cloned() ToolCallBody {
	b.Invocation = b.Invocation.clone()
	if b.Approval != nil {
		b.Approval = new(*b.Approval)
	}
	if b.ExecutionDuration != nil {
		b.ExecutionDuration = new(*b.ExecutionDuration)
	}
	if b.Failure != nil {
		b.Failure = new(*b.Failure)
	}
	return b
}

func (b CompactionBody) clone() Body { return CompactionBody{b.Compaction.Clone()} }

func (b UserMessageBody) equal(other Body) bool {
	o, ok := other.(UserMessageBody)
	return ok && b.Origin == o.Origin && slices.EqualFunc(b.Content, o.Content, ContentBlock.Equal)
}

func (b AgentMessageBody) equal(other Body) bool {
	o, ok := other.(AgentMessageBody)
	return ok && b.Phase == o.Phase && slices.EqualFunc(b.Content, o.Content, ContentBlock.Equal)
}

func (b ReasoningBody) equal(other Body) bool {
	o, ok := other.(ReasoningBody)
	return ok && b == o
}

func (b QuestionBody) equal(other Body) bool {
	o, ok := other.(QuestionBody)
	return ok && b.Question.Equal(o.Question)
}

func (b ToolCallBody) equal(other Body) bool {
	o, ok := other.(ToolCallBody)
	return ok && b.Invocation.Equal(o.Invocation) &&
		equalPointers(b.Approval, o.Approval) && b.FinishedAt.Equal(o.FinishedAt) &&
		equalPointers(b.ExecutionDuration, o.ExecutionDuration) && equalPointers(b.Failure, o.Failure) &&
		b.AcknowledgedAt.Equal(o.AcknowledgedAt)
}

func (b CompactionBody) equal(other Body) bool {
	o, ok := other.(CompactionBody)
	return ok && reflect.DeepEqual(b.Compaction, o.Compaction)
}

func equalPointers[T comparable](left, right *T) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func (t ToolInvocation) Validate(pending bool) error {
	if strings.TrimSpace(t.Name) == "" || t.Name != strings.TrimSpace(t.Name) {
		return errors.New("transcript: tool name is required without surrounding whitespace")
	}
	if !t.Tool.IsZero() {
		if err := t.Tool.Validate(); err != nil {
			return err
		}
		if !t.Tool.Ref.CalledAs(t.Name) {
			return errors.New("transcript: a call names another tool than its source")
		}
	}
	if pending && (t.Result != nil || t.Offload != nil) {
		return errors.New("transcript: pending tool invocation carries a result")
	}
	if t.Offload != nil {
		if err := t.Offload.ValidateResult(t.Result); err != nil {
			return fmt.Errorf("transcript: tool offload: %w", err)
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
		Review:   q.Review.Clone(),
		Asker:    q.Asker.Clone(),
		Fields:   question.CloneAll(q.Fields),
		Answers:  question.CloneAll(q.Answers),
		Declined: q.Declined,
	}
}
