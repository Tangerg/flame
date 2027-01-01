package transcript

import (
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
)

type ItemIdentity struct {
	SessionID  identity.SessionID
	RunID      identity.RunID
	ItemID     identity.ItemID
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
	SegmentID      identity.SegmentID `json:"segmentId,omitzero"`
	By             ResolutionOwner    `json:"by"`
	At             time.Time          `json:"at"`
	RuleID         string             `json:"ruleId,omitempty"`
	ProposalDigest string             `json:"proposalDigest,omitempty"`
}

// Item is immutable. BodyView, InputAdmission, Question and ToolCall borrow
// its contents. Copy mutable data before passing it to a writer.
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

// A steer is admitted before its item is published. An opening or a
// response is admitted with the item itself.
func (i Item) InputAdmission() (UserMessageBody, bool) {
	body, ok := i.body.(UserMessageBody)
	if !ok || body.Origin == UserInputSteer {
		return UserMessageBody{}, false
	}
	return body, true
}

func NewUserMessage(id ItemIdentity, origin UserInputOrigin, content []ContentBlock) (Item, error) {
	return RestoreItem(ItemSnapshot{Identity: id, Status: ItemCompleted, Body: UserMessageBody{Origin: origin, Content: CloneContent(content)}})
}

func NewAgentMessage(id ItemIdentity, phase MessagePhase, content []ContentBlock) (Item, error) {
	return RestoreItem(ItemSnapshot{
		Identity: id, Status: ItemCompleted,
		Body: AgentMessageBody{Phase: phase, Content: CloneContent(content)},
	})
}

func NewReasoning(id ItemIdentity, text string, redacted bool) (Item, error) {
	return RestoreItem(ItemSnapshot{
		Identity: id, Status: ItemCompleted,
		Body: ReasoningBody{Text: text, Redacted: redacted},
	})
}

func NewIncompleteAgentMessage(id ItemIdentity, text string) (Item, error) {
	return RestoreItem(ItemSnapshot{
		Identity: id, Status: ItemIncomplete,
		Body: AgentMessageBody{Phase: MessageCommentary, Content: []ContentBlock{{Kind: TextContent, Text: text}}},
	})
}

func NewIncompleteReasoning(id ItemIdentity, text string) (Item, error) {
	return RestoreItem(ItemSnapshot{Identity: id, Status: ItemIncomplete, Body: ReasoningBody{Text: text}})
}

func NewQuestion(id ItemIdentity, question Question) (Item, error) {
	return RestoreItem(ItemSnapshot{Identity: id, Status: ItemRunning, Body: QuestionBody{Question: question.Clone()}})
}

func (d DecisionStamp) questionStatus() ItemStatus {
	switch d.By {
	case "":
		return ItemRunning
	case ResolutionOwnerUser:
		return ItemCompleted
	default:
		return ItemIncomplete
	}
}

func NewToolCall(id ItemIdentity, invocation ToolInvocation) (Item, error) {
	return RestoreItem(ItemSnapshot{
		Identity: id, Status: ItemRunning,
		Body: ToolCallBody{Invocation: invocation},
	})
}

func NewCompaction(id ItemIdentity, summary conversation.Compaction) (Item, error) {
	return RestoreItem(ItemSnapshot{
		Identity: id, Status: ItemCompleted,
		Body: CompactionBody{summary.Clone()},
	})
}

// RestoreItem takes ownership of the decoded snapshot.
func RestoreItem(snapshot ItemSnapshot) (Item, error) {
	switch snapshot.Body.(type) {
	case nil:
		return Item{}, errors.New("transcript: item body is required")
	case UserMessageBody, AgentMessageBody, ReasoningBody, QuestionBody, ToolCallBody, CompactionBody:
	default:
		return Item{}, errors.New("transcript: item body must be a value variant")
	}
	snapshot.Identity.OccurredAt = snapshot.Identity.OccurredAt.UTC()
	item := Item{decision: snapshot.Decision, identity: snapshot.Identity, status: snapshot.Status, body: snapshot.Body}
	if err := item.validate(); err != nil {
		return Item{}, err
	}
	return item, nil
}

