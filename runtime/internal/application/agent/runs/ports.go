package runs

import (
	"context"
	"iter"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/conversation"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
)

// Begin owns the encoded input until the committed Segment starts its executor.
type StagedRoot struct {
	Ref   ExecutorRef
	Begin func(context.Context) error
}

type RootExecutionStarter interface {
	// StageRoot keeps the Run's settings and borrows the conversation during staging.
	StageRoot(ctx context.Context, start RootExecutionStart, messages []chat.Message) (StagedRoot, error)
}

type ExecutionObserver interface {
	Observe(ctx context.Context, ref ExecutorRef) (iter.Seq[ExecutorEvent], error)
}

type ExecutionReleaser interface {
	Release(ctx context.Context, ref ExecutorRef) error
}

type RunningRootCancellationRequester interface {
	RequestRootCancellation(ctx context.Context, ref ExecutorRef, reason string) error
}

type ConversationReader interface {
	View(ctx context.Context, sessionID identity.SessionID) (conversation.View, error)
}

type WorkingContextComposer interface {
	// ComposeWorkingContext takes ownership of the newly materialized user message.
	// Execution and recovery use the composed snapshot without invoking this port again.
	ComposeWorkingContext(ctx context.Context, input WorkingContextInput) (WorkingContext, error)
	AuthorizeCompaction(ctx context.Context, sessionID identity.SessionID, workspace session.Workspace) error
}

type modelAdmitter interface {
	AdmitSelection(ctx context.Context, selection flamemodel.Selection, origin modelref.ChatOrigin) error
}

type WorkingContextInput struct {
	ExecutionScope
	Prompt   UserPrompt
	FirstRun bool
}

// WorkingContext is what a Run is told before its first model call: the
// instructions it keeps, and its opening message with everything added to it.
type WorkingContext struct {
	Instructions string
	Message      chat.Message
}

type ExecutionContinuer interface {
	PrepareContinuation(
		ctx context.Context,
		continuation ExecutionContinuation,
		answers []InterruptAnswer,
	) error
	// Rules were already committed with the answers. Recovery can see a
	// partially delivered set of waits and must not prepare rules again.
	ValidateAcceptedContinuation(ctx context.Context, continuation ExecutionContinuation, answers []InterruptAnswer) error
	// Live continuation proves its checkpoint before acceptance while its writer
	// stays parked until the acceptance commits.
	StageColdContinuation(ctx context.Context, continuation ExecutionContinuation) (*ExecutorRef, error)
	StageAcceptedContinuation(ctx context.Context, continuation ExecutionContinuation) (ExecutorRef, error)
	BeginContinuation(
		ctx context.Context,
		ref ExecutorRef,
		answers []InterruptAnswer,
		input *ResumeInput,
	) error
}

type approvalRulePreparer interface {
	CheckSource(context.Context, tool.Identity) error
	PrepareRule(ctx context.Context, request approval.RememberRequest) (approval.RuleReview, error)
}

type acceptedContinuationStore interface {
	List(ctx context.Context) ([]AcceptedContinuation, error)
	Find(ctx context.Context, rootRunID identity.RunID) (AcceptedContinuation, bool, error)
	Delete(ctx context.Context, rootRunID identity.RunID) error
}

type acceptedSubtreeCancellationStore interface {
	ListSubtreeCancellations(ctx context.Context) ([]AcceptedSubtreeCancellation, error)
	SubtreeCancellations(ctx context.Context, rootRunID identity.RunID) ([]AcceptedSubtreeCancellation, error)
	DeleteSubtreeCancellation(ctx context.Context, rootRunID, targetRunID identity.RunID) error
}

type AcceptedSubtreeCancellationRestorer interface {
	StageAcceptedSubtreeCancellation(context.Context, WaitingSubtreeCancellationRequest, WaitingSubtreeDisposition) (RecoveredSubtreeCancellation, error)
}

type RecoveredSubtreeCancellation interface {
	Settle(context.Context) error
}

