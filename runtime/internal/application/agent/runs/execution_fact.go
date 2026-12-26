package runs

import (
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	corechat "github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type ExecutorMember struct {
	MemberID    string `json:"memberId"`
	ParentID    string `json:"parentId,omitempty"`
	SpawnCallID string `json:"spawnCallId,omitempty"`
}

func (e ExecutorMember) Child() bool { return e.ParentID != "" }

func (e ExecutorMember) Validate() error {
	if err := validateOptionalMember(e.MemberID); err != nil {
		return fmt.Errorf("runs: %w", err)
	}
	if err := validateOptionalMember(e.ParentID); err != nil {
		return fmt.Errorf("runs: executor parent: %w", err)
	}
	if e.MemberID == "" {
		if e.ParentID != "" || e.SpawnCallID != "" {
			return errors.New("runs: empty executor member id cannot carry parent or spawn-call identity")
		}
		return nil
	}
	if e.ParentID == e.MemberID {
		return errors.New("runs: executor member cannot parent itself")
	}
	if e.ParentID == "" && e.SpawnCallID != "" {
		return errors.New("runs: root executor member cannot carry spawn-call identity")
	}
	return nil
}

type ExecutorEvent struct {
	Member  ExecutorMember
	Payload executorPayload
}

func (e ExecutorEvent) Validate() error {
	if e.Payload == nil {
		return errors.New("runs: executor event payload is required")
	}
	return e.Member.Validate()
}

type executorPayload interface {
	executorPayload()
}

type executorPayloadBase struct{}

func (executorPayloadBase) executorPayload() {}

type ExecutionFact interface {
	executorPayload
	executionFact()
}

type executionFactBase struct{ executorPayloadBase }

func (executionFactBase) executionFact() {}

type MessageDelta struct {
	executionFactBase
	Text string
}

type ReasoningDelta struct {
	executionFactBase
	Text string
}

type ToolOutputDelta struct {
	executionFactBase
	CallID string
	Text   string
}

// ModelCallStarted opens the conversation's next model call before its request
// leaves. The call carries the opening input of the Run and Inputs.
type ModelCallStarted struct {
	executionFactBase
	CallID  string
	Opening bool
	Inputs  []AppliedUserInput
}

type ModelCallCompleted struct {
	executionFactBase
	CallID  string
	Message *corechat.Message
}

type ModelObservation struct {
	Text      string
	Reasoning string
}

func ObserveModelOutput(parts iter.Seq[corechat.Part]) ModelObservation {
	var text, reasoning strings.Builder
	for part := range parts {
		switch part.Kind {
		case corechat.PartText, corechat.PartRefusal:
			text.WriteString(part.Text)
		case corechat.PartReasoning:
			reasoning.WriteString(part.Text)
		}
	}
	return ModelObservation{Text: text.String(), Reasoning: reasoning.String()}
}

// If this fact cannot be durably committed, the dispatcher must leave the call
// open and reconcile the Effect as unknown.
type ModelCallFailed struct {
	executionFactBase
	CallID      string
	Observation ModelObservation
}

type ToolCallStarted struct {
	executionFactBase
	CallID            string
	ModelCallSequence uint64
	ToolCallIndex     uint32
	SourceCallID      string
	// Tool is unset when the model proposed a name that the Run does not offer.
	Tool     tool.Identity
	ToolName string
	// Title is the Tool's own display name, recorded with the call.
	Title  string
	Input  transcript.ToolInput
	Effect toolcontract.Effect
}

func (t ToolCallStarted) invocation() transcript.ToolInvocation {
	return transcript.ToolInvocation{Name: t.ToolName, Title: t.Title, Tool: t.Tool, Input: t.Input}
}

type ToolPresentation struct {
	Result       *tool.Result
	Offload      *transcript.ToolResultOffload
	MutatedPaths []string
	Failure      *tool.Failure
}

// ToolCallPrepared starts a call that its plugin can answer for after a restart.
type ToolCallPrepared struct {
	executionFactBase
	Start   ToolCallStarted
	Context ExecutorCheckpoint
	// Caller is the invocation under which the plugin may call the host back.
	Caller framecall.Invocation
}

