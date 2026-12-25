package transcript

import (
	"errors"
	"fmt"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	flameidentity "github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
)

type ItemIdentity struct {
	SessionID  flameidentity.SessionID
	RunID      flameidentity.RunID
	ItemID     flameidentity.ItemID
	OccurredAt time.Time
}

func (i ItemIdentity) Validate() error {
	if err := i.SessionID.Validate(); err != nil {
		return fmt.Errorf("transcript: %w", err)
	}
	if err := i.RunID.Validate(); err != nil {
		return fmt.Errorf("transcript: %w", err)
	}
	if err := i.ItemID.Validate(); err != nil {
		return fmt.Errorf("transcript: %w", err)
	}
	if i.OccurredAt.IsZero() {
		return errors.New("transcript: occurrence time is required")
	}
	return instant.Validate(i.OccurredAt)
}

type ResolutionOwner string

const (
	ResolutionOwnerUser       ResolutionOwner = "owner"
	ResolutionOwnerCancel     ResolutionOwner = "cancel"
	ResolutionOwnerTimeout    ResolutionOwner = "timeout"
	ResolutionOwnerSuperseded ResolutionOwner = "superseded"
)

// One accepted continuation can answer multiple items. Its private identity
// links a command receipt to the decisions that were committed with it.
type DecisionStamp struct {
	SegmentID      flameidentity.SegmentID `json:"segmentId,omitzero"`
	By             ResolutionOwner         `json:"by"`
	At             time.Time               `json:"at"`
	RuleID         string                  `json:"ruleId,omitempty"`
	ProposalDigest string                  `json:"proposalDigest,omitempty"`
	Declined       bool                    `json:"declined,omitzero"`
}

type Item struct {
	decision DecisionStamp
	identity ItemIdentity
	status   ItemStatus
	body     Body
}

type ItemSnapshot struct {
	Decision DecisionStamp
	Identity ItemIdentity
	Status   ItemStatus
	Body     Body
}

func (i Item) OpensRun() bool {
	message, ok := i.body.(UserMessageBody)
	return ok && message.Origin == UserInputOpening
}

func NewUserMessage(identity ItemIdentity, origin UserInputOrigin, content []ContentBlock) (Item, error) {
	return RestoreItem(ItemSnapshot{Identity: identity, Status: ItemCompleted, Body: UserMessageBody{Origin: origin, Content: content}})
}

func NewAgentMessage(identity ItemIdentity, phase MessagePhase, content []ContentBlock) (Item, error) {
	return RestoreItem(ItemSnapshot{
		Identity: identity, Status: ItemCompleted,
		Body: AgentMessageBody{Phase: phase, Content: content},
	})
}

func NewReasoning(identity ItemIdentity, text string, redacted bool) (Item, error) {
	return RestoreItem(ItemSnapshot{
		Identity: identity, Status: ItemCompleted,
		Body: ReasoningBody{Text: text, Redacted: redacted},
	})
}

func NewIncompleteAgentMessage(identity ItemIdentity, text string) (Item, error) {
	return RestoreItem(ItemSnapshot{
		Identity: identity, Status: ItemIncomplete,
		Body: AgentMessageBody{Phase: MessageCommentary, Content: []ContentBlock{{Kind: TextContent, Text: text}}},
	})
}

func NewIncompleteReasoning(identity ItemIdentity, text string) (Item, error) {
	return RestoreItem(ItemSnapshot{Identity: identity, Status: ItemIncomplete, Body: ReasoningBody{Text: text}})
}

func NewQuestion(identity ItemIdentity, question Question) (Item, error) {
	return RestoreItem(ItemSnapshot{Identity: identity, Status: ItemCompleted, Body: QuestionBody{Question: question}})
}

func NewToolCall(identity ItemIdentity, invocation ToolInvocation) (Item, error) {
	return RestoreItem(ItemSnapshot{
		Identity: identity, Status: ItemRunning,
		Body: ToolCallBody{Invocation: invocation},
	})
}

func NewCompaction(identity ItemIdentity, summary string, droppedMessages int) (Item, error) {
	return RestoreItem(ItemSnapshot{
		Identity: identity, Status: ItemCompleted,
		Body: CompactionBody{Summary: summary, DroppedMessages: droppedMessages},
	})
}

