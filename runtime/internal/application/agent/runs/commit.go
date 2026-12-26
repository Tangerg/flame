package runs

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	corechat "github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// InputDispatch names the model call that carries user input. Provider message
// metadata is opaque replay state and cannot do that: it would pin each user
// message across compaction.
type InputDispatch struct {
	CallID string
	// Opening is the input that the Run was admitted with.
	Opening bool
	Items   []identity.ItemID
}

func (d InputDispatch) Validate() error {
	if err := modelcall.ValidateID(d.CallID); err != nil {
		return fmt.Errorf("runs: input dispatch: %w", err)
	}
	if !d.Opening && len(d.Items) == 0 {
		return errors.New("runs: input dispatch carries no input")
	}
	return nil
}

type ToolInvocationState string

const (
	ToolInvocationStarted    ToolInvocationState = "started"
	ToolInvocationCompleted  ToolInvocationState = "completed"
	ToolInvocationIncomplete ToolInvocationState = "incomplete"
	// The call was answered without running its Tool.
	ToolInvocationRefused ToolInvocationState = "refused"
)

func (t ToolInvocationState) Valid() bool {
	return t == ToolInvocationStarted || t == ToolInvocationIncomplete || t.Answered()
}

func (t ToolInvocationState) Settled() bool {
	return t == ToolInvocationIncomplete || t.Answered()
}

// Answered reports that the call has a result.
func (t ToolInvocationState) Answered() bool {
	return t == ToolInvocationCompleted || t == ToolInvocationRefused
}

func (t ToolInvocationState) String() string {
	if !t.Valid() {
		return "invalid"
	}
	return string(t)
}

type ToolInvocationCommit struct {
	ToolAttempt
	Publication *ResultPublication
	Caller      *framecall.Invocation
}

// The model's own call ID and the effect class travel with the attempt, so a
// call that a crash left open ends like one its Run left open.
type ToolAttempt struct {
	CallID       string
	SourceCallID string
	Effect       toolcontract.Effect
	ItemID       identity.ItemID
	SegmentID    identity.SegmentID
	State        ToolInvocationState
	StartedAt    time.Time
	FinishedAt   time.Time
}

func (t ToolInvocationCommit) Validate() error {
	if t.State.Answered() != (t.Publication != nil) {
		return errors.New("runs: only an answered Tool invocation carries its exact result")
	}
	if t.Publication != nil {
		if !t.Publication.Digest.Valid() {
			return errors.New("runs: invalid Tool result digest")
		}
		if err := t.Publication.ModelResult.Validate(); err != nil {
			return fmt.Errorf("runs: exact Tool result: %w", err)
		}
	}
	if t.Caller != nil {
		if t.State != ToolInvocationStarted {
			return errors.New("runs: only Tool dispatch admission may capture a caller")
		}
		if err := extension.ValidateInvocation(*t.Caller); err != nil {
			return err
		}
		if t.Caller.ID != t.CallID {
			return errors.New("runs: Tool invocation names another caller")
		}
	}
	return t.ToolAttempt.Validate()
}

func (t ToolAttempt) Validate() error {
	if err := ValidateInvocation(t.CallID); err != nil {
		return fmt.Errorf("runs: Tool invocation: %w", err)
	}
	if err := validateToolCallSource(t.SourceCallID, t.Effect); err != nil {
		return fmt.Errorf("runs: Tool invocation: %w", err)
	}
	if err := t.ItemID.Validate(); err != nil {
		return fmt.Errorf("runs: Tool invocation: %w", err)
	}
	if err := t.SegmentID.Validate(); err != nil {
		return fmt.Errorf("runs: Tool invocation: %w", err)
	}
	if !t.State.Valid() {
		return fmt.Errorf("runs: Tool invocation has unknown state %q", t.State)
	}
	if t.State == ToolInvocationRefused {
		if !t.StartedAt.IsZero() || t.FinishedAt.IsZero() {
			return errors.New("runs: refused Tool invocation has only a finish time")
		}
		return nil
	}
	switch settled := t.State.Settled(); {
	case t.StartedAt.IsZero():
		return errors.New("runs: Tool invocation start time is required")
	case !settled && !t.FinishedAt.IsZero():
		return errors.New("runs: started Tool invocation carries a finish time")
	case settled && t.FinishedAt.IsZero():
		return errors.New("runs: terminal Tool invocation has no finish time")
	case settled && t.FinishedAt.Before(t.StartedAt):
		return errors.New("runs: Tool invocation finish time precedes start time")
	}
	return nil
}

