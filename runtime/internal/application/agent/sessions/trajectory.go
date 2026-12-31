package sessions

import (
	"context"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type TrajectoryKind string

const (
	TrajectoryKindRun       TrajectoryKind = "run"
	TrajectoryKindModelCall TrajectoryKind = "modelCall"
	TrajectoryKindItem      TrajectoryKind = "item"
	// An Item stands for the attempts to run its tool.
	TrajectoryKindToolAttempt TrajectoryKind = "toolAttempt"
)

type TrajectoryEntry interface {
	Position() TrajectoryPosition
}

type TrajectoryRun struct{ RunRecord }

type TrajectoryModelCall struct {
	ID        string
	StartedAt time.Time
	RunID     identity.RunID
	Model     string
	State     modelcall.State
}

type TrajectoryItem struct{ Item ItemRecord }

func (r TrajectoryRun) Position() TrajectoryPosition {
	return TrajectoryPosition{OccurredAt: r.Run.CreatedAt(), Kind: TrajectoryKindRun, ID: r.Run.ID().String()}
}

func (c TrajectoryModelCall) Position() TrajectoryPosition {
	return TrajectoryPosition{OccurredAt: c.StartedAt, Kind: TrajectoryKindModelCall, ID: c.ID}
}

func (i TrajectoryItem) Position() TrajectoryPosition {
	return TrajectoryPosition{OccurredAt: i.Item.OccurredAt(), Kind: TrajectoryKindItem, ID: i.Item.ID().String()}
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
	ListSession(context.Context, identity.SessionID) ([]runs.OwnedToolAttempt, error)
}

type TrajectoryFilter struct {
	SessionID       identity.SessionID
	HistoryID       string
	RunID           identity.RunID
	IncludeChildren bool
	RootsOnly       bool
	ItemID          identity.ItemID
	Kind            TrajectoryKind
}
type TrajectoryBatch struct {
	Entries     []TrajectoryEntry
	Annotations []annotation.Entry
	Tools       []runs.OwnedToolAttempt
}

func (c *QueryCoordinator) CheckTrajectory(ctx context.Context, f TrajectoryFilter) error {
	return c.readSnapshot(ctx, func(ctx context.Context) error { return c.checkTrajectory(ctx, f) })
}
func (c *QueryCoordinator) checkTrajectory(ctx context.Context, f TrajectoryFilter) error {
	if err := c.checkHistory(ctx, f.SessionID, f.HistoryID); err != nil {
		return err
	}
	if !f.RunID.IsZero() {
		if _, err := c.runInSession(ctx, f.RunID, f.SessionID); err != nil {
			return err
		}
	}
	return nil
}

// Visit in bounded batches inside one read transaction so annotation heads,
// model calls and Item revisions refer to the same evidence.
func (c *QueryCoordinator) WalkTrajectory(ctx context.Context, f TrajectoryFilter, export bool, visit func(context.Context, TrajectoryBatch) error) error {
	return c.readSnapshot(ctx, func(ctx context.Context) error {
		if err := c.checkTrajectory(ctx, f); err != nil {
			return err
		}
		if export {
			records, bytes, err := c.sessions.TrajectoryExportSize(ctx, f.SessionID)
			if err != nil {
				return err
			}
			if records > MaximumTrajectoryExportRecords || bytes > MaximumTrajectoryExportBytes {
				return ErrExportTooLarge
			}
		}
		notes, err := c.annotations.ListSession(ctx, f.SessionID)
		if err != nil {
			return err
		}
		batch := TrajectoryBatch{Annotations: notes}
		if f.Kind == "" || f.Kind == TrajectoryKindToolAttempt {
			batch.Tools, err = c.toolAttempts.ListSession(ctx, f.SessionID)
			if err != nil {
				return err
			}
		}
		var anchor *TrajectoryPosition
		for {
			rows, more, err := c.sessions.PageTrajectory(ctx, f, anchor, 100)
			if err != nil {
				return err
			}
			batch.Entries = rows
			if err := visit(ctx, batch); err != nil {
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