func RestoreItem(snapshot ItemSnapshot) (Item, error) {
	switch snapshot.Body.(type) {
	case nil:
		return Item{}, errors.New("transcript: Item body is required")
	case UserMessageBody, AgentMessageBody, ReasoningBody, QuestionBody, ToolCallBody, CompactionBody:
	default:
		return Item{}, errors.New("transcript: Item body must be a value variant")
	}
	snapshot.Identity.OccurredAt = snapshot.Identity.OccurredAt.UTC()
	item := Item{decision: snapshot.Decision, identity: snapshot.Identity, status: snapshot.Status, body: snapshot.Body.clone()}
	if err := item.validate(); err != nil {
		return Item{}, err
	}
	return item, nil
}

func (i Item) Snapshot() ItemSnapshot {
	return ItemSnapshot{Decision: i.decision, Identity: i.identity, Status: i.status, Body: i.Body()}
}

func (i Item) Fork(sessionID flameidentity.SessionID, runID flameidentity.RunID, itemID flameidentity.ItemID) (Item, error) {
	if i.status == ItemRunning {
		return Item{}, errors.New("transcript: only a terminal Item can be forked")
	}
	snapshot := i.Snapshot()
	snapshot.Decision.SegmentID = flameidentity.SegmentID{}
	snapshot.Identity.SessionID = sessionID
	snapshot.Identity.RunID = runID
	snapshot.Identity.ItemID = itemID
	return RestoreItem(snapshot)
}

func (i Item) CompleteToolCall(
	invocation ToolInvocation,
	offload *ToolResultOffload,
	executionStartedAt time.Time,
	finishedAt time.Time,
) (Replacement, error) {
	return i.settleToolCall(invocation, offload, nil, ItemCompleted, executionStartedAt, finishedAt)
}

func (i Item) FailToolCall(
	invocation ToolInvocation,
	offload *ToolResultOffload,
	failure tool.Failure,
	executionStartedAt time.Time,
	finishedAt time.Time,
) (Replacement, error) {
	return i.settleToolCall(invocation, offload, &failure, ItemIncomplete, executionStartedAt, finishedAt)
}

func (i Item) AbandonToolCall(failure tool.Failure, finishedAt time.Time) (Replacement, error) {
	call, ok := i.body.(ToolCallBody)
	if !ok {
		return Replacement{}, errors.New("transcript: only a ToolCall can be abandoned")
	}
	return i.settleToolCall(call.Invocation, nil, &failure, ItemIncomplete, time.Time{}, finishedAt)
}

func (i Item) AbandonStartedToolCall(
	invocation ToolInvocation,
	failure tool.Failure,
	executionStartedAt time.Time,
	finishedAt time.Time,
) (Replacement, error) {
	return i.settleToolCall(invocation, nil, &failure, ItemIncomplete, executionStartedAt, finishedAt)
}

// AcknowledgeOutcome lets work go on without knowing what the call did. The
// outcome itself stays unknown.
func (i Item) AcknowledgeOutcome(at time.Time) (Replacement, error) {
	call, ok := i.body.(ToolCallBody)
	if !ok || !call.OutcomeUnknown() || !call.AcknowledgedAt.IsZero() {
		return Replacement{}, errors.New("transcript: ToolCall has no unknown outcome to acknowledge")
	}
	// The clock may have been set back since the call ended.
	if at.Before(call.FinishedAt) {
		at = call.FinishedAt
	}
	call.AcknowledgedAt = at.UTC()
	return i.replacedBy(i.with(i.status, call))
}

func (i Item) ResolveToolApproval(resolution approval.Resolution, stamp DecisionStamp) (Replacement, error) {
	call, ok := i.body.(ToolCallBody)
	if !ok || i.status != ItemRunning {
		return Replacement{}, errors.New("transcript: only a running ToolCall can resolve approval")
	}
	if call.Approval != nil {
		return Replacement{}, errors.New("transcript: ToolCall approval is already resolved")
	}
	call.Approval = &resolution
	return i.decided(call, stamp)
}

