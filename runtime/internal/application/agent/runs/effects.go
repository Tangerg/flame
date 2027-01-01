package runs

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

type OpeningCommitter interface {
	CommitOpening(ctx context.Context, opening OpeningCommit) error
}

// EventCommitter admits at most one attempt per call and Segment, including
// refusals. A conflict rejects the entire commit before dispatch is acknowledged.
type EventCommitter interface {
	CommitExecutionTree(ctx context.Context, commit ExecutionTreeCommit) error
	CommitTreeEnd(ctx context.Context, events TreeBoundary) error
	CommitEvent(ctx context.Context, commit EventCommit) error
}

type TreeBarrierCommitter interface {
	CommitTreeBarrier(ctx context.Context, barrier TreeBarrierCommit) error
}

type CheckpointReader interface {
	LoadCheckpoint(ctx context.Context, rootRunID identity.RunID) (ExecutorCheckpoint, error)
}

type WaitingSubtreeCancellationCommitter interface {
	CommitWaitingSubtreeCancellation(ctx context.Context, commit WaitingSubtreeCancellationCommit) error
}

// SessionNamer works beside the Run it is called for. The caller still holds
// Session admission, so the history cannot change before the name is claimed.
type SessionNamer interface {
	NameSession(ctx context.Context, opened Opened)
}

type Opened struct {
	SessionID identity.SessionID
	RunID     identity.RunID
	Workspace session.Workspace
	UserText  string
}

type SegmentFinalizer interface {
	Finish(ctx context.Context, fin Finish) error
}

type Finish struct {
	SessionID identity.SessionID
	RunID     identity.RunID
	Workspace session.Workspace
	ending    run.Ending
}

func (f Finish) Parked() bool { return f.ending == nil }

func (f Finish) Outcome() (runoutcome.Kind, bool) {
	if f.Parked() {
		return "", false
	}
	return f.ending.Outcome(), true
}
