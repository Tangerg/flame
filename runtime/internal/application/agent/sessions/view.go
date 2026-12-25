package sessions

import (
	"context"

	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/pagination"
)

type Info struct {
	AnnotationCount int64
	CatalogEntry
	Project     project.Project
	Policy      approvals.Policy
	Plan        plan.Current
	Goal        *goal.Goal
	Maintenance *Maintenance
	// Calls that may have taken effect and that nobody has acknowledged.
	Unresolved []transcript.Item
}

// A Goal may queue behind the current root, but it cannot cross a history
// barrier. Check the same evidence again when the driver opens each root.
func (i Info) CheckExecution() error {
	if i.Maintenance != nil {
		return ErrMaintenancePending
	}
	if len(i.Unresolved) > 0 {
		return ErrUnresolvedHistory
	}
	return i.Project.CheckWork()
}

func (i Info) OpeningBasis() (runs.OpeningBasis, error) {
	if i.ActiveRoot != nil {
		return runs.OpeningBasis{}, run.ErrSessionBusy
	}
	if err := i.CheckExecution(); err != nil {
		return runs.OpeningBasis{}, err
	}
	value := i.Session
	basis := runs.OpeningBasis{
		SessionID: value.ID(), HistoryID: i.HistoryID, WorkspaceID: value.Workspace().ID(),
		Project: value.Project(), ProjectRevision: i.Project.Revision(), Isolated: value.Isolated(), DefaultsVersion: value.Defaults().Version,
	}
	if i.LastRoot != nil {
		basis.LatestRoot = i.LastRoot.ID()
	}
	return basis, nil
}

type SessionView struct {
	Info      Info
	NextItems string
	Inputs    pagination.Page[InputRecord]
	Requests  pagination.Page[RequestRow]
}

// The public windows use exactly the list filters, positions and read point
// of this view. Only the history window follows the child visibility option.
func (c *QueryCoordinator) View(ctx context.Context, id identity.SessionID, children bool, limit int, consume ItemConsumer) (SessionView, error) {
	var view SessionView
	err := c.readSnapshot(ctx, func(tx context.Context) error {
		info, err := c.material.ReadInfo(tx, id)
		if err != nil {
			return err
		}
		view.Info = info
		view.NextItems, err = c.readItems(tx, ItemFilter{SessionID: id, HistoryID: info.HistoryID, IncludeChildren: children, Order: transcript.NewestFirst}, "", limit, consume)
		if err != nil {
			return err
		}
		view.Inputs, err = c.Inputs(tx, InputQuery{SessionID: id, HistoryID: info.HistoryID, Disposition: PendingInput}, pagination.DefaultPageSize, "")
		if err != nil {
			return err
		}
		view.Requests, err = c.Requests(tx, RequestFilter{SessionID: id, HistoryID: info.HistoryID}, "", pagination.DefaultPageSize)
		return err
	})
	// End the read transaction before waiting. Finalization needs to write
	// the checkpoint and release plugin handles before clients can move on.
	if err == nil && (view.Info.ActiveRoot == nil || view.Info.ActiveRoot.State() == run.Waiting) {
		err = c.waitForSettlement(ctx, id)
	}
	return view, err
}
