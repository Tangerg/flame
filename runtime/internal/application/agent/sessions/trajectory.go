package sessions

import (
	"context"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/annotation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelcall"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/sdk/go/identity"
)

type TrajectoryKind string

const (
	TrajectoryKindRun         TrajectoryKind = "run"
	TrajectoryKindModelCall   TrajectoryKind = "modelCall"
	TrajectoryKindItem        TrajectoryKind = "item"
	TrajectoryKindToolAttempt TrajectoryKind = "toolAttempt"
)

type TrajectoryFilter struct {
	SessionID       identity.SessionID
	HistoryID       string
	RunID           identity.RunID
	IncludeChildren bool
	ItemID          identity.ItemID
	Kind            TrajectoryKind
}

type TrajectoryItems interface {
	TraceItem(context.Context, ItemRecord, []annotation.Entry) error
	TraceAttempt(runs.OwnedToolAttempt)
}

// A list only needs the facts printed on the timeline.
type TrajectoryList interface {
	TrajectoryItems
	TraceRun(id identity.RunID, at time.Time, state run.State)
	TraceCall(id string, owner identity.RunID, at time.Time, model string, state modelcall.State)
}

// The export contains the sources in their original order. Wall time can
// move backwards, so timeline order cannot identify a history boundary.
type TrajectoryExport interface {
	TrajectoryItems
	ExportRun(context.Context, RunRecord)
	ExportCall(context.Context, ModelCall) error
}

func (c *QueryCoordinator) CheckTrajectory(ctx context.Context, f TrajectoryFilter) error {
	return c.readSnapshot(ctx, func(ctx context.Context) error { return c.checkTrajectory(ctx, f) })
}

func (c *QueryCoordinator) checkTrajectory(ctx context.Context, f TrajectoryFilter) error {
	if err := c.sessions.CheckHistory(ctx, f.SessionID, f.HistoryID); err != nil {
		return err
	}
	if !f.RunID.IsZero() {
		_, err := c.runInSession(ctx, f.RunID, f.SessionID)
		return err
	}
	return nil
}

func (c *QueryCoordinator) ListTrajectory(ctx context.Context, f TrajectoryFilter, dst TrajectoryList) error {
	return c.readSnapshot(ctx, func(ctx context.Context) error {
		if err := c.checkTrajectory(ctx, f); err != nil {
			return err
		}
		if f.ItemID.IsZero() {
			if err := c.sessions.TraceRunsAndCalls(ctx, f, dst); err != nil {
				return err
			}
		}
		switch f.Kind {
		case "", TrajectoryKindItem, TrajectoryKindToolAttempt:
			return c.transcript.TraceItems(ctx, f, dst)
		}
		return nil
	})
}

func (c *QueryCoordinator) ExportTrajectory(
	ctx context.Context, id identity.SessionID, historyID string, children bool, dst TrajectoryExport,
) error {
	return c.readSnapshot(ctx, func(ctx context.Context) error {
		if err := c.sessions.CheckHistory(ctx, id, historyID); err != nil {
			return err
		}
		records, bytes, err := c.sessions.TrajectoryExportSize(ctx, id)
		if err != nil {
			return err
		}
		if records > MaximumTrajectoryExportRecords || bytes > MaximumTrajectoryExportBytes {
			return ErrExportTooLarge
		}
		if err := c.sessions.ExportRunsAndCalls(ctx, id, children, CallExchange.forCaller(ctx), dst); err != nil {
			return err
		}
		return c.transcript.TraceItems(ctx, TrajectoryFilter{SessionID: id, HistoryID: historyID, IncludeChildren: children}, dst)
	})
}
