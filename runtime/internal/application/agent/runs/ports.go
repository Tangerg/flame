package runs

import (
	"context"
	"iter"
	"time"

	"github.com/Tangerg/flame/runtime/internal/domain/automation/goalref"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	corechat "github.com/Tangerg/scope/core/chat"
)

type RootExecutionStarter interface {
	StageRoot(ctx context.Context, start RootExecutionStart) (ExecutorRef, error)
	BeginRoot(ctx context.Context, ref ExecutorRef) error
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
	Read(ctx context.Context, sessionID identity.SessionID) ([]corechat.Message, error)
}

// Implementations return a self-contained snapshot; the executor never calls back
// into this port while running or restoring.
type WorkingContextComposer interface {
	ComposeWorkingContext(ctx context.Context, input WorkingContextInput) (WorkingContext, error)
}

type modelAdmitter interface {
	AdmitSelection(ctx context.Context, selection flamemodel.Selection) error
}

type WorkingContextInput struct {
	Session  session.Session
	CWD      string
	Message  corechat.Message
	FirstRun bool
}

// WorkingContext is what a Run is told before its first model call: the
// instructions it keeps, and its opening message with everything added to it.
type WorkingContext struct {
	Instructions string
	Message      corechat.Message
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
	CheckSource(context.Context, tool.Ref, framevalue.Digest) error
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
	SubmitSteer(ctx context.Context, ref ExecutorRef, input PreparedSteer) (identity.ItemID, error)
}

type RunningSubtreeCanceler interface {
	CancelRunningSubtree(
		ctx context.Context,
		ref ExecutorRef,
		memberID string,
		reason string,
	) error
}

type WaitingSubtreeCancellationPreparer interface {
	PrepareWaitingSubtreeCancellation(
		ctx context.Context,
		request WaitingSubtreeCancellationRequest,
	) (PreparedWaitingSubtreeCancellation, error)
}

type WaitingSubtreeDisposition string

const (
	WaitingSubtreeStaysWaiting   WaitingSubtreeDisposition = "waiting"
	WaitingSubtreeResumesRunning WaitingSubtreeDisposition = "running"
)

func (w WaitingSubtreeDisposition) Valid() bool {
	return w == WaitingSubtreeStaysWaiting || w == WaitingSubtreeResumesRunning
}

type waitingSubtreeChange interface {
	Apply(disposition WaitingSubtreeDisposition) error
	Continue(ctx context.Context) error
	Discard() error
}

type PreparedWaitingSubtreeCancellation struct {
	canceledMemberIDs    []string
	pendingInterruptions []MemberInterruption
	checkpoint           ExecutorCheckpoint
	change               waitingSubtreeChange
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

type terminationCommitter interface {
	CommitParkedTermination(ctx context.Context, sessionID identity.SessionID, pending Pending, finishedAt time.Time, ending run.Ending) error
}

type Projection interface {
	ListRuns(context.Context, identity.SessionID) ([]run.Run, error)
	Run(ctx context.Context, runID identity.RunID) (run.Run, bool, error)
	Tree(ctx context.Context, runID identity.RunID) ([]run.Run, error)
}

type ItemProjection interface {
	Item(ctx context.Context, itemID identity.ItemID) (transcript.Item, bool, error)
}

type RootExecutionStart struct {
	SessionID                identity.SessionID
	RunID                    identity.RunID
	CWD                      string
	WorkspaceCWD             string
	Project                  identity.ProjectID
	Isolated                 bool
	RestrictedTools          *tool.Restrictions
	ModelSelection           flamemodel.Selection
	Options                  *corechat.Options
	Instructions             string
	Conversation             []corechat.Message
	InterruptTypes           []run.InterruptType
	ChildRunAdmissionEnabled bool
	GoalIncarnationID        goalref.IncarnationID
}

type ExecutionMember struct {
	RunID           identity.RunID
	MemberID        string
	ParentRunID     identity.RunID
	SpawnedByItemID identity.ItemID
	ModelSelection  flamemodel.Selection
	DrainedTools    []DrainedTool
}

type ExecutionContinuation struct {
	Session           session.Session
	ExecutorID        string
	RootRunID         identity.RunID
	Members           []ExecutionMember
	Checkpoint        ExecutorCheckpoint
	Capabilities      run.Capabilities
	GoalIncarnationID goalref.IncarnationID
}

type isolationProvider interface {
	Workspace(ctx context.Context, sessionID identity.SessionID, repositoryRoot string) (string, error)
}