func (i Item) Fork(sessionID identity.SessionID, runID identity.RunID, itemID identity.ItemID) (Item, error) {
	if i.status == ItemRunning {
		return Item{}, errors.New("transcript: only a terminal item can be forked")
	}
	i.identity.SessionID, i.identity.RunID, i.identity.ItemID = sessionID, runID, itemID
	if err := i.identity.Validate(); err != nil {
		return Item{}, err
	}
	i.decision.SegmentID = identity.SegmentID{}
	return i, nil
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
		return Replacement{}, errors.New("transcript: only a tool call can be abandoned")
	}
	return i.settleToolCall(call.Invocation, nil, &failure, ItemIncomplete, time.Time{}, finishedAt)
}

var ErrNoUnknownOutcome = errors.New("transcript: item has no unknown outcome")

func (i Item) unknownOutcome() (ToolCallBody, bool) {
	call, ok := i.body.(ToolCallBody)
	return call, ok && call.OutcomeUnknown()
}

func (i Item) AwaitingAcknowledgement() bool {
	call, ok := i.unknownOutcome()
	return ok && call.AcknowledgedAt.IsZero()
}

// AcknowledgeOutcome leaves the outcome unknown. A repeat needs no write.
func (i Item) AcknowledgeOutcome(at time.Time) (*Replacement, error) {
	call, ok := i.unknownOutcome()
	if !ok {
		return nil, ErrNoUnknownOutcome
	}
	if !call.AcknowledgedAt.IsZero() {
		return nil, nil
	}
	call.AcknowledgedAt = at.UTC()
	change, err := i.replacedBy(i.with(i.status, call))
	if err != nil {
		return nil, err
	}
	return &change, nil
}

func (i Item) ResolveToolApproval(resolution approval.Resolution, stamp DecisionStamp) (Replacement, error) {
	call, ok := i.body.(ToolCallBody)
	if !ok || i.status != ItemRunning {
		return Replacement{}, errors.New("transcript: only a running tool call can resolve approval")
	}
	if call.Approval != nil {
		return Replacement{}, errors.New("transcript: tool call approval is already resolved")
	}
	call.Approval = &resolution
	return i.decided(call, stamp)
}

