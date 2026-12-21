package runtimebinding

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

var errViewAdvanced = errors.New("session advanced while loading its details")

func (r *Connection) GetSession(ctx context.Context, id string) (conversation.SessionSnapshot, error) {
	out, _, err := r.sessionSnapshot(ctx, id, nil, false)
	return out, err
}

func (r *Connection) ReadSessionTranscript(ctx context.Context, id string) (conversation.SessionSnapshot, error) {
	out, _, err := r.sessionSnapshot(ctx, id, nil, true)
	return out, err
}

// Secondary reads may race a commit. Never attach a new answer set or run detail to
// an older root. Only retry on evidence that the committed view has advanced.
func (r *Connection) sessionSnapshot(ctx context.Context, id string, view *protocol.SessionView, full bool) (conversation.SessionSnapshot, *protocol.SessionView, error) {
	var previous string
	for {
		if view == nil {
			var err error
			view, err = r.client.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: id})
			if err != nil {
				return conversation.SessionSnapshot{}, nil, classifyError(err)
			}
		}
		if view == nil || view.Info.ID != id || view.Cursor == "" {
			return conversation.SessionSnapshot{}, nil, runtimeContractViolation("invalid snapshot for %q", id)
		}
		if view.Cursor == previous {
			return conversation.SessionSnapshot{}, nil, runtimeContractViolation("session %q details disagree with its view", id)
		}
		out, err := r.projectSessionSnapshot(ctx, view, full)
		if !errors.Is(err, errViewAdvanced) {
			return out, view, err
		}
		previous, view = view.Cursor, nil
	}
}

func (r *Connection) projectSessionSnapshot(ctx context.Context, view *protocol.SessionView, full bool) (conversation.SessionSnapshot, error) {
	var out conversation.SessionSnapshot
	session, err := r.projectSession(ctx, view.Info)
	if err != nil {
		return out, err
	}
	out.Session = session
	out.Deliveries = slices.Clone(view.Inputs.Data)
	key := session.Key()
	current := view.Info.Current
	out.Goal = current.Goal
	if ref := current.Plan; ref != nil {
		out.Plan, err = r.client.GetPlan(ctx, protocol.GetPlanRequest{SessionKey: key, Version: ref.Version})
		if err != nil {
			return out, classifyError(err)
		}
		if out.Plan == nil || out.Plan.SessionID != session.ID || out.Plan.PlanRef != *ref {
			return out, runtimeContractViolation("plan disagrees with its reference")
		}
	}
	items := slices.Clone(view.Items.Data)
	out.BeforeItems = view.Items.NextCursor
	if full && out.BeforeItems != "" {
		query := protocol.ListItemsRequest{SessionKey: key, Order: protocol.ItemOrderDesc, PageQuery: protocol.PageQuery{Cursor: out.BeforeItems}}
		for page, err := range r.itemPages(ctx, query) {
			if err != nil {
				return out, err
			}
			items = append(items, page.Data...)
		}
		out.BeforeItems = ""
	}
	requests := view.Requests.Data
	if view.Requests.NextCursor != "" {
		if current.Active == nil {
			return out, runtimeContractViolation("open requests without an active run")
		}
		set, err := r.client.OpenRequestSet(ctx, protocol.OpenSetRequest{SessionKey: key, RootRunID: current.Active.ID})
		if err != nil {
			if errors.Is(err, protocol.ErrRequestClosed) || errors.Is(err, protocol.ErrRunFinished) {
				return out, errViewAdvanced
			}
			return out, classifyError(err)
		}
		if set.RequiredCount != len(set.Requests) || len(requests) == 0 || len(set.Requests) < len(requests) || set.Requests[0].ID != requests[0].ID {
			return out, errViewAdvanced
		}
		requests = set.Requests
	}
	byItem := make(map[string]*protocol.Request, len(requests))
	for i := range requests {
		req := &requests[i]
		if req.SessionKey != key || current.Active == nil || req.RootRunID != current.Active.ID || req.RequiredCount != len(requests) {
			return out, errViewAdvanced
		}
		if req.Answer.Allowed {
			condition := current.Active.Actions.Respond.Condition
			if condition == nil || req.Answer.Condition == nil || condition.Token != req.Answer.Condition.Token {
				return out, errViewAdvanced
			}
		}
		byItem[req.ItemID] = req
		if !slices.ContainsFunc(items, func(item protocol.Item) bool { return item.ID == req.ItemID }) {
			item, err := r.client.GetItem(ctx, protocol.GetItemRequest{SessionKey: key, ItemID: req.ItemID})
			if err != nil {
				return out, classifyError(err)
			}
			if item.State != protocol.ItemOpen {
				return out, errViewAdvanced
			}
			items = append(items, *item)
		}
	}
	slices.SortFunc(items, func(a, b protocol.Item) int {
		if len(a.Ordinal) != len(b.Ordinal) {
			return len(a.Ordinal) - len(b.Ordinal)
		}
		return strings.Compare(a.Ordinal, b.Ordinal)
	})
	if err := r.snapshotRuns(ctx, &out, current, items); err != nil {
		return out, err
	}
	prompts := make(map[string]conversation.Block, len(requests))
	for _, item := range items {
		if item.SessionKey != key {
			return out, runtimeContractViolation("item %s belongs to another session history", item.ID)
		}
		block, err := r.projectItem(ctx, item, byItem[item.ID])
		if err != nil {
			return out, err
		}
		if item.Body.Delivery != nil {
			out.Deliveries = append(out.Deliveries, *item.Body.Delivery)
		}
		out.Transcript = append(out.Transcript, block)
		if byItem[item.ID] != nil {
			prompts[item.ID] = block
		}
	}
	for _, req := range requests {
		prompt, err := projectRequest(req, prompts[req.ItemID])
		if err != nil {
			return out, err
		}
		out.Interrupts = append(out.Interrupts, prompt)
	}
	if err := out.Validate(); err != nil {
		return out, runtimeContractViolation("session %s: %v", session.ID, err)
	}
	return out, nil
}