// OwnedToolAttempt is a Tool attempt with the Run that made it.
type OwnedToolAttempt struct {
	SessionID identity.SessionID
	RunID     identity.RunID
	ToolAttempt
}

func (o OwnedToolAttempt) Validate() error {
	if err := errors.Join(o.SessionID.Validate(), o.RunID.Validate()); err != nil {
		return fmt.Errorf("runs: Tool invocation owner: %w", err)
	}
	return o.ToolAttempt.Validate()
}

func validateToolCallSource(sourceCallID string, effect toolcontract.Effect) error {
	if sourceCallID == "" {
		return errors.New("source call id is required")
	}
	if !effect.Valid() {
		return fmt.Errorf("unknown effect class %q", effect)
	}
	return nil
}

type EventCommit struct {
	Compaction       *ConversationCompactionPlan
	ExecutionContext *ExecutorCheckpoint
	RunID            identity.RunID
	SessionID        identity.SessionID
	SegmentID        identity.SegmentID
	// Nested opening and tree-barrier projections leave it empty: their parent commit
	// owns the transaction identity.
	CommitID             CommitID
	Items                []ItemWrite
	ConversationMessages []corechat.Message
	InputDispatch        *InputDispatch
	ToolInvocations      []ToolInvocationCommit
	// Run is set when the commit parks or ends it.
	Run                      *run.Run
	ObsoleteCheckpointRootID string
}

func (e EventCommit) clone() EventCommit {
	if e.ExecutionContext != nil {
		e.ExecutionContext = new(e.ExecutionContext.Clone())
	}
	e.Items = slices.Clone(e.Items)
	e.ConversationMessages = cloneCommitMessages(e.ConversationMessages)
	if e.InputDispatch != nil {
		e.InputDispatch = new(*e.InputDispatch)
		e.InputDispatch.Items = slices.Clone(e.InputDispatch.Items)
	}
	e.ToolInvocations = slices.Clone(e.ToolInvocations)
	for index := range e.ToolInvocations {
		if publication := e.ToolInvocations[index].Publication; publication != nil {
			e.ToolInvocations[index].Publication = new(publication.clone())
		}
		if e.ToolInvocations[index].Caller != nil {
			e.ToolInvocations[index].Caller = new(*e.ToolInvocations[index].Caller)
		}
	}
	if e.Run != nil {
		e.Run = new(*e.Run)
	}
	return e
}

func cloneCommitMessages(messages []corechat.Message) []corechat.Message {
	owned := make([]corechat.Message, len(messages))
	for index, message := range messages {
		owned[index] = message.Clone()
	}
	return owned
}

func (e EventCommit) Validate() error {
	for _, validate := range []func() error{
		e.validateCompaction,
		e.validateEnvelope,
		e.validateItemsAndTools,
		e.validateConversationMessages,
		e.validateInputDispatch,
		e.validateLifecycle,
	} {
		if err := validate(); err != nil {
			return err
		}
	}
	return nil
}

func (e EventCommit) ResultReceipt() (ResultReceipt, bool) {
	if len(e.ToolInvocations) != 1 || e.ToolInvocations[0].Publication == nil {
		return ResultReceipt{}, false
	}
	call := e.ToolInvocations[0]
	return ResultReceipt{CallID: call.CallID, Digest: call.Publication.Digest}, true
}

