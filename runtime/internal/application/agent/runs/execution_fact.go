package runs

import (
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	corechat "github.com/Tangerg/scope/core/chat"
)

type ExecutorMember struct {
	MemberID    string
	ParentID    string
	SpawnCallID string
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

// InputDispatch binds newly applied inputs to the logical call that consumes
// them. Provider message metadata is opaque replay state and cannot be used
// for correlation: it would pin each user message across compaction.
type InputDispatch struct {
	Opening bool
	Items   []identity.ItemID
}

type ModelCallStarted struct {
	Requested flamemodel.Selection
	Inputs    InputDispatch
	executionFactBase
	Purpose run.ModelCallPurpose
	CallID  string
}

type ModelCallCompleted struct {
	executionFactBase
	Endpoint                 modelref.EndpointObservation
	FirstOutputLatencyMillis *int64
	Message                  *corechat.Message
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

// If this fact cannot be durably committed, the dispatcher must leave the
// invocation open and reconcile the Effect as unknown.
type ModelCallFailed struct {
	Endpoint    *modelref.EndpointObservation
	Observation ModelObservation
	executionFactBase
	FirstOutputLatencyMillis *int64
	CallID                   string
}

func (f ModelCallFailed) validateFor(purpose run.ModelCallPurpose) error {
	if purpose == run.ModelIndependent && (f.Observation != (ModelObservation{}) || f.FirstOutputLatencyMillis != nil) {
		return fmt.Errorf("%w: independent model failure carries conversation state", errExecutorContract)
	}
	if f.Endpoint != nil && f.Endpoint.CallerID() != f.CallID {
		return fmt.Errorf("%w: physical endpoint belongs to another logical call", errExecutorContract)
	}
	return nil
}

type ToolCallStarted struct {
	executionFactBase
	CallID            string
	ModelCallSequence uint64
	ToolCallIndex     uint32
	SourceCallID      string
	Source            tool.Ref
	SourceFingerprint framevalue.Digest
	ToolName          string
	// Title is the installed Tool's own display name, recorded with the call.
	Title       string
	Input       transcript.ToolInput
	SafetyClass tool.SafetyClass
}

func (t ToolCallStarted) MatchesCapturedRef(ref tool.Ref) bool {
	return ref.MatchesPublishedName(t.ToolName) && (t.Source == (tool.Ref{}) || t.Source == ref)
}

type ToolPresentation struct {
	Result       *tool.Result
	Offload      *transcript.ToolResultOffload
	MutatedPaths []string
	Failure      *tool.Failure
}

type ToolCallPrepared struct {
	executionFactBase
	Start   ToolCallStarted
	Context ExecutorCheckpoint
	Caller  plugin.ToolCaller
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
	Ending            run.Ending
	unresolvedEffects []run.UnresolvedEffect
	cancellation      CancellationID
	Duration          time.Duration
}

func NewSegmentEnded(ending run.Ending, duration time.Duration) SegmentEnded {
	return SegmentEnded{Ending: ending, Duration: duration}
}

func NewCancellationEnded(cancellation CancellationID, duration time.Duration) SegmentEnded {
	return SegmentEnded{Ending: run.Canceled{}, Duration: duration, cancellation: cancellation}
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

type UserInputsApplied struct {
	executionFactBase
	Inputs []AppliedUserInput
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

func (s SegmentEnded) WithUnresolvedEffects(effects []run.UnresolvedEffect) SegmentEnded {
	s.unresolvedEffects = slices.Clone(effects)
	return s
}

func (s SegmentEnded) UnresolvedEffects() []run.UnresolvedEffect {
	return slices.Clone(s.unresolvedEffects)
}
