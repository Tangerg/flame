package runs

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type ActiveExecution struct {
	Run     run.Run
	Session session.Session
	Tools   []OwnedToolAttempt
	Items   map[identity.ItemID]transcript.Item
}

type uncertainExecutionRecovery interface {
	StageUncertainExecution(context.Context, ActiveExecution) (UncertainRecovery, error)
	BeginUncertainExecution(context.Context, ExecutorRef) error
}

type UncertainRecovery interface{ uncertainRecovery() }

type RecoveryUnavailable struct{}
type RecoveryDeferred struct{}

type StagedRecovery struct {
	Ref   ExecutorRef
	Tools []RecoveredTool
}

func (RecoveryUnavailable) uncertainRecovery() {}
func (RecoveryDeferred) uncertainRecovery()    {}
func (StagedRecovery) uncertainRecovery()      {}

type RecoveredTool struct {
	Start      ToolCallStarted
	Invocation OwnedToolAttempt
}

var ErrOriginalSourcePending = errors.New("runs: a plugin or tool source of the execution is temporarily unavailable")

type recoveringRun struct {
	session   session.Session
	admission ownership.RunAdmission
}

func (r *Recovery) claimRun(ctx context.Context, candidate ExecutionRoot) (*recoveringRun, error) {
	if running := r.deferred[candidate.RunID]; running != nil {
		delete(r.deferred, candidate.RunID)
		return running, nil
	}
	sess, err := r.store.SessionByID(ctx, candidate.SessionID)
	if err != nil {
		return nil, err
	}
	admission, acquired, err := r.coordinator.admission.AcquireRecoveryRun(ctx, candidate.SessionID, sess.Workspace().Path())
	if err != nil || !acquired {
		return nil, err
	}
	return &recoveringRun{session: sess, admission: admission}, nil
}

func (r *Recovery) revive(ctx context.Context, tree recoveryTree, running *recoveringRun) (bool, error) {
	active := ActiveExecution{Run: tree.root, Session: running.session, Tools: tree.attempts, Items: tree.open}
	decision, err := r.executor.StageUncertainExecution(ctx, active)
	if err != nil {
		return false, err
	}
	switch result := decision.(type) {
	case RecoveryUnavailable:
		return false, nil
	case RecoveryDeferred:
		r.deferred[tree.root.ID()] = running
		return true, nil
	case StagedRecovery:
		return true, r.coordinator.openRevivedSegment(ctx, active, running.admission, result, r.executor)
	default:
		return false, errors.New("missing uncertain recovery outcome")
	}
}

func (c *Coordinator) openRevivedSegment(ctx context.Context, active ActiveExecution, admission ownership.RunAdmission, recovered StagedRecovery, executor uncertainExecutionRecovery) (err error) {
	staged := ownStagedExecution(c.segments.releases, recovered.Ref)
	defer func() { err = staged.abandon(ctx, err, "staged recovery") }()

	root := active.Run
	owner := ExecutionRoot{SessionID: root.SessionID(), RunID: root.ID()}
	member := Continuation{RunID: root.ID(), MemberID: owner.MemberID()}
	for _, call := range recovered.Tools {
		member.DrainedTools = append(member.DrainedTools, DrainedTool{
			ItemID: call.Invocation.ItemID, CallID: call.Invocation.CallID, SourceCallID: call.Start.SourceCallID,
		})
	}
	if err := member.validate(); err != nil {
		return err
	}
	handoff := &treeContinuation{
		continuationMembers: continuationMembers{postorder: []Continuation{member}, runs: map[identity.RunID]run.Run{root.ID(): root}},
		items:               active.Items, recoveredTools: recovered.Tools,
	}
	_, err = c.segments.openSegment(ctx, segmentSpec{
		segmentScope: segmentScope{
			RunID: root.ID(), SegmentID: root.ActiveSegmentID(), SessionID: root.SessionID(),
			ExecutorID: recovered.Ref.ExecutorID, Workspace: active.Session.Workspace(), Isolated: active.Session.Isolated(),
			admission: admission,
		},
		Opening: treeResumption{Continuation: handoff}, staged: staged,
		BeginExecution: func(ctx context.Context) error { return executor.BeginUncertainExecution(ctx, recovered.Ref) },
	})
	return err
}