func (i Item) AnswerQuestion(answer run.QuestionAnswer, stamp DecisionStamp) (Replacement, error) {
	prompt, ok := i.body.(QuestionBody)
	if !ok {
		return Replacement{}, errors.New("transcript: only a Question can be answered")
	}
	answered, err := prompt.Question.Answer(answer)
	if err != nil {
		return Replacement{}, err
	}
	prompt.Question = answered
	return i.decided(prompt, stamp)
}

func (i Item) Decision() DecisionStamp { return i.decision }

func (i Item) decided(body Body, stamp DecisionStamp) (Replacement, error) {
	if i.decision.By != "" || stamp.By != ResolutionOwnerUser || stamp.SegmentID.IsZero() {
		return Replacement{}, errors.New("transcript: decision requires an unresolved request and accepted continuation")
	}
	return i.replacedBy(RestoreItem(ItemSnapshot{Identity: i.identity, Status: i.status, Body: body, Decision: stamp}))
}

func (i Item) Withdraw(by ResolutionOwner, at time.Time, failure tool.Failure) (Replacement, error) {
	if i.decision.By != "" || by == ResolutionOwnerUser || by == "" {
		return Replacement{}, errors.New("transcript: invalid withdrawal")
	}
	stamp := DecisionStamp{By: by, At: at.UTC()}
	if prompt, ok := i.Question(); ok && !prompt.Answered() {
		return i.replacedBy(RestoreItem(ItemSnapshot{Identity: i.identity, Status: i.status, Body: i.body, Decision: stamp}))
	}
	change, err := i.AbandonToolCall(failure, at)
	if err != nil {
		return Replacement{}, err
	}
	change.state.decision = stamp
	return change, change.state.validate()
}

func (i Item) settleToolCall(
	invocation ToolInvocation,
	offload *ToolResultOffload,
	failure *tool.Failure,
	status ItemStatus,
	executionStartedAt time.Time,
	finishedAt time.Time,
) (Replacement, error) {
	call, ok := i.body.(ToolCallBody)
	if !ok || i.status != ItemRunning {
		return Replacement{}, errors.New("transcript: only a running ToolCall can settle")
	}
	if !call.Invocation.MatchesSource(invocation.Name, invocation.Source, invocation.SourceFingerprint) {
		return Replacement{}, errors.New("transcript: ToolCall settlement changes tool identity")
	}
	if finishedAt.IsZero() || finishedAt.Before(i.identity.OccurredAt) {
		return Replacement{}, errors.New("transcript: ToolCall finish time precedes its occurrence")
	}
	var executionDuration *time.Duration
	if !executionStartedAt.IsZero() {
		if executionStartedAt.Before(i.identity.OccurredAt) || finishedAt.Before(executionStartedAt) {
			return Replacement{}, errors.New("transcript: ToolCall execution interval is outside its lifecycle")
		}
		executionDuration = new(finishedAt.Sub(executionStartedAt))
	} else if status == ItemCompleted {
		return Replacement{}, errors.New("transcript: completed ToolCall requires an execution interval")
	}
	if invocation.Offload != nil {
		return Replacement{}, errors.New("transcript: ToolCall settlement derives its reference from the offload body")
	}
	var blob *ToolResultBlob
	if offload != nil {
		invocation.Offload = &offload.Ref
		body := ToolResultBlob{ID: offload.Ref.ID, SessionID: i.SessionID(), Body: offload.Body, CreatedAt: finishedAt.UTC()}
		if err := body.Validate(); err != nil {
			return Replacement{}, err
		}
		blob = &body
	}
	// Settlement carries the executor's effective arguments. The transcript keeps
	// the original proposal and records any approved replacement in its decision.
	if call.Approval != nil {
		invocation.Input = call.Invocation.Input
	}
	call.Invocation = invocation
	call.FinishedAt = finishedAt.UTC()
	call.ExecutionDuration = executionDuration
	if failure != nil && failure.Kind == tool.FailureRejected && call.Approval != nil && call.Approval.Decision() == approval.Deny {
		// The model receives feedback even when the user supplied no reason.
		failure = &tool.Failure{Kind: tool.FailureRejected, Detail: call.Approval.Reason()}
	}
	call.Failure = failure
	state, err := i.with(status, call)
	if err != nil {
		return Replacement{}, err
	}
	return Replacement{expected: i, state: state, toolResult: blob}, nil
}

