package sessions

import (
	"context"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/application/agent/approvals"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/domain/automation/goal"
	"github.com/Tangerg/flame/runtime/internal/domain/project"
	"github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/domain/run/transcript"
	"github.com/Tangerg/flame/runtime/internal/domain/session/plan"
	"github.com/Tangerg/flame/sdk/go/identity"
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

// unlimited is the limit of a walk that ends with its filter.
const unlimited = -1

// A ViewPosition is how far a reader has followed a session.
type ViewPosition struct {
	// Newest is the ordinal of the newest item that it has.
	Newest int64
	// Unsettled are the items it has that can still change.
	Unsettled []identity.ItemID
	// Active is the root Run that it knows as unfinished.
	Active identity.RunID
}

type SessionView struct {
	Info Info
	HistoryPage
	Requests RequestSet
	Position ViewPosition
}

// View reads the newest page of a session with everything around it at one
// point. Beside the page it includes what is older and can still change, and for
// a reader that continues, whatever came after its position. Only the history
// follows the child visibility option.
func (c *QueryCoordinator) View(ctx context.Context, id identity.SessionID, children bool, since *ViewPosition, limit int, consume ItemConsumer, include func(ItemRecord) error) (SessionView, error) {
	var view SessionView
	err := c.readSnapshot(ctx, func(tx context.Context) error {
		info, err := c.material.ReadInfo(tx, id)
		if err != nil {
			return err
		}
		view.Info = info
		var members []identity.RunID
		if info.ActiveRoot != nil {
			view.Position.Active = info.ActiveRoot.ID()
			members = append(members, info.ActiveRoot.ID())
		}
		if info.LastRoot != nil {
			members = append(members, info.LastRoot.ID())
		}
		if since != nil && !since.Active.IsZero() {
			members = append(members, since.Active)
		}
		shown := make(map[identity.ItemID]bool, limit)
		oldest := int64(0)
		show := func(row ItemRecord) {
			shown[row.ID()] = true
			members = append(members, row.RunID())
			view.Position.Newest = max(view.Position.Newest, row.Position.Ordinal)
			if !row.Final() {
				view.Position.Unsettled = append(view.Position.Unsettled, row.ID())
			}
		}
		add := func(filter ItemFilter, before ItemPosition) error {
			return c.transcript.WalkItems(tx, filter, before, unlimited, func(row ItemRecord) (bool, error) {
				if shown[row.ID()] || filter.Active && row.Final() {
					return true, nil
				}
				if err := include(row); err != nil {
					return false, err
				}
				show(row)
				return true, nil
			})
		}
		addKnown := func(ids []identity.ItemID) error {
			ids = slices.DeleteFunc(ids, func(id identity.ItemID) bool { return shown[id] })
			if len(ids) == 0 {
				return nil
			}
			return add(ItemFilter{SessionID: id, HistoryID: info.HistoryID, ItemIDs: ids, IncludeChildren: true, Order: transcript.NewestFirst}, ItemPosition{})
		}
		history := ItemFilter{SessionID: id, HistoryID: info.HistoryID, IncludeChildren: children, Order: transcript.NewestFirst}
		next, err := c.readItems(tx, history, "", limit, func(row ItemRecord) (bool, error) {
			accepted, err := consume(row)
			if accepted {
				show(row)
				oldest = row.Position.Ordinal
			}
			return accepted, err
		})
		if err != nil {
			return err
		}
		switch {
		case since != nil:
			if next != "" && oldest > since.Newest {
				missed := history
				missed.Beyond = since.Newest
				if err := add(missed, ItemPosition{Ordinal: oldest}); err != nil {
					return err
				}
			}
			if err := addKnown(slices.Clone(since.Unsettled)); err != nil {
				return err
			}
		case next != "":
			if info.ActiveRoot != nil {
				open := history
				open.Active = true
				if err := add(open, ItemPosition{Ordinal: oldest}); err != nil {
					return err
				}
			}
			unresolved := make([]identity.ItemID, len(info.Unresolved))
			for i, call := range info.Unresolved {
				unresolved[i] = call.ID()
			}
			if err := addKnown(unresolved); err != nil {
				return err
			}
		}
		view.HistoryPage, err = c.around(tx, history, members)
		view.NextItems = next
		if err != nil || info.ActiveRoot == nil {
			return err
		}
		active := slices.IndexFunc(view.Runs, func(record RunRecord) bool { return record.ID() == info.ActiveRoot.ID() })
		view.Requests, err = c.requestSet(tx, view.Runs[active])
		if err != nil {
			return err
		}
		asked := make([]identity.ItemID, len(view.Requests.Requests))
		for i, request := range view.Requests.Requests {
			asked[i] = request.Item.ID()
		}
		return addKnown(asked)
	})
	// End the read transaction before waiting. Finalization needs to write
	// the checkpoint and release plugin handles before clients can move on.
	if err == nil && (view.Info.ActiveRoot == nil || view.Info.ActiveRoot.State() == run.Waiting) {
		err = c.waitForSettlement(ctx, id)
	}
	return view, err
}