// Fetch just enough descending run pages to identify the visible items and
// their ancestors. The session read owns the active and last settled roots.
func (r *Connection) snapshotRuns(ctx context.Context, out *conversation.SessionSnapshot, current protocol.Current, items []protocol.Item) error {
	key := out.Session.Key()
	need := map[string]bool{}
	for _, item := range items {
		need[item.RunID] = true
	}
	for _, ref := range []*protocol.Run{current.Active, current.Latest} {
		if ref != nil {
			need[ref.ID] = true
		}
	}
	var pages pagination.Traversal
	var runs []protocol.Run
	for len(need) > 0 {
		page, err := r.client.ListRuns(ctx, protocol.ListRunsRequest{SessionID: key.SessionID, HistoryID: key.HistoryID,
			IncludeChildren: r.SupportsFeature(protocol.FeatureChildRuns), PageQuery: protocol.PageQuery{Cursor: pages.Cursor()}})
		if err != nil {
			return classifyError(err)
		}
		for _, value := range page.Data {
			if value.SessionID != key.SessionID || value.HistoryID != key.HistoryID {
				return runtimeContractViolation("run %q has the wrong session history", value.ID)
			}
			if value.ParentRunID != "" {
				need[value.ParentRunID] = true
			}
			delete(need, value.ID)
			runs = append(runs, value)
			if len(need) == 0 {
				break
			}
		}
		if page.NextCursor == "" {
			break
		}
		if err := pages.Advance(page.NextCursor); err != nil {
			return runtimeContractViolation("list runs: %v", err)
		}
	}
	if len(need) != 0 {
		return errViewAdvanced
	}
	for _, raw := range slices.Backward(runs) {
		if raw.ParentRunID == "" {
			if raw.Status != protocol.RunStatusFinished && (current.Active == nil || current.Active.ID != raw.ID || current.Active.Status != raw.Status) {
				return errViewAdvanced
			}
			if current.Active != nil && raw.ID == current.Active.ID {
				if current.Active.Status != raw.Status {
					return errViewAdvanced
				}
				raw = *current.Active
			} else if current.Latest != nil && raw.ID == current.Latest.ID {
				raw = *current.Latest
			}
		}
		run, err := projectWork(raw)
		if err != nil {
			return err
		}
		if current.Active != nil && raw.ID == current.Active.ID || current.Latest != nil && raw.ID == current.Latest.ID {
			detail, err := r.GetRun(ctx, protocol.GetRunRequest{SessionKey: key, RunID: raw.ID})
			if err != nil {
				return err
			}
			if detail.Run.Status != raw.Status {
				return errViewAdvanced
			}
			if err := projectMetrics(&run, detail); err != nil {
				return err
			}
		}
		out.Runs = append(out.Runs, run)
	}
	if latest, ok := out.LatestRun(); ok {
		expected := current.Active
		if expected == nil {
			expected = current.Latest
		}
		if expected == nil || latest.ID != expected.ID {
			return errViewAdvanced
		}
	}
	return nil
}

