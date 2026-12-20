package sessions

import (
	"context"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type TrajectoryKind string

const (
	TrajectoryKindRun      TrajectoryKind = "run"
	TrajectoryKindEndpoint TrajectoryKind = "attempt"
	TrajectoryKindModel    TrajectoryKind = "invocation"
	TrajectoryKindItem     TrajectoryKind = "item"
)

type TrajectoryEntry interface {
	Position() TrajectoryPosition
}

type TrajectoryRun struct{ RunRecord }

type TrajectoryModel struct {
	RunID      identity.RunID
	Invocation runs.ModelInvocationCommit
}

type TrajectoryEndpoint struct{ Observation modelref.EndpointObservation }

type TrajectoryItem struct{ Item ItemRecord }

func (s TrajectoryRun) Position() TrajectoryPosition {
	return TrajectoryPosition{OccurredAt: s.Run.CreatedAt(), Kind: TrajectoryKindRun, ID: s.Run.ID().String()}
}

func (s TrajectoryModel) Position() TrajectoryPosition {
	return TrajectoryPosition{OccurredAt: s.Invocation.StartedAt, Kind: TrajectoryKindModel, ID: s.Invocation.CallID}
}

func (s TrajectoryEndpoint) Position() TrajectoryPosition {
	call := s.Observation.Snapshot().Invocation
	return TrajectoryPosition{OccurredAt: call.StartedAt.UTC(), Kind: TrajectoryKindEndpoint, ID: call.ID}
}

func (s TrajectoryItem) Position() TrajectoryPosition {
	return TrajectoryPosition{OccurredAt: s.Item.OccurredAt(), Kind: TrajectoryKindItem, ID: s.Item.ID().String()}
}

type TrajectoryPosition struct {
	OccurredAt time.Time
	Kind       TrajectoryKind
	ID         string
}

type trajectoryAnnotations interface {
	ListSession(context.Context, identity.SessionID) ([]annotation.Entry, error)
}
type trajectoryTools interface {
	ListSession(context.Context, identity.SessionID) ([]RecordedToolAttempt, error)
}

type TrajectoryFilter struct {
	SessionID       identity.SessionID
	HistoryID       string
	RunID           identity.RunID
	IncludeChildren bool
	RootsOnly       bool
	ItemID          identity.ItemID
	Kind            string
}
type TrajectoryBatch struct {
	Entries     []TrajectoryEntry
	Annotations []annotation.Entry
	Tools       []RecordedToolAttempt
}

func (c *QueryCoordinator) CheckTrajectory(ctx context.Context, f TrajectoryFilter) error {
	return c.readSnapshot(ctx, func(tx context.Context) error { return c.checkTrajectory(tx, f) })
}
func (c *QueryCoordinator) checkTrajectory(ctx context.Context, f TrajectoryFilter) error {
	if err := c.checkHistory(ctx, f.SessionID, f.HistoryID); err != nil {
		return err
	}
	if !f.RunID.IsZero() {
		if _, err := c.RunDetail(ctx, f.RunID, f.SessionID, f.HistoryID); err != nil {
			return err
		}
	}
	return nil
}

// Visit in bounded batches inside one read transaction so annotation heads,
// attempt settlements and Item revisions refer to the same evidence.
func (c *QueryCoordinator) WalkTrajectory(ctx context.Context, f TrajectoryFilter, export bool, visit func(context.Context, TrajectoryBatch) error) error {
	return c.readSnapshot(ctx, func(tx context.Context) error {
		if err := c.checkTrajectory(tx, f); err != nil {
			return err
		}
		if export {
			n, size, err := c.sessions.TrajectoryExportSize(tx, f.SessionID)
			if err != nil {
				return err
			}
			if n > MaximumTrajectoryExportRecords || size > MaximumTrajectoryExportBytes {
				return ErrExportTooLarge
			}
		}
		notes, err := c.annotations.ListSession(tx, f.SessionID)
		if err != nil {
			return err
		}
		batch := TrajectoryBatch{Annotations: notes}
		if f.Kind == "" || f.Kind == "toolAttempt" {
			batch.Tools, err = c.toolAttempts.ListSession(tx, f.SessionID)
			if err != nil {
				return err
			}
		}
		var anchor *TrajectoryPosition
		for {
			rows, more, err := c.sessions.PageTrajectory(tx, f, anchor, 100)
			if err != nil {
				return err
			}
			batch.Entries = rows
			if err := visit(tx, batch); err != nil {
				return err
			}
			if !more {
				return nil
			}
			anchor = new(rows[len(rows)-1].Position())
			batch = TrajectoryBatch{}
		}
	})
}
