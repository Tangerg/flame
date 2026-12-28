package sessions

import (
	"context"
	"maps"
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

// A reader needs the last ordinal and only the revisions that can still
// change. The previous active tree may have finished between two reads.
type ViewPosition struct {
	newest    int64
	unsettled map[identity.ItemID]int64
	active    identity.RunID
}

type SessionView struct {
	Info Info
	HistoryPage
	Requests RequestSet
	Position ViewPosition
}

// View reads a session at one point. The first read opens a page and
// includes older items that can still change. Later reads include only
// new and revised items, even when several commits arrived together.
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
			view.Position.active = info.ActiveRoot.ID()
			members = append(members, info.ActiveRoot.ID())
		}
		if info.LastRoot != nil {
			members = append(members, info.LastRoot.ID())
		}
		if since != nil {
			view.Position.newest = since.newest
			if !since.active.IsZero() {
				members = append(members, since.active)
			}
		}
		view.Position.unsettled = make(map[identity.ItemID]int64)
		show := func(row ItemRecord) {
			members = append(members, row.RunID())
			view.Position.newest = max(view.Position.newest, row.Position.Ordinal)
			if !row.Final() {
				view.Position.unsettled[row.ID()] = row.Revision
			}
		}
		add := func(filter ItemFilter, before ItemPosition) error {
			return c.transcript.WalkItems(tx, filter, before, unlimited, func(row ItemRecord) (bool, error) {
				if filter.Active && row.Final() {
					return true, nil
				}
				show(row)
				if since != nil && since.unsettled[row.ID()] == row.Revision {
					return true, nil
				}
				return true, include(row)
			})
		}
		// Open requests and unresolved effects may already be in this window.
		addKnown := func(ids []identity.ItemID) error {
			ids = slices.DeleteFunc(ids, func(id identity.ItemID) bool { return view.Position.unsettled[id] != 0 })
			if len(ids) == 0 {
				return nil
			}
			return add(ItemFilter{SessionID: id, HistoryID: info.HistoryID, ItemIDs: ids, IncludeChildren: true, Order: transcript.NewestFirst}, ItemPosition{})
		}
		history := ItemFilter{SessionID: id, HistoryID: info.HistoryID, IncludeChildren: children, Order: transcript.NewestFirst}
		var next string
		if since != nil {
			history.Beyond = since.newest
			if err := add(history, ItemPosition{}); err != nil {
				return err
			}
			if err := addKnown(slices.Collect(maps.Keys(since.unsettled))); err != nil {
				return err
			}
		} else {
			var oldest ItemPosition
			next, err = c.readItems(tx, history, "", limit, func(row ItemRecord) (bool, error) {
				accepted, err := consume(row)
				if accepted {
					show(row)
					oldest = row.Position
				}
				return accepted, err
			})
			if err != nil {
				return err
			}
			if next != "" && info.ActiveRoot != nil {
				open := history
				open.Active = true
				if err := add(open, oldest); err != nil {
					return err
				}
			}
		}
		if next != "" && len(info.Unresolved) > 0 {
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