func (r *Connection) ObserveSession(ctx context.Context, id string) (conversation.Observation, error) {
	var out conversation.Observation
	streamCtx, cancel := context.WithCancel(ctx)
	start, events, err := r.client.WatchSession(streamCtx, protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: id}})
	if err != nil {
		cancel()
		return out, classifyError(err)
	}
	if start == nil || start.Kind != protocol.WatchSnapshot || start.View == nil || events == nil {
		cancel()
		return out, runtimeContractViolation("watch omitted session baseline")
	}
	var observed *protocol.SessionView
	out.Snapshot, observed, err = r.sessionSnapshot(ctx, id, start.View, false)
	if err != nil {
		cancel()
		return out, err
	}
	latest := out.Snapshot
	out.Updates = func(yield func(conversation.SessionUpdate, error) bool) {
		defer cancel()
		for event, err := range events {
			var update conversation.SessionUpdate
			if err != nil {
				yield(update, classifyError(err))
				return
			}
			switch {
			case event.Preview != nil:
				update.Preview = event.Preview
			case event.PreviewEnd != nil:
				update.PreviewEnd = event.PreviewEnd
			case event.Reset != nil:
				if event.Reset.CanReload {
					yield(update, conversation.ErrDisconnected)
				} else {
					yield(update, fmt.Errorf("%w: %s", conversation.ErrNotFound, event.Reset.Reason))
				}
				return
			case event.Change != nil:
				change := event.Change
				if change.Cursor == observed.Cursor {
					continue
				}
				// A detail read may have required a newer snapshot while this
				// change was in transit. Only patch its exact predecessor.
				var next *protocol.SessionView
				if change.Previous == observed.Cursor {
					applied, err := observed.Apply(*change)
					if err != nil {
						yield(update, runtimeContractViolation("invalid session change"))
						return
					}
					next = &applied
				}
				var view conversation.SessionSnapshot
				if next != nil && len(change.Invalidate) == 0 && len(change.Items) == 0 && len(change.InvalidItems) == 0 && change.Inputs == nil && change.Requests == nil {
					view = latest
					observed = next
					view.Session, err = r.projectSession(ctx, next.Info)
					view.BeforeItems = next.Items.NextCursor
				} else {
					view, observed, err = r.sessionSnapshot(ctx, id, next, false)
				}
				if err != nil {
					yield(update, err)
					return
				}
				latest = view
				update.Snapshot = &view
			default:
				yield(update, runtimeContractViolation("empty session notification"))
				return
			}
			if !yield(update, nil) {
				return
			}
		}
	}
	return out, nil
}
