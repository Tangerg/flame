package runtimebinding

import (
	"context"
	"fmt"
	"maps"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func (r *Connection) GetSession(ctx context.Context, id string) (conversation.View, error) {
	view, err := r.client.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: id})
	if err != nil {
		return conversation.View{}, classifyError(err)
	}
	return r.openView(ctx, id, view)
}

func (r *Connection) ReadSessionTranscript(ctx context.Context, id string) (conversation.View, error) {
	view, err := r.GetSession(ctx, id)
	if err != nil {
		return conversation.View{}, err
	}
	return r.LoadHistory(ctx, view)
}

func (r *Connection) LoadHistory(ctx context.Context, view conversation.View) (conversation.View, error) {
	pages := pagination.FromCursor(view.Items.NextCursor)
	for pages.Cursor() != "" {
		page, err := r.earlierPage(ctx, view.Info.Key(), &pages, new(conversation.MaximumPageRows))
		if err != nil {
			return conversation.View{}, err
		}
		view = view.WithEarlier(page)
	}
	return view, nil
}

func (r *Connection) ReadEarlier(ctx context.Context, key protocol.SessionKey, cursor string) (conversation.HistoryPage, error) {
	pages := pagination.FromCursor(cursor)
	return r.earlierPage(ctx, key, &pages, nil)
}

func (r *Connection) earlierPage(ctx context.Context, key protocol.SessionKey, pages *pagination.Traversal, limit *int) (conversation.HistoryPage, error) {
	page, err := r.readItemPage(ctx, protocol.ListItemsRequest{
		SessionKey: key, Order: protocol.ItemOrderDesc,
		PageQuery: protocol.PageQuery{Cursor: pages.Cursor(), Limit: limit},
	}, pages)
	if err != nil {
		return conversation.HistoryPage{}, err
	}
	blocks := make(map[string]conversation.Block, len(page.Data))
	if err := r.bindItems(ctx, key, *page, blocks); err != nil {
		return conversation.HistoryPage{}, err
	}
	return conversation.HistoryPage{Items: *page, Blocks: blocks}, nil
}

func (r *Connection) openView(ctx context.Context, id string, source *protocol.SessionView) (conversation.View, error) {
	if source == nil || source.Info.ID != id {
		return conversation.View{}, runtimeContractViolation("invalid snapshot for %q", id)
	}
	return r.bindView(ctx, *source, conversation.View{}, nil)
}

// The SDK owns membership and order. Reuse resolved bodies and attachments
// only for items the Runtime left unchanged.
func (r *Connection) bindView(ctx context.Context, source protocol.SessionView, previous conversation.View, revised []protocol.Item) (conversation.View, error) {
	view := conversation.View{SessionView: source, Workspace: previous.Workspace}
	if view.Workspace.ID != source.Info.WorkspaceID {
		bound, err := r.sessionWorkspace(ctx, source.Info.WorkspaceID)
		if err != nil {
			return conversation.View{}, err
		}
		view.Workspace = bound
	}
	key := source.Info.Key()
	view.Blocks = make(map[string]conversation.Block, len(source.Items.Data))
	maps.Copy(view.Blocks, previous.Blocks)
	for _, item := range revised {
		delete(view.Blocks, item.ID)
	}
	if err := r.bindItems(ctx, key, source.Items, view.Blocks); err != nil {
		return conversation.View{}, err
	}
	for _, request := range source.Requests {
		if request.SessionKey != key {
			return conversation.View{}, runtimeContractViolation("request %s belongs to another session history", request.ID)
		}
		prompt, err := projectRequest(request, view.Blocks[request.ItemID])
		if err != nil {
			return conversation.View{}, err
		}
		view.Interrupts = append(view.Interrupts, prompt)
	}
	return view, nil
}

func (r *Connection) bindItems(ctx context.Context, key protocol.SessionKey, page protocol.ItemPage, blocks map[string]conversation.Block) error {
	for _, run := range page.Runs {
		if run.Key() != key {
			return runtimeContractViolation("run %q has the wrong session history", run.ID)
		}
	}
	for i, item := range page.Data {
		if item.SessionKey != key {
			return runtimeContractViolation("item %s belongs to another session history", item.ID)
		}
		if _, known := blocks[item.ID]; known {
			continue
		}
		if err := r.resolveItemBody(ctx, &page.Data[i]); err != nil {
			return err
		}
		block, err := r.projectItem(ctx, page.Data[i])
		if err != nil {
			return err
		}
		blocks[item.ID] = block
	}
	return nil
}

func (r *Connection) ObserveSession(ctx context.Context, id string) (conversation.Observation, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	source, events, err := r.client.WatchSession(streamCtx, protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: id}})
	if err != nil {
		cancel()
		return conversation.Observation{}, classifyError(err)
	}
	view, err := r.openView(streamCtx, id, source)
	if err != nil {
		cancel()
		return conversation.Observation{}, err
	}
	return conversation.Observation{Snapshot: view, Updates: func(yield func(conversation.SessionUpdate, error) bool) {
		defer cancel()
		for event, err := range events {
			if err != nil {
				yield(conversation.SessionUpdate{}, classifyError(err))
				return
			}
			update, err := r.follow(streamCtx, view, event)
			if !yield(update, err) || err != nil {
				return
			}
			if update.Snapshot != nil {
				view = *update.Snapshot
			}
		}
	}}, nil
}

func (r *Connection) follow(ctx context.Context, view conversation.View, event protocol.SessionEvent) (conversation.SessionUpdate, error) {
	switch {
	case event.Preview != nil:
		return conversation.SessionUpdate{Preview: event.Preview}, nil
	case event.PreviewEnd != nil:
		return conversation.SessionUpdate{PreviewEnd: event.PreviewEnd}, nil
	case event.Change != nil:
		source, err := view.Apply(*event.Change)
		if err != nil {
			return conversation.SessionUpdate{}, runtimeContractViolation("invalid session change")
		}
		next, err := r.bindView(ctx, source, view, event.Change.Items)
		if err != nil {
			return conversation.SessionUpdate{}, err
		}
		return conversation.SessionUpdate{Snapshot: &next}, nil
	case event.Reset == nil:
		return conversation.SessionUpdate{}, runtimeContractViolation("empty session notification")
	case event.Reset.Reason == protocol.ResetHistoryChanged:
		return conversation.SessionUpdate{}, conversation.ErrDisconnected
	default:
		return conversation.SessionUpdate{}, fmt.Errorf("%w: %s", conversation.ErrNotFound, event.Reset.Reason)
	}
}