// UnansweredToolCalls says how each call ended that this commit leaves without
// a result, under the model's own call ID.
func (e EventCommit) UnansweredToolCalls() map[string]tool.Failure {
	unanswered := make(map[string]tool.Failure)
	for _, invocation := range e.ToolInvocations {
		if invocation.State != ToolInvocationIncomplete {
			continue
		}
		for _, write := range e.Items {
			item := write.Item()
			if call, _ := item.ToolCall(); item.ID() == invocation.ItemID && call.Failure != nil {
				unanswered[invocation.SourceCallID] = *call.Failure
			}
		}
	}
	return unanswered
}

func (e EventCommit) validateCompaction() error {
	if e.Compaction == nil {
		return nil
	}
	if e.Compaction.SessionID() != e.SessionID {
		return errors.New("runs: compaction belongs to another Session")
	}
	if err := e.Compaction.validateOwner(e.RunID, e.SegmentID); err != nil {
		return err
	}
	if e.Run != nil || len(e.Items) != 1 || e.Items[0].Item().Kind() != transcript.Compaction || len(e.ConversationMessages) != 0 {
		return errors.New("runs: compaction requires one Compaction Item in its history transaction")
	}
	return nil
}

func (e EventCommit) validateConversationMessages() error {
	for index, message := range e.ConversationMessages {
		if err := message.Validate(); err != nil {
			return fmt.Errorf("runs: event commit conversation message[%d]: %w", index, err)
		}
	}
	return nil
}

func (e EventCommit) validateEnvelope() error {
	if err := e.RunID.Validate(); err != nil {
		return fmt.Errorf("runs: event commit: %w", err)
	}
	if err := e.SessionID.Validate(); err != nil {
		return fmt.Errorf("runs: event commit: %w", err)
	}
	if e.ExecutionContext != nil {
		if e.Run != nil {
			return errors.New("runs: execution context cannot accompany a lifecycle transition")
		}
		if err := e.ExecutionContext.ValidateOwnership(e.ExecutionContext.RootMemberID, e.SessionID); err != nil {
			return err
		}
	}
	if err := e.SegmentID.Validate(); err != nil {
		return fmt.Errorf("runs: event commit: %w", err)
	}
	if err := validateOptionalMember(e.ObsoleteCheckpointRootID); err != nil {
		return fmt.Errorf("runs: event commit checkpoint root: %w", err)
	}
	return nil
}

func (e EventCommit) validateItemsAndTools() error {
	items := make(map[identity.ItemID]transcript.Item, len(e.Items))
	for index, write := range e.Items {
		item := write.Item()
		if item.ID().IsZero() || item.RunID() != e.RunID || item.SessionID() != e.SessionID {
			return fmt.Errorf("runs: event commit Item[%d] is not owned by Run %q", index, e.RunID)
		}
		if _, duplicate := items[item.ID()]; duplicate {
			return fmt.Errorf("runs: event commit repeats Item %q", item.ID())
		}
		items[item.ID()] = item
	}
	return e.validateToolInvocations(items)
}

func (e EventCommit) validateInputDispatch() error {
	if e.InputDispatch == nil {
		return nil
	}
	return e.InputDispatch.Validate()
}

// writesNothing is true for a fact that only its reducer needs to know.
func (e EventCommit) writesNothing() bool {
	return len(e.Items) == 0 && len(e.ConversationMessages) == 0 && len(e.ToolInvocations) == 0 &&
		e.InputDispatch == nil && e.Run == nil
}

