package runtimebinding

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// A sessionReader has what the Runtime sent of a session. A change names every
// item that became another, so the others are read and projected only once.
type sessionReader struct {
	runtime   *Connection
	view      protocol.SessionView
	workspace workspace.Workspace
	items     map[string]shownItem
}

type shownItem struct {
	block    conversation.Block
	delivery *protocol.Delivery
}

func (r *Connection) newSessionReader(id string, view *protocol.SessionView) (*sessionReader, error) {
	if view == nil || view.Info.ID != id {
		return nil, runtimeContractViolation("invalid snapshot for %q", id)
	}
	return &sessionReader{runtime: r, view: *view, items: make(map[string]shownItem)}, nil
}

func (r *Connection) readSession(ctx context.Context, id string) (*sessionReader, error) {
	view, err := r.client.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: id})
	if err != nil {
		return nil, classifyError(err)
	}
	return r.newSessionReader(id, view)
}

func (r *Connection) GetSession(ctx context.Context, id string) (conversation.SessionSnapshot, error) {
	reader, err := r.readSession(ctx, id)
	if err != nil {
		return conversation.SessionSnapshot{}, err
	}
	return reader.snapshot(ctx)
}

func (r *Connection) ReadSessionTranscript(ctx context.Context, id string) (conversation.SessionSnapshot, error) {
	reader, err := r.readSession(ctx, id)
	if err != nil {
		return conversation.SessionSnapshot{}, err
	}
	if cursor := reader.view.Items.NextCursor; cursor != "" {
		request := protocol.ListItemsRequest{
			SessionKey: reader.view.Info.Key(), Order: protocol.ItemOrderDesc,
			PageQuery: protocol.PageQuery{Cursor: cursor, Limit: new(conversation.MaximumPageRows)},
		}
		for page, err := range r.itemPages(ctx, request) {
			if err != nil {
				return conversation.SessionSnapshot{}, err
			}
			reader.view = reader.view.Extend(*page)
		}
	}
	return reader.snapshot(ctx)
}

func (s *sessionReader) apply(change protocol.ViewChange) error {
	view, err := s.view.Apply(change)
	if err != nil {
		return runtimeContractViolation("invalid session change")
	}
	for _, item := range change.Items {
		delete(s.items, item.ID)
	}
	s.view = view
	return nil
}

func (s *sessionReader) snapshot(ctx context.Context) (conversation.SessionSnapshot, error) {
	info, key := s.view.Info, s.view.Info.Key()
	if s.workspace.ID != info.WorkspaceID {
		bound, err := s.runtime.sessionWorkspace(ctx, info.WorkspaceID)
		if err != nil {
			return conversation.SessionSnapshot{}, err
		}
		s.workspace = bound
	}
	out := conversation.SessionSnapshot{
		Session: projectSessionInfo(info, s.workspace), Plan: info.Current.Plan, Goal: info.Current.Goal,
		BeforeItems: s.view.Items.NextCursor,
	}
	for _, value := range s.view.Items.Runs {
		if value.SessionID != key.SessionID || value.HistoryID != key.HistoryID {
			return out, runtimeContractViolation("run %q has the wrong session history", value.ID)
		}
		run, err := projectRun(value)
		if err != nil {
			return out, runtimeContractViolation("session %s: %v", info.ID, err)
		}
		out.Runs = append(out.Runs, run)
	}
	for _, input := range s.view.Items.Inputs {
		out.Deliveries = append(out.Deliveries, input.Delivery)
	}
	for _, item := range slices.Backward(s.view.Items.Data) {
		if item.SessionKey != key {
			return out, runtimeContractViolation("item %s belongs to another session history", item.ID)
		}
		shown, err := s.show(ctx, item)
		if err != nil {
			return out, err
		}
		if shown.delivery != nil {
			out.Deliveries = append(out.Deliveries, *shown.delivery)
		}
		out.Transcript = append(out.Transcript, shown.block)
	}
	for _, request := range s.view.Requests {
		prompt, err := projectRequest(request, s.items[request.ItemID].block)
		if err != nil {
			return out, err
		}
		out.Interrupts = append(out.Interrupts, prompt)
	}
	if err := out.Validate(); err != nil {
		return out, runtimeContractViolation("session %s: %v", info.ID, err)
	}
	return out, nil
}

func (s *sessionReader) show(ctx context.Context, item protocol.Item) (shownItem, error) {
	if shown, known := s.items[item.ID]; known {
		return shown, nil
	}
	if err := s.runtime.resolveItemBody(ctx, &item); err != nil {
		return shownItem{}, err
	}
	block, err := s.runtime.projectItem(ctx, item)
	if err != nil {
		return shownItem{}, err
	}
	shown := shownItem{block: block, delivery: item.Body.Delivery}
	s.items[item.ID] = shown
	return shown, nil
}

func (r *Connection) ObserveSession(ctx context.Context, id string) (conversation.Observation, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	fail := func(err error) (conversation.Observation, error) {
		cancel()
		return conversation.Observation{}, err
	}
	view, events, err := r.client.WatchSession(streamCtx, protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: id}})
	if err != nil {
		return fail(classifyError(err))
	}
	reader, err := r.newSessionReader(id, view)
	if err != nil {
		return fail(err)
	}
	first, err := reader.snapshot(ctx)
	if err != nil {
		return fail(err)
	}
	return conversation.Observation{Snapshot: first, Updates: func(yield func(conversation.SessionUpdate, error) bool) {
		defer cancel()
		for event, err := range events {
			if err != nil {
				yield(conversation.SessionUpdate{}, classifyError(err))
				return
			}
			update, err := reader.follow(ctx, event)
			if !yield(update, err) || err != nil {
				return
			}
		}
	}}, nil
}

func (s *sessionReader) follow(ctx context.Context, event protocol.SessionEvent) (conversation.SessionUpdate, error) {
	switch {
	case event.Preview != nil:
		return conversation.SessionUpdate{Preview: event.Preview}, nil
	case event.PreviewEnd != nil:
		return conversation.SessionUpdate{PreviewEnd: event.PreviewEnd}, nil
	case event.Change != nil:
		if err := s.apply(*event.Change); err != nil {
			return conversation.SessionUpdate{}, err
		}
		snapshot, err := s.snapshot(ctx)
		return conversation.SessionUpdate{Snapshot: &snapshot}, err
	case event.Reset == nil:
		return conversation.SessionUpdate{}, runtimeContractViolation("empty session notification")
	case event.Reset.Reason == protocol.ResetHistoryChanged:
		return conversation.SessionUpdate{}, conversation.ErrDisconnected
	default:
		return conversation.SessionUpdate{}, fmt.Errorf("%w: %s", conversation.ErrNotFound, event.Reset.Reason)
	}
}
