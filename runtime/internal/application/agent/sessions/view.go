package sessions

import (
	"context"
	"fmt"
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
	return runs.OpeningBasis{
		SessionID: value.ID(), HistoryID: i.HistoryID, LatestRoot: i.LastRootID(), WorkspaceID: value.Workspace().ID(),
		Project: value.Project(), ProjectRevision: i.Project.Revision(), Isolated: value.Isolated(), DefaultsVersion: value.Defaults().Version,
	}, nil
}

// A reader needs the last ordinal and only the revisions that can still
// change. The previous active tree may have finished between two reads.
type ViewPosition struct {
	newest    int64
	unsettled ItemRevisions
	active    identity.RunID
}

type View struct {
	Info Info
	HistoryPage
	Waiting  *WaitingRoot
	Position ViewPosition
}

// WaitingRoot links the open requests to the Run that answers them in HistoryPage.Runs.
type WaitingRoot struct {
	Index    int
	Requests RequestSet
}

// ViewRequest asks for a session at one point. Without a position the read
// opens a page, which ends at Limit or when Consume closes the page.
// With a position it reads what changed since then. Include takes the items
// outside the page: older ones that can still change, and changed ones.
type ViewRequest struct {
	SessionID       identity.SessionID
	RootRunID       identity.RunID
	IncludeChildren bool
	Since           *ViewPosition
	Limit           int
	Consume         ItemConsumer
	Include         func(ItemRecord) error
}

// View reads a session at one point. The first read opens a page and
// includes older items that can still change. Later reads include only
// new and revised items, even when several commits arrived together.
func (c *QueryCoordinator) View(ctx context.Context, request ViewRequest) (View, error) {
	var view View
	err := c.readSnapshot(ctx, func(ctx context.Context) error {
		read := viewRead{coordinator: c, request: request}
		err := read.collect(ctx)
		view = read.view
		return err
	})
	// End the read transaction before waiting. Finalization needs to write
	// the checkpoint and release plugin handles before clients can move on.
	if err == nil && (view.Info.ActiveRoot == nil || view.Info.ActiveRoot.State() == run.Waiting) {
		err = c.waitForSettlement(ctx, request.SessionID)
	}
	return view, err
}

type viewRead struct {
	coordinator *QueryCoordinator
	request     ViewRequest
	view        View
	members     []identity.RunID
}

func (r *viewRead) collect(ctx context.Context) error {
	info, err := r.coordinator.material.ReadInfo(ctx, r.request.SessionID)
	if err != nil {
		return err
	}
	r.view.Info = info
	r.view.Position.unsettled = make(ItemRevisions)
	if info.ActiveRoot != nil {
		r.view.Position.active = info.ActiveRoot.ID
		r.members = append(r.members, info.ActiveRoot.ID)
	}
	if info.LastRoot != nil {
		r.members = append(r.members, info.LastRoot.ID)
	}
	history := ItemFilter{
		SessionID: r.request.SessionID, HistoryID: info.HistoryID, RunID: r.request.RootRunID,
		IncludeChildren: r.request.IncludeChildren, Order: transcript.NewestFirst,
	}
	var next string
	if since := r.request.Since; since != nil {
		err = r.follow(ctx, history, *since)
	} else {
		next, err = r.open(ctx, history)
	}
	if err != nil {
		return err
	}
	r.view.HistoryPage, err = r.coordinator.around(ctx, history, r.members)
	r.view.NextItems = next
	if err != nil || info.ActiveRoot == nil || info.ActiveRoot.State() != run.Waiting {
		return err
	}
	return r.readRequests(ctx)
}