func (e EventCommit) validateToolInvocations(items map[identity.ItemID]transcript.Item) error {
	seenTools := make(map[string]struct{}, len(e.ToolInvocations))
	seenToolItems := make(map[identity.ItemID]struct{}, len(e.ToolInvocations))
	for index, invocation := range e.ToolInvocations {
		if err := invocation.Validate(); err != nil {
			return fmt.Errorf("runs: event commit Tool invocation[%d]: %w", index, err)
		}
		if invocation.Publication != nil && (e.Run != nil || len(e.ToolInvocations) != 1) {
			return errors.New("runs: a Tool result must settle exactly one invocation in its own commit")
		}
		if _, duplicate := seenTools[invocation.CallID]; duplicate {
			return fmt.Errorf("runs: event commit repeats Tool invocation %q", invocation.CallID)
		}
		if invocation.SegmentID != e.SegmentID {
			return fmt.Errorf("runs: event commit Tool invocation[%d] belongs to Segment %q, want %q", index, invocation.SegmentID, e.SegmentID)
		}
		if _, duplicate := seenToolItems[invocation.ItemID]; duplicate {
			return fmt.Errorf("runs: event commit repeats Tool invocation Item %q", invocation.ItemID)
		}
		seenTools[invocation.CallID] = struct{}{}
		seenToolItems[invocation.ItemID] = struct{}{}
		item, present := items[invocation.ItemID]
		if !present || item.Kind() != transcript.ToolCall {
			return fmt.Errorf(
				"runs: event commit Tool invocation %q has no matching Tool Item",
				invocation.CallID,
			)
		}
		if err := validateToolInvocationItem(invocation, item); err != nil {
			return err
		}
	}
	return nil
}

func validateToolInvocationItem(invocation ToolInvocationCommit, item transcript.Item) error {
	switch invocation.State {
	case ToolInvocationStarted:
		if item.Status() != transcript.ItemRunning {
			return fmt.Errorf("runs: started Tool invocation %q Item is not running", invocation.CallID)
		}
	case ToolInvocationCompleted:
		switch item.Status() {
		case transcript.ItemCompleted:
		case transcript.ItemIncomplete:
			if call, _ := item.ToolCall(); call.Failure == nil {
				return fmt.Errorf("runs: completed Tool invocation %q has an unclassified incomplete Item", invocation.CallID)
			}
		default:
			return fmt.Errorf("runs: completed Tool invocation %q Item is not terminal", invocation.CallID)
		}
	case ToolInvocationRefused:
		if item.Status() != transcript.ItemIncomplete {
			return fmt.Errorf("runs: refused Tool invocation %q Item did not fail", invocation.CallID)
		}
	case ToolInvocationIncomplete:
		if item.Status() != transcript.ItemIncomplete && item.Status() != transcript.ItemRunning {
			return fmt.Errorf("runs: incomplete Tool invocation %q Item is neither incomplete nor parked", invocation.CallID)
		}
	}
	return nil
}

func (e EventCommit) validateLifecycle() error {
	if e.ObsoleteCheckpointRootID != "" && !e.endsRoot() {
		return errors.New("runs: only a root terminal retires execution checkpoints")
	}
	if e.Run == nil {
		return nil
	}
	if e.Run.ID() != e.RunID || e.Run.SessionID() != e.SessionID {
		return errors.New("runs: event commit Run ownership differs from its envelope")
	}
	switch e.Run.State() {
	case run.Waiting:
	case run.Finished:
		if e.CommitID.IsZero() {
			return errors.New("runs: terminal event commit has no commit identity")
		}
	default:
		return fmt.Errorf("runs: event commit cannot leave its Run %s", e.Run.State())
	}
	return nil
}

func (e EventCommit) EndsRun() bool {
	return e.Run != nil && e.Run.State().IsTerminal()
}

func (e EventCommit) endsRoot() bool {
	return e.EndsRun() && e.Run.Lineage().IsRoot()
}

func (e EventCommit) SuspendsRun() bool {
	return e.Run != nil && e.Run.State() == run.Waiting
}

func (e EventCommit) ChargesGoal() bool {
	return e.EndsRun() && !e.Run.GoalIncarnationID().IsZero()
}