func (t ToolCallPrepared) validate() error {
	release, installed := plugin.ToolRelease(t.Start.Tool)
	if !installed || t.Caller.ID != t.Start.CallID || t.Caller.Origin != extension.Model || t.Caller.Parent == "" ||
		t.Caller.Target != plugin.InstallationTarget(release.InstallationID) {
		return errors.New("runs: the caller of a prepared Tool call must be the member that makes it")
	}
	return extension.ValidateInvocation(t.Caller)
}

type CompactionBoundary struct {
	Rewrite *conversation.Compaction
	executionFactBase
	Summary        string
	MessagesBefore int
	MessagesAfter  int
}

type MemberInterruption struct {
	MemberID  string
	RequestID string
	Interrupt Interrupt
}

// A control payload rather than an ExecutionFact: no single Run reducer may commit
// it, because the whole active tree suspends in one transaction.
type TreeInterrupted struct {
	executorPayloadBase
	checkpoint    ExecutorCheckpoint
	interruptions []MemberInterruption
}

func NewTreeInterrupted(
	checkpoint ExecutorCheckpoint,
	interruptions []MemberInterruption,
) (TreeInterrupted, error) {
	barrier := TreeInterrupted{
		checkpoint:    checkpoint.Clone(),
		interruptions: cloneMemberInterruptions(interruptions),
	}
	if err := barrier.validate(); err != nil {
		return TreeInterrupted{}, err
	}
	return barrier, nil
}

func cloneMemberInterruptions(values []MemberInterruption) []MemberInterruption {
	interruptions := make([]MemberInterruption, len(values))
	for index, value := range values {
		if value.Interrupt != nil {
			value.Interrupt = value.Interrupt.clone()
		}
		interruptions[index] = value
	}
	return interruptions
}

func (t TreeInterrupted) validate() error {
	if err := t.checkpoint.Validate(); err != nil {
		return fmt.Errorf("runs: executor tree interrupt has an invalid checkpoint: %w", err)
	}
	if len(t.interruptions) == 0 {
		return errors.New("runs: executor emitted an empty tree interrupt")
	}
	seen := make(map[inputRequestKey]struct{}, len(t.interruptions))
	for index, request := range t.interruptions {
		if err := ValidateMember(request.MemberID); err != nil {
			return fmt.Errorf("runs: tree interrupt request[%d] member: %w", index, err)
		}
		if err := validateRequest(request.RequestID); err != nil {
			return fmt.Errorf("runs: tree interrupt request[%d]: %w", index, err)
		}
		if err := validateInterrupt(request.Interrupt); err != nil {
			return fmt.Errorf("runs: tree interrupt request[%d]: %w", index, err)
		}
		key := inputRequestIdentity(request.MemberID, request.RequestID)
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf(
				"runs: member %q repeated request %q",
				request.MemberID,
				request.RequestID,
			)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func (t TreeInterrupted) validateFor(rootMemberID string, sessionID identity.SessionID) error {
	if err := t.validate(); err != nil {
		return err
	}
	if err := t.checkpoint.ValidateOwnership(rootMemberID, sessionID); err != nil {
		return fmt.Errorf("runs: executor tree interrupt checkpoint ownership: %w", err)
	}
	return nil
}

type SegmentEnded struct {
	executionFactBase
	Ending       run.Ending
	unknownCalls map[string]string
	Duration     time.Duration
}

func NewSegmentEnded(ending run.Ending, duration time.Duration) SegmentEnded {
	return SegmentEnded{Ending: ending, Duration: duration}
}

// AppliedUserInput is root user input queued in the root model mailbox. The
// mailbox order is the order in which inputs enter the model conversation.
type AppliedUserInput interface {
	ItemID() identity.ItemID
	Input() []transcript.ContentBlock
	appliedUserInput()
}

func (PreparedSteer) appliedUserInput() {}
func (ResumeInput) appliedUserInput()   {}

func (t ToolPresentation) clone() ToolPresentation {
	if t.Result != nil {
		t.Result = new(*t.Result)
	}
	if t.Offload != nil {
		t.Offload = new(*t.Offload)
	}
	if t.Failure != nil {
		t.Failure = new(*t.Failure)
	}
	t.MutatedPaths = slices.Clone(t.MutatedPaths)
	return t
}

// WithUnknownCalls adds why Tool calls of the tree have an unknown outcome, by
// call ID. The Run that owns a call records its reason.
func (s SegmentEnded) WithUnknownCalls(reasons map[string]string) SegmentEnded {
	s.unknownCalls = maps.Clone(reasons)
	return s
}