func (r *viewRead) open(ctx context.Context, history ItemFilter) (string, error) {
	if !history.RunID.IsZero() {
		root, err := r.coordinator.runInSession(ctx, history.RunID, history.SessionID)
		if err != nil {
			return "", err
		}
		if root.Lineage().IsChild() {
			return "", transcript.ErrNotRoot
		}
		// A Goal can stop before it publishes its first Item.
		r.members = append(r.members, root.ID())
	}
	next, err := r.coordinator.readItems(ctx, history, "", r.request.Limit, func(row ItemRecord) (ItemStep, error) {
		step, err := r.request.Consume(row)
		if step != LeaveItem && err == nil {
			r.show(row)
		}
		return step, err
	})
	if err != nil || next.cursor == "" {
		return "", err
	}
	info := r.view.Info
	if info.ActiveRoot != nil {
		active := history
		active.Active = true
		if err := r.include(ctx, active, next.last); err != nil {
			return "", err
		}
	}
	unresolved := make(ItemRevisions, len(info.Unresolved))
	for _, call := range info.Unresolved {
		if id := call.ID(); r.view.Position.unsettled[id] == 0 {
			unresolved[id] = 0
		}
	}
	if len(unresolved) > 0 {
		history.AfterRevision = unresolved
		err = r.include(ctx, history, ItemPosition{})
	}
	return next.cursor, err
}

func (r *viewRead) follow(ctx context.Context, history ItemFilter, since ViewPosition) error {
	r.view.Position.newest = since.newest
	maps.Copy(r.view.Position.unsettled, since.unsettled)
	if !since.active.IsZero() {
		r.members = append(r.members, since.active)
	}
	history.Beyond = since.newest
	if err := r.include(ctx, history, ItemPosition{}); err != nil {
		return err
	}
	return r.includeKnown(ctx, since.unsettled)
}

func (r *viewRead) readRequests(ctx context.Context) error {
	root := r.view.Info.ActiveRoot.ID
	active := slices.IndexFunc(r.view.Runs, func(record RunRecord) bool { return record.ID() == root })
	if active < 0 {
		return fmt.Errorf("sessions: missing active run %q", root)
	}
	record := r.view.Runs[active]
	pending, found, err := r.coordinator.interrupts.Get(ctx, root)
	if err != nil {
		return err
	}
	if !found || len(pending.Interrupts) != record.RequiredCount {
		return fmt.Errorf("sessions: waiting run %q lacks a complete request set", root)
	}
	sets, err := r.coordinator.requestSets(ctx, []RequestSource{{
		Root: record.Run, HistoryID: record.HistoryID,
		WorkspaceID: r.view.Info.Session.Workspace().ID(), Pending: &pending,
	}})
	if err != nil {
		return err
	}
	set := sets[root]
	r.view.Waiting = &WaitingRoot{Index: active, Requests: *set}
	asked := make(ItemRevisions, len(set.Requests))
	for _, request := range set.Requests {
		if id := request.Item.ID(); r.view.Position.unsettled[id] == 0 {
			asked[id] = 0
		}
	}
	return r.includeKnown(ctx, asked)
}

func (r *viewRead) include(ctx context.Context, filter ItemFilter, before ItemPosition) error {
	_, err := r.coordinator.transcript.WalkItems(ctx, filter, before, UnlimitedItems, func(row ItemRecord) (ItemStep, error) {
		r.show(row)
		return TakeItem, r.request.Include(row)
	})
	return err
}

func (r *viewRead) includeKnown(ctx context.Context, revisions ItemRevisions) error {
	if len(revisions) == 0 {
		return nil
	}
	return r.include(ctx, ItemFilter{
		SessionID: r.request.SessionID, HistoryID: r.view.Info.HistoryID, AfterRevision: revisions,
		IncludeChildren: true, Order: transcript.NewestFirst,
	}, ItemPosition{})
}

func (r *viewRead) show(row ItemRecord) {
	r.members = append(r.members, row.RunID())
	r.view.Position.newest = max(r.view.Position.newest, row.Position.Ordinal)
	if row.Final() {
		delete(r.view.Position.unsettled, row.ID())
	} else {
		r.view.Position.unsettled[row.ID()] = row.Revision
	}
}
