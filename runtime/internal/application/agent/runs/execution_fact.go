package runs

import (
	"cmp"
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type ExecutorEvent struct {
	MemberID string
	Payload  executorPayload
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
	executorPayloadBase
	Text string
}

type ReasoningDelta struct {
	executorPayloadBase
	Text string
}

type ToolOutputDelta struct {
	executorPayloadBase
	CallID string
	Text   string
}

// ModelCallStarted opens the conversation's next model call before its request
// leaves. The call carries the opening input of the Run and Inputs.
type ModelCallStarted struct {
	executionFactBase
	Context *ExecutorCheckpoint
	CallID  string
	Opening bool
	Inputs  []AppliedUserInput
}

type ModelCallCompleted struct {
	executionFactBase
	CallID  string
	Message *chat.Message
}

type ModelObservation struct {
	Text      string
	Reasoning string
}

func ObserveModelOutput(parts iter.Seq[chat.Part]) ModelObservation {
	var text, reasoning []string
	for part := range parts {
		switch part.Kind {
		case chat.PartText, chat.PartRefusal:
			text = append(text, part.Text)
		case chat.PartReasoning:
			reasoning = append(reasoning, part.Text)
		}
	}
	return ModelObservation{Text: strings.Join(text, ""), Reasoning: strings.Join(reasoning, "")}
}

// If this fact cannot be durably committed, the dispatcher must leave the call
// open and reconcile the Effect as unknown.
type ModelCallFailed struct {
	executionFactBase
	CallID      string
	Observation ModelObservation
}

// CallID identifies one position in the issuing process's model responses.
// A continuation keeps that ID. SourceCallID belongs to the provider and can recur.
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

// ComparePosition orders calls of the same member as proposed by the model.
func (t ToolCallStarted) ComparePosition(other ToolCallStarted) int {
	if order := cmp.Compare(t.ModelCallSequence, other.ModelCallSequence); order != 0 {
		return order
	}
	return cmp.Compare(t.ToolCallIndex, other.ToolCallIndex)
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
		return errors.New("the caller of a prepared tool call must be the member that makes it")
	}
	return extension.ValidateInvocation(t.Caller)
}

type CompactionBoundary struct {
	executionFactBase
	Compaction conversation.Compaction
}

// CompactionCompleted ends a Run that was opened only to summarize its Session.
type CompactionCompleted struct {
	executionFactBase
	Compaction conversation.Compaction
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
			return fmt.Errorf("runs: member %q repeated request %q", request.MemberID, request.RequestID)
		}
		seen[key] = struct{}{}
	}
	return nil
}

// ExecutorFailed reports a failure outside a committed Scope exit.
// The producer transfers both maps to the Segment.
type ExecutorFailed struct {
	executorPayloadBase
	Cause         error
	ModelFailures map[string]run.Failure
	UnknownCalls  map[string]string
}

type SegmentEnded struct {
	executionFactBase
	Ending       run.Ending
	unknownCalls map[string]string
}

// Each Run records unknown outcomes only for calls it owns.
func NewSegmentEnded(ending run.Ending, unknownCalls map[string]string) SegmentEnded {
	return SegmentEnded{Ending: ending, unknownCalls: maps.Clone(unknownCalls)}
}

// AppliedUserInput is an accepted input in the model request's mailbox order.
type AppliedUserInput struct {
	ItemID identity.ItemID
	Body   transcript.UserMessageBody
}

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