func (i Item) with(status ItemStatus, body Body) (Item, error) {
	return RestoreItem(ItemSnapshot{Decision: i.decision, Identity: i.identity, Status: status, Body: body})
}

func (i Item) validate() error {
	if stamp := i.decision; stamp != (DecisionStamp{}) {
		if stamp.At.Before(i.identity.OccurredAt) || stamp.At.IsZero() {
			return errors.New("transcript: invalid request decision time")
		}
		switch stamp.By {
		case ResolutionOwnerUser:
			// Only a live decision links a command to its continuation.
			// An imported or forked history cannot acquire that authority.
		case ResolutionOwnerCancel, ResolutionOwnerTimeout, ResolutionOwnerSuperseded:
			if !stamp.SegmentID.IsZero() || stamp.RuleID != "" || stamp.Declined {
				return errors.New("transcript: withdrawal cannot carry a user decision")
			}
		default:
			return errors.New("transcript: invalid request decision owner")
		}
		switch value := i.body.(type) {
		case ToolCallBody:
			if (stamp.By == ResolutionOwnerUser) != (value.Approval != nil) || stamp.Declined {
				return errors.New("transcript: inconsistent tool decision")
			}
		case QuestionBody:
			if (stamp.By == ResolutionOwnerUser) != value.Question.Answered() || stamp.RuleID != "" || value.Question.Review != nil && stamp.Declined {
				return errors.New("transcript: inconsistent question decision")
			}
		default:
			return errors.New("transcript: unexpected decision")
		}
	}
	if err := i.identity.Validate(); err != nil {
		return err
	}
	if !i.status.Valid() {
		return fmt.Errorf("transcript: unknown Item status %q", i.status)
	}
	return i.body.validate(i.status, i.identity.OccurredAt)
}

// ValidateSpawns enforces where a child Run's spawning call may live: a tool
// call of the parent Run in the same Session.
func (i Item) ValidateSpawns(sessionID flameidentity.SessionID, parentRunID flameidentity.RunID) error {
	switch {
	case i.Kind() != ToolCall:
		return fmt.Errorf("transcript: spawning Item %q is not a tool call", i.ID())
	case i.SessionID() != sessionID:
		return fmt.Errorf("transcript: spawning Item %q belongs to Session %q, want %q", i.ID(), i.SessionID(), sessionID)
	case i.RunID() != parentRunID:
		return fmt.Errorf("transcript: spawning Item %q belongs to Run %q, want parent Run %q", i.ID(), i.RunID(), parentRunID)
	}
	return nil
}

func (i Item) Identity() ItemIdentity             { return i.identity }
func (i Item) SessionID() flameidentity.SessionID { return i.identity.SessionID }
func (i Item) RunID() flameidentity.RunID         { return i.identity.RunID }
func (i Item) ID() flameidentity.ItemID           { return i.identity.ItemID }
func (i Item) Status() ItemStatus                 { return i.status }
func (i Item) OccurredAt() time.Time              { return i.identity.OccurredAt }
func (i Item) Kind() ItemKind                     { return i.body.Kind() }

func (i Item) Body() Body { return i.body.clone() }

func (i Item) ToolCall() (ToolCallBody, bool) {
	call, ok := i.body.(ToolCallBody)
	if !ok {
		return ToolCallBody{}, false
	}
	return call.cloned(), true
}

func (i Item) Question() (Question, bool) {
	prompt, ok := i.body.(QuestionBody)
	if !ok {
		return Question{}, false
	}
	return prompt.Question.Clone(), true
}

func (i Item) Equal(other Item) bool {
	return i.identity.SessionID == other.identity.SessionID &&
		i.identity.RunID == other.identity.RunID &&
		i.identity.ItemID == other.identity.ItemID &&
		i.identity.OccurredAt.Equal(other.identity.OccurredAt) &&
		i.status == other.status && i.decision == other.decision &&
		i.body.equal(other.body)
}