func (i Item) AnswerQuestion(answer run.QuestionAnswer, stamp DecisionStamp) (Replacement, error) {
	prompt, ok := i.body.(QuestionBody)
	if !ok {
		return Replacement{}, errors.New("transcript: only a question can be answered")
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
	return i.withDecision(body, stamp)
}

func (i Item) withDecision(body Body, stamp DecisionStamp) (Replacement, error) {
	status := i.status
	if body.Kind() == QuestionItem {
		status = stamp.questionStatus()
	}
	return i.replacedBy(RestoreItem(ItemSnapshot{Identity: i.identity, Status: status, Body: body, Decision: stamp}))
}

func (i Item) Withdraw(by ResolutionOwner, at time.Time) (Replacement, error) {
	if i.decision.By != "" || by == ResolutionOwnerUser || by == "" {
		return Replacement{}, errors.New("transcript: invalid withdrawal")
	}
	stamp := DecisionStamp{By: by, At: at.UTC()}
	if i.Kind() == QuestionItem {
		return i.withDecision(i.body, stamp)
	}
	change, err := i.AbandonToolCall(tool.Failure{Kind: tool.FailureCanceled}, at)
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
		return Replacement{}, errors.New("transcript: only a running tool call can settle")
	}
	if !call.Invocation.SameTool(invocation) {
		return Replacement{}, errors.New("transcript: tool call settlement changes tool identity")
	}
	if finishedAt.IsZero() || finishedAt.Before(i.identity.OccurredAt) {
		return Replacement{}, errors.New("transcript: tool call finish time precedes its occurrence")
	}
	if call.Denied() {
		invocation, offload, executionStartedAt = call.Invocation, nil, time.Time{}
		failure = &tool.Failure{Kind: tool.FailureRejected}
	}
	var executionDuration *time.Duration
	if !executionStartedAt.IsZero() {
		if executionStartedAt.Before(i.identity.OccurredAt) || finishedAt.Before(executionStartedAt) {
			return Replacement{}, errors.New("transcript: tool call execution interval is outside its lifecycle")
		}
		executionDuration = new(finishedAt.Sub(executionStartedAt))
	} else if status == ItemCompleted {
		return Replacement{}, errors.New("transcript: completed tool call requires an execution interval")
	}
	if invocation.Offload != nil {
		return Replacement{}, errors.New("transcript: tool call settlement derives its reference from the offload body")
	}
	var blob *ToolResultBlob
	if offload != nil {
		invocation.Offload = new(offload.Ref)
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
	if invocation.Result != nil {
		invocation.Result = new(*invocation.Result)
	}
	call.Invocation = invocation
	call.FinishedAt = finishedAt.UTC()
	call.ExecutionDuration = executionDuration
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
	if i.Kind() == QuestionItem && i.status != i.decision.questionStatus() {
		return errors.New("transcript: question status differs from its decision")
	}
	if stamp := i.decision; stamp != (DecisionStamp{}) {
		if stamp.At.Before(i.identity.OccurredAt) || stamp.At.IsZero() {
			return errors.New("transcript: invalid request decision time")
		}
		switch stamp.By {
		case ResolutionOwnerUser:
			// Only a live decision links a command to its continuation.
			// An imported or forked history cannot acquire that authority.
		case ResolutionOwnerCancel, ResolutionOwnerTimeout, ResolutionOwnerSuperseded:
			if !stamp.SegmentID.IsZero() || stamp.RuleID != "" || stamp.ProposalDigest != "" {
				return errors.New("transcript: withdrawal cannot carry a user decision")
			}
		default:
			return errors.New("transcript: invalid request decision owner")
		}
		switch value := i.body.(type) {
		case ToolCallBody:
			if (stamp.By == ResolutionOwnerUser) != (value.Approval != nil) {
				return errors.New("transcript: inconsistent tool decision")
			}
		case QuestionBody:
			if stamp.RuleID != "" || stamp.ProposalDigest != "" {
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
		return fmt.Errorf("transcript: unknown item status %q", i.status)
	}
	return i.body.validate(i.status, i.identity.OccurredAt)
}

// ValidateSpawns enforces where a child Run's spawning call may live: a tool
// call of the parent Run in the same Session.
func (i Item) ValidateSpawns(sessionID identity.SessionID, parentRunID identity.RunID) error {
	switch {
	case i.Kind() != ToolCall:
		return fmt.Errorf("transcript: spawning item %q is not a tool call", i.ID())
	case i.SessionID() != sessionID:
		return fmt.Errorf("transcript: spawning item %q belongs to session %q, want %q", i.ID(), i.SessionID(), sessionID)
	case i.RunID() != parentRunID:
		return fmt.Errorf("transcript: spawning item %q belongs to run %q, want parent run %q", i.ID(), i.RunID(), parentRunID)
	}
	return nil
}

func (i Item) Identity() ItemIdentity        { return i.identity }
func (i Item) SessionID() identity.SessionID { return i.identity.SessionID }
func (i Item) RunID() identity.RunID         { return i.identity.RunID }
func (i Item) ID() identity.ItemID           { return i.identity.ItemID }
func (i Item) Status() ItemStatus            { return i.status }
func (i Item) OccurredAt() time.Time         { return i.identity.OccurredAt }
func (i Item) Kind() ItemKind                { return i.body.Kind() }

func (i Item) BodyView() Body { return i.body }

func (i Item) ToolFailure() (tool.Failure, bool) {
	call, ok := i.body.(ToolCallBody)
	if !ok || call.Failure == nil {
		return tool.Failure{}, false
	}
	return *call.Failure, true
}

func (i Item) ToolCall() (ToolCallBody, bool) {
	call, ok := i.body.(ToolCallBody)
	return call, ok
}

func (i Item) Question() (Question, bool) {
	prompt, ok := i.body.(QuestionBody)
	return prompt.Question, ok
}

func (i Item) Equal(other Item) bool {
	return i.identity.SessionID == other.identity.SessionID &&
		i.identity.RunID == other.identity.RunID &&
		i.identity.ItemID == other.identity.ItemID &&
		i.identity.OccurredAt.Equal(other.identity.OccurredAt) &&
		i.status == other.status && i.decision == other.decision &&
		i.body.equal(other.body)
}