type RunningExecutionSteerer interface {
	// SubmitSteer waits for Scope to decide admission. Until then the caller
	// owns the command key and keeps the input available for the commit.
	SubmitSteer(ctx context.Context, ref ExecutorRef, input PreparedSteer) error
}

type RunningSubtreeCanceler interface {
	CancelRunningSubtree(
		ctx context.Context,
		ref ExecutorRef,
		memberID scoperun.ProcessID,
		reason string,
	) error
}

type WaitingSubtreeCancellationPreparer interface {
	PrepareWaitingSubtreeCancellation(
		ctx context.Context,
		request WaitingSubtreeCancellationRequest,
	) (PreparedWaitingSubtreeCancellation, error)
}

type WaitingSubtreeDisposition bool

const (
	WaitingSubtreeStaysWaiting   WaitingSubtreeDisposition = false
	WaitingSubtreeResumesRunning WaitingSubtreeDisposition = true
)

// The holder of Run admission discards the claim on return. Applying the
// durable decision consumes it, including any required continuation.
type WaitingSubtreeChange interface {
	Apply(context.Context, WaitingSubtreeDisposition) error
	Discard()
}

type PreparedWaitingSubtreeCancellation struct {
	CanceledMembers      map[scoperun.ProcessID]identity.RunID
	PendingInterruptions []MemberInterruption
	Checkpoint           ExecutorCheckpoint
	Change               WaitingSubtreeChange
}

type sessionReader interface {
	RequireWorkspace(session.Workspace) error
	Get(ctx context.Context, id identity.SessionID) (session.Session, error)
}

type sessionCreator interface {
	CheckProjectWork(context.Context, identity.ProjectID) error
	PrepareOpening(ctx context.Context, draft session.Draft) (session.Session, error)
	DefaultModelSelection() flamemodel.Selection
}

type rootRunReader interface {
	ActiveRoot(ctx context.Context, sessionID identity.SessionID) (*ActiveRoot, error)
	HasRootRun(ctx context.Context, sessionID identity.SessionID) (bool, error)
}

type requestStore interface {
	pendingReader
	SavePreview(context.Context, ApprovalPreview, time.Time) error
	Preview(context.Context, string) (ApprovalPreview, bool, error)
}

type pendingReader interface {
	Get(ctx context.Context, rootRunID identity.RunID) (Pending, bool, error)
}

type Projection interface {
	Run(ctx context.Context, runID identity.RunID) (run.Run, bool, error)
	Tree(ctx context.Context, runID identity.RunID) ([]run.Run, error)
}

type ItemProjection interface {
	ItemsByID(ctx context.Context, ids []identity.ItemID) (map[identity.ItemID]transcript.Item, error)
	Item(ctx context.Context, itemID identity.ItemID) (transcript.Item, bool, error)
}

type RootExecutionStart struct {
	ChatOrigin modelref.ChatOrigin
	ExecutionScope
	RunID                    identity.RunID
	RestrictedTools          *tool.Restrictions
	ModelSelection           flamemodel.Selection
	Options                  *chat.Options
	Instructions             string
	InterruptTypes           []run.InterruptType
	ChildRunAdmissionEnabled bool
}

type MemberBinding struct {
	RunID           identity.RunID
	MemberID        scoperun.ProcessID
	ParentRunID     identity.RunID
	SpawnedByItemID identity.ItemID
}

type ExecutionMember struct {
	run.TreeMember
	MemberID       scoperun.ProcessID
	ModelSelection flamemodel.Selection
	DrainedTools   []DrainedTool
}

type ExecutionContinuation struct {
	Session           session.Session
	ExecutorID        string
	Members           []ExecutionMember
	Checkpoint        ExecutorCheckpoint
	Capabilities      run.Capabilities
	GoalIncarnationID goalref.IncarnationID
}

type isolationProvider interface {
	Isolate(ctx context.Context, sessionID identity.SessionID, source session.Workspace) (session.Workspace, error)
}
